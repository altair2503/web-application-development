package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// These tests need no database: they cover validation, JSON decoding and routing.

func decode(t *testing.T, body string, dst any) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	if decodeJSON(rec, req, dst) {
		return 0, ""
	}
	var e errorResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	return rec.Code, e.Error
}

func TestDecodeJSONRejectsBadBodies(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"empty", ``, "request body is required"},
		{"truncated", `{"name": "x"`, "malformed JSON"},
		{"unknown field", `{"name": "x", "bogus": 1}`, `unknown field "bogus"`},
		{"wrong type", `{"name": 5}`, `field "name" must be a string`},
		{"trailing data", `{"name": "x"} {}`, "request body must contain a single JSON object"},
		{"not an object", `[1,2]`, "request body must be a JSON object"},
	}
	for _, c := range cases {
		var in cityInput
		code, msg := decode(t, c.body, &in)
		if code != http.StatusBadRequest || msg != c.want {
			t.Errorf("%s: got %d %q, want 400 %q", c.name, code, msg, c.want)
		}
	}
}

func TestOptIntDistinguishesAbsentFromNull(t *testing.T) {
	var absent, null, set placeInput
	decode(t, `{"name":"a"}`, &absent)
	decode(t, `{"category_id":null}`, &null)
	decode(t, `{"category_id":7}`, &set)

	if absent.CategoryID.Set {
		t.Error("absent category_id must not be Set")
	}
	if !null.CategoryID.Set || null.CategoryID.Value != nil {
		t.Error("null category_id must be Set with a nil value")
	}
	if !set.CategoryID.Set || set.CategoryID.Value == nil || *set.CategoryID.Value != 7 {
		t.Error("category_id 7 must be Set with value 7")
	}
	if code, msg := decode(t, `{"category_id":"x"}`, &placeInput{}); code != 400 || !strings.Contains(msg, "category_id") {
		t.Errorf("string category_id: got %d %q, want 400 naming the field", code, msg)
	}
}

func TestPatchKeepsStoredValuesPUTResetsThem(t *testing.T) {
	cat := 3
	stored := placeFields{Name: "A", Description: "d", Address: "x", CityID: 1, CategoryID: &cat}

	var in placeInput
	decode(t, `{"address":"new"}`, &in)

	patched := in.apply(stored) // PATCH applies onto the stored row
	if patched.Name != "A" || patched.CityID != 1 || patched.CategoryID == nil || patched.Address != "new" {
		t.Errorf("PATCH lost data: %+v", patched)
	}
	replaced := in.apply(placeFields{}) // PUT applies onto the zero value
	if replaced.Name != "" || replaced.CityID != 0 || replaced.CategoryID != nil {
		t.Errorf("PUT should not keep stored data: %+v", replaced)
	}
	if errs := replaced.validate(); errs["name"] == "" || errs["city_id"] == "" {
		t.Errorf("PUT without name/city_id must fail validation, got %v", errs)
	}

	var clear placeInput
	decode(t, `{"category_id":null}`, &clear)
	if got := clear.apply(stored); got.CategoryID != nil {
		t.Error("PATCH category_id:null must clear the category")
	}
}

func TestValidation(t *testing.T) {
	if errs := (cityFields{Name: "Almaty"}).validate(); len(errs) != 0 {
		t.Errorf("valid city rejected: %v", errs)
	}
	if errs := (cityFields{Name: strings.Repeat("я", 100)}).validate(); len(errs) != 0 {
		t.Errorf("100 multi-byte characters must be allowed (length counts characters): %v", errs)
	}
	if errs := (cityFields{Name: strings.Repeat("a", 101)}).validate(); errs["name"] == "" {
		t.Error("101-character city name must be rejected")
	}
	if errs := (categoryFields{}).validate(); errs["name"] == "" {
		t.Error("category without name must be rejected")
	}
	for _, rating := range []int{0, 6, -1} {
		if errs := (reviewFields{Rating: rating}).validate(); errs["rating"] == "" {
			t.Errorf("rating %d must be rejected", rating)
		}
	}
	if errs := (reviewFields{Rating: 5}).validate(); len(errs) != 0 {
		t.Errorf("valid review rejected: %v", errs)
	}
	if errs := (placeFields{Name: "p", CityID: 1, CategoryID: new(int)}).validate(); errs["category_id"] == "" {
		t.Error("category_id 0 must be rejected")
	}
}

func TestQueryParsing(t *testing.T) {
	ok := httptest.NewRequest(http.MethodGet, "/api/places?city=%20Almaty%20&min_rating=4.5&limit=10&page=3&q=lake&sort=name", nil)
	f, err := parsePlaceFilter(ok)
	if err != nil || f.City != "Almaty" || f.MinRating != 4.5 || f.Limit != 10 || f.Page != 3 || f.Q != "lake" ||
		f.Sort != "name" || f.Desc || f.offset() != 20 {
		t.Errorf("unexpected filter %+v (err %v)", f, err)
	}
	def, _ := parsePlaceFilter(httptest.NewRequest(http.MethodGet, "/api/places", nil))
	if def.Limit != defaultLimit || def.Page != 1 || def.Sort != "rating" || !def.Desc {
		t.Errorf("defaults wrong: %+v", def)
	}
	if f, _ := parsePlaceFilter(httptest.NewRequest(http.MethodGet, "/api/places?sort=name&order=desc", nil)); !f.Desc {
		t.Error("order=desc must override the default direction")
	}
	for _, q := range []string{"limit=0", "limit=101", "limit=x", "page=0", "page=-1", "min_rating=5.1",
		"min_rating=abc", "sort=password", "order=sideways"} {
		if _, err := parsePlaceFilter(httptest.NewRequest(http.MethodGet, "/api/places?"+q, nil)); err == nil {
			t.Errorf("query %q should be rejected", q)
		}
	}
}

func TestOrderByUsesOnlyWhitelistedSQL(t *testing.T) {
	lp, err := parseListParams(httptest.NewRequest(http.MethodGet, "/?sort=name", nil), placeSorts, "rating")
	if err != nil {
		t.Fatal(err)
	}
	if got := lp.orderBy(placeSorts, "p.id"); got != "LOWER(p.name) ASC, p.id" {
		t.Errorf("orderBy = %q", got)
	}
	if _, err := parseListParams(httptest.NewRequest(http.MethodGet, "/?sort=name%3BDROP%20TABLE%20places", nil), placeSorts, "rating"); err == nil {
		t.Error("an unknown sort value must be rejected, never put into SQL")
	}
}

func TestListResponseMeta(t *testing.T) {
	got := newList([]int{1, 2}, 25, listParams{Page: 2, Limit: 10})
	if got.Meta != (pageMeta{Total: 25, Page: 2, Limit: 10, Pages: 3}) {
		t.Errorf("meta = %+v", got.Meta)
	}
	if empty := newList[int](nil, 0, listParams{Page: 1, Limit: 10}); empty.Data == nil || empty.Meta.Pages != 0 {
		t.Errorf("empty list must be [] with 0 pages: %+v", empty)
	}
}

func TestRequireOwner(t *testing.T) {
	me, other := 5, 6
	if err := requireOwner(&me, 5, "place"); err != nil {
		t.Errorf("owner rejected: %v", err)
	}
	for name, owner := range map[string]*int{"someone else": &other, "nobody (seed data)": nil} {
		var ae *apiError
		if err := requireOwner(owner, 5, "place"); !errors.As(err, &ae) || ae.Status != http.StatusForbidden {
			t.Errorf("%s: want 403, got %v", name, err)
		}
	}
}

func TestRouterJSON404And405(t *testing.T) {
	rt := newRouter()
	noop := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }
	rt.handle("GET", "/api/things", noop)
	rt.handle("POST", "/api/things", noop)
	rt.handle("GET", "/api/things/{id}", noop)
	h := rt.build()

	check := func(method, path string, wantCode int, wantAllow string) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		if rec.Code != wantCode {
			t.Errorf("%s %s: got %d, want %d", method, path, rec.Code, wantCode)
		}
		if got := rec.Header().Get("Allow"); got != wantAllow {
			t.Errorf("%s %s: Allow %q, want %q", method, path, got, wantAllow)
		}
		if wantCode >= 400 {
			var e errorResponse
			if json.Unmarshal(rec.Body.Bytes(), &e) != nil || e.Error == "" {
				t.Errorf("%s %s: body is not a JSON error: %q", method, path, rec.Body.String())
			}
		}
	}
	check("GET", "/api/things", http.StatusNoContent, "")
	check("PATCH", "/api/things", http.StatusMethodNotAllowed, "GET, POST")
	check("DELETE", "/api/things/5", http.StatusMethodNotAllowed, "GET")
	check("GET", "/hello", http.StatusNotFound, "")
	check("GET", "/api/other", http.StatusNotFound, "")
}

func TestPathIDRejectsInvalidValues(t *testing.T) {
	for _, id := range []string{"abc", "0", "-3", "1.5", "99999999999"} {
		mux := http.NewServeMux()
		called := false
		mux.HandleFunc("GET /x/{id}", func(w http.ResponseWriter, r *http.Request) {
			if _, ok := pathID(w, r); ok {
				called = true
			}
		})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x/"+id, nil))
		if called || rec.Code != http.StatusBadRequest {
			t.Errorf("id %q: called=%v code=%d, want rejected with 400", id, called, rec.Code)
		}
	}
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxID = math.MaxInt32

type apiError struct {
	Status  int
	Msg     string
	Details map[string]string
}

func (e *apiError) Error() string { return e.Msg }

func badRequest(msg string) error { return &apiError{Status: http.StatusBadRequest, Msg: msg} }
func notFound(what string) error {
	return &apiError{Status: http.StatusNotFound, Msg: what + " not found"}
}
func conflict(msg string) error  { return &apiError{Status: http.StatusConflict, Msg: msg} }
func forbidden(msg string) error { return &apiError{Status: http.StatusForbidden, Msg: msg} }
func unprocessable(details fieldErrors) error {
	return &apiError{Status: http.StatusUnprocessableEntity, Msg: "validation failed", Details: details}
}

type errorResponse struct {
	Error   string            `json:"error"`
	Details map[string]string `json:"details,omitempty"`
}

func fail(w http.ResponseWriter, err error) {
	var ae *apiError
	if errors.As(err, &ae) {
		writeJSON(w, ae.Status, errorResponse{Error: ae.Msg, Details: ae.Details})
		return
	}
	log.Printf("internal error: %v", err)
	writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
}

func respond(w http.ResponseWriter, status int, v any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, status, v)
}

// respondCreated answers 201 with a Location header for the new resource, or the error that stopped it.
func respondCreated(w http.ResponseWriter, collection string, id int, v any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Location", collection+"/"+strconv.Itoa(id))
	writeJSON(w, http.StatusCreated, v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		fail(w, badRequest(describeJSONError(err)))
		return false
	}
	if _, err := dec.Token(); err != io.EOF {
		fail(w, badRequest("request body must contain a single JSON object"))
		return false
	}
	return true
}

func describeJSONError(err error) string {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var tooBig *http.MaxBytesError
	switch {
	case errors.Is(err, io.EOF):
		return "request body is required"
	case errors.Is(err, io.ErrUnexpectedEOF), errors.As(err, &syntaxErr):
		return "malformed JSON"
	case errors.As(err, &tooBig):
		return "request body too large"
	case errors.As(err, &typeErr):
		if typeErr.Field == "" {
			return "request body must be a JSON object"
		}
		return fmt.Sprintf("field %q must be %s", typeErr.Field, jsonTypeName(typeErr.Type))
	case strings.HasPrefix(err.Error(), "json: unknown field"):
		return strings.TrimPrefix(err.Error(), "json: ")
	}
	return "invalid JSON body"
}

func jsonTypeName(t reflect.Type) string {
	if t == nil {
		return "a different type"
	}
	switch t.Kind() {
	case reflect.String:
		return "a string"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "an integer"
	case reflect.Float32, reflect.Float64:
		return "a number"
	case reflect.Bool:
		return "a boolean"
	}
	return "a different type"
}

func pathID(w http.ResponseWriter, r *http.Request) (int, bool) {
	return pathIDParam(w, r, "id")
}

func pathIDParam(w http.ResponseWriter, r *http.Request, name string) (int, bool) {
	id, err := strconv.Atoi(r.PathValue(name))
	if err != nil || id < 1 || id > maxID {
		fail(w, badRequest("id must be a positive integer"))
		return 0, false
	}
	return id, true
}

func queryInt(r *http.Request, name string, def, min, max int) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < min || v > max {
		return 0, badRequest(fmt.Sprintf("%s must be an integer between %d and %d", name, min, max))
	}
	return v, nil
}

// ---------------------------------------------------------------- lists: search, sort, pagination

const (
	defaultLimit = 12
	maxLimit     = 100
	maxPage      = 1_000_000
)

// sortSpec maps a public ?sort= name to a SQL expression. Only names in the map are accepted,
// so user input never reaches the query text.
type sortSpec struct {
	Expr        string
	DefaultDesc bool
}

type listParams struct {
	Q     string // ?q=
	Sort  string // ?sort=
	Desc  bool   // ?order=asc|desc
	Page  int    // ?page= (1-based)
	Limit int    // ?limit= (1..100, default 12)
}

func (p listParams) offset() int { return (p.Page - 1) * p.Limit }

// orderBy builds "expr DIR, tiebreak" for the chosen sort.
func (p listParams) orderBy(sorts map[string]sortSpec, tiebreak string) string {
	dir := "ASC"
	if p.Desc {
		dir = "DESC"
	}
	return sorts[p.Sort].Expr + " " + dir + ", " + tiebreak
}

func parseListParams(r *http.Request, sorts map[string]sortSpec, defSort string) (listParams, error) {
	q := r.URL.Query()
	p := listParams{Q: strings.TrimSpace(q.Get("q")), Sort: defSort}
	if utf8.RuneCountInString(p.Q) > 100 {
		return p, badRequest("q must be at most 100 characters")
	}
	if s := strings.TrimSpace(q.Get("sort")); s != "" {
		if _, ok := sorts[s]; !ok {
			names := make([]string, 0, len(sorts))
			for n := range sorts {
				names = append(names, n)
			}
			sort.Strings(names)
			return p, badRequest("sort must be one of: " + strings.Join(names, ", "))
		}
		p.Sort = s
	}
	p.Desc = sorts[p.Sort].DefaultDesc
	switch strings.ToLower(strings.TrimSpace(q.Get("order"))) {
	case "":
	case "asc":
		p.Desc = false
	case "desc":
		p.Desc = true
	default:
		return p, badRequest("order must be asc or desc")
	}
	var err error
	if p.Page, err = queryInt(r, "page", 1, 1, maxPage); err != nil {
		return p, err
	}
	p.Limit, err = queryInt(r, "limit", defaultLimit, 1, maxLimit)
	return p, err
}

type pageMeta struct {
	Total int `json:"total"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Pages int `json:"pages"`
}

// listResponse is the body of every collection endpoint: {"data": [...], "meta": {...}}.
type listResponse[T any] struct {
	Data []T      `json:"data"`
	Meta pageMeta `json:"meta"`
}

func newList[T any](items []T, total int, p listParams) listResponse[T] {
	if items == nil {
		items = []T{}
	}
	return listResponse[T]{Data: items, Meta: pageMeta{Total: total, Page: p.Page, Limit: p.Limit, Pages: (total + p.Limit - 1) / p.Limit}}
}

// respondList writes a paginated list or the error that prevented it.
func respondList[T any](w http.ResponseWriter, items []T, total int, p listParams, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newList(items, total, p))
}

// likePattern turns a user search string into a safe ILIKE pattern.
func likePattern(q string) string { return likeEscaper.Replace(q) }

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// requireOwner returns 403 unless the signed-in user owns the record.
func requireOwner(ownerID *int, uid int, what string) error {
	if ownerID == nil || *ownerID != uid {
		return forbidden("only the owner can change this " + what)
	}
	return nil
}

// ownedDelete serves DELETE /api/<resource>/{id}: 404 or 403 unless the signed-in user owns the
// record (load does that check), then 204 after remove.
func ownedDelete[T any](load func(*http.Request, int) (T, error), remove func(context.Context, int) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		if _, err := load(r, id); err != nil {
			fail(w, err)
			return
		}
		if err := remove(r.Context(), id); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

type fieldErrors map[string]string

func (f fieldErrors) text(field, value string, max int, required bool) {
	switch {
	case value == "" && required:
		f[field] = "is required"
	case utf8.RuneCountInString(value) > max:
		f[field] = fmt.Sprintf("must be at most %d characters", max)
	}
}

func (f fieldErrors) id(field string, value int) {
	if value < 1 || value > maxID {
		f[field] = "must be a positive integer"
	}
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

type optInt struct {
	Set   bool
	Value *int
}

func (o *optInt) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v int
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

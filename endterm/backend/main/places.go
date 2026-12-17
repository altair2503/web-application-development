package main

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Place struct {
	ID           int       `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Address      string    `json:"address"`
	CityID       int       `json:"city_id"`
	City         string    `json:"city"`
	CategoryID   *int      `json:"category_id"`
	Category     *string   `json:"category"`
	OwnerID      *int      `json:"owner_id"` // null for curated seed places
	Owner        *string   `json:"owner"`    // owner's username
	AvgRating    float64   `json:"avg_rating"`
	ReviewsCount int       `json:"reviews_count"`
	PhotoURL     string    `json:"photo_url"` // "" when the place has no photo
	CreatedAt    time.Time `json:"created_at"`
}

type placeInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Address     *string `json:"address"`
	CityID      *int    `json:"city_id"`
	CategoryID  optInt  `json:"category_id"` // may be null to clear the category
}

type placeFields struct {
	Name, Description, Address string
	CityID                     int
	CategoryID                 *int
}

func (in placeInput) apply(f placeFields) placeFields {
	if in.Name != nil {
		f.Name = str(in.Name)
	}
	if in.Description != nil {
		f.Description = str(in.Description)
	}
	if in.Address != nil {
		f.Address = str(in.Address)
	}
	if in.CityID != nil {
		f.CityID = *in.CityID
	}
	if in.CategoryID.Set {
		f.CategoryID = in.CategoryID.Value
	}
	return f
}

func (f placeFields) validate() fieldErrors {
	errs := fieldErrors{}
	errs.text("name", f.Name, 150, true)
	errs.text("description", f.Description, 2000, false)
	errs.text("address", f.Address, 300, false)
	if f.CityID == 0 {
		errs["city_id"] = "is required"
	} else {
		errs.id("city_id", f.CityID)
	}
	if f.CategoryID != nil {
		errs.id("category_id", *f.CategoryID)
	}
	return errs
}

const placeCols = `p.id, p.name, p.description, p.address,
       p.city_id, c.name, p.category_id, k.name, p.owner_id, u.username,
       COALESCE(r.avg_rating, 0)::float8, COALESCE(r.cnt, 0), p.created_at, p.photo`

// placeJoins follows "FROM places p" (or "... JOIN places p ON ...") everywhere a Place is read.
const placeJoins = `
JOIN cities c ON c.id = p.city_id
LEFT JOIN categories k ON k.id = p.category_id
LEFT JOIN users u ON u.id = p.owner_id
LEFT JOIN LATERAL (
  SELECT ROUND(AVG(rating), 1) AS avg_rating, COUNT(*) AS cnt FROM reviews WHERE place_id = p.id
) r ON TRUE`

const placeSelect = `SELECT ` + placeCols + ` FROM places p ` + placeJoins

// placeDest returns the Scan targets for placeCols.
func placeDest(p *Place, photo *string) []any {
	return []any{&p.ID, &p.Name, &p.Description, &p.Address, &p.CityID, &p.City,
		&p.CategoryID, &p.Category, &p.OwnerID, &p.Owner, &p.AvgRating, &p.ReviewsCount, &p.CreatedAt, photo}
}

func scanPlace(row scanner) (Place, error) {
	var p Place
	var photo string
	err := row.Scan(placeDest(&p, &photo)...)
	if photo != "" {
		p.PhotoURL = photoURLPrefix + photo
	}
	return p, err
}

var placeSorts = map[string]sortSpec{
	"rating":  {"COALESCE(r.avg_rating, 0)", true},
	"reviews": {"COALESCE(r.cnt, 0)", true},
	"name":    {"LOWER(p.name)", false},
	"newest":  {"p.created_at", true},
}

type placeFilter struct {
	CityID, CategoryID, OwnerID int     // set by nested routes (/cities/{id}/places, ... , /me/places)
	City, Category              string  // ?city=, ?category= (names, case-insensitive)
	MinRating                   float64 // ?min_rating= (0..5)
	listParams                          // ?q= (name, description, address), ?sort=, ?order=, ?page=, ?limit=
}

func parsePlaceFilter(r *http.Request) (placeFilter, error) {
	q := r.URL.Query()
	var f placeFilter
	var err error
	if f.listParams, err = parseListParams(r, placeSorts, "rating"); err != nil {
		return f, err
	}
	f.City = strings.TrimSpace(q.Get("city"))
	f.Category = strings.TrimSpace(q.Get("category"))
	if raw := strings.TrimSpace(q.Get("min_rating")); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || v < 0 || v > 5 {
			return f, badRequest("min_rating must be a number between 0 and 5")
		}
		f.MinRating = v
	}
	return f, nil
}

// ---------------------------------------------------------------- store

func (a *app) getPlace(ctx context.Context, id int) (Place, error) {
	p, err := scanPlace(a.db.QueryRow(ctx, placeSelect+` WHERE p.id = $1`, id))
	return p, noRows(err, "place")
}

const placeWhere = `
WHERE ($1::int = 0 OR p.city_id = $1::int)
  AND ($2::int = 0 OR p.category_id = $2::int)
  AND ($3::text = '' OR LOWER(c.name) = LOWER($3::text))
  AND ($4::text = '' OR LOWER(k.name) = LOWER($4::text))
  AND ($5::text = '' OR p.name ILIKE '%' || $5::text || '%'
       OR p.description ILIKE '%' || $5::text || '%' OR p.address ILIKE '%' || $5::text || '%')
  AND COALESCE(r.avg_rating, 0) >= $6::float8
  AND ($7::int = 0 OR p.owner_id = $7::int)`

func (a *app) queryPlaces(ctx context.Context, f placeFilter) ([]Place, int, error) {
	args := []any{f.CityID, f.CategoryID, f.City, f.Category, likePattern(f.Q), f.MinRating, f.OwnerID}

	var total int
	if err := a.db.QueryRow(ctx, `SELECT COUNT(*) FROM places p `+placeJoins+placeWhere, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := a.db.Query(ctx, placeSelect+placeWhere+
		` ORDER BY `+f.orderBy(placeSorts, "p.id")+` LIMIT $8::int OFFSET $9::int`,
		append(args, f.Limit, f.offset())...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	places := []Place{}
	for rows.Next() {
		p, err := scanPlace(rows)
		if err != nil {
			return nil, 0, err
		}
		places = append(places, p)
	}
	return places, total, rows.Err()
}

func (a *app) insertPlace(ctx context.Context, ownerID int, f placeFields) (Place, error) {
	var id int
	err := a.db.QueryRow(ctx,
		`INSERT INTO places (name, city_id, category_id, description, address, owner_id)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		f.Name, f.CityID, f.CategoryID, f.Description, f.Address, ownerID).Scan(&id)
	if err != nil {
		return Place{}, placeWriteErr(err)
	}
	return a.getPlace(ctx, id)
}

func (a *app) updatePlace(ctx context.Context, id int, f placeFields) (Place, error) {
	var got int
	err := a.db.QueryRow(ctx,
		`UPDATE places SET name = $2, city_id = $3, category_id = $4, description = $5, address = $6
		 WHERE id = $1 RETURNING id`,
		id, f.Name, f.CityID, f.CategoryID, f.Description, f.Address).Scan(&got)
	if err != nil {
		return Place{}, noRows(placeWriteErr(err), "place")
	}
	return a.getPlace(ctx, id)
}

func (a *app) deletePlace(ctx context.Context, id int) error {
	tag, err := a.db.Exec(ctx, `DELETE FROM places WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return notFound("place")
	}
	return nil
}

func placeWriteErr(err error) error {
	if code, constraint := pgErrorInfo(err); code == pgForeignKeyViolation {
		switch {
		case strings.Contains(constraint, "city_id"):
			return unprocessable(fieldErrors{"city_id": "city does not exist"})
		case strings.Contains(constraint, "category_id"):
			return unprocessable(fieldErrors{"category_id": "category does not exist"})
		}
	}
	return err
}

// loadOwnedPlace returns the place, or 404 / 403 when it is missing / not the user's.
func (a *app) loadOwnedPlace(r *http.Request, id int) (Place, error) {
	p, err := a.getPlace(r.Context(), id)
	if err != nil {
		return p, err
	}
	return p, requireOwner(p.OwnerID, currentUserID(r), "place")
}

// ---------------------------------------------------------------- handlers

// GET /api/places?q=&city=&category=&min_rating=&sort=&order=&page=&limit=
func (a *app) listPlaces(w http.ResponseWriter, r *http.Request) {
	f, err := parsePlaceFilter(r)
	if err != nil {
		fail(w, err)
		return
	}
	places, total, err := a.queryPlaces(r.Context(), f)
	respondList(w, places, total, f.listParams, err)
}

// GET /api/me/places — places created by the signed-in user (same filters as /api/places).
func (a *app) listMyPlaces(w http.ResponseWriter, r *http.Request) {
	f, err := parsePlaceFilter(r)
	if err != nil {
		fail(w, err)
		return
	}
	f.OwnerID = currentUserID(r)
	places, total, err := a.queryPlaces(r.Context(), f)
	respondList(w, places, total, f.listParams, err)
}

// GET /api/places/{id}
func (a *app) getPlaceHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := a.getPlace(r.Context(), id)
	respond(w, http.StatusOK, p, err)
}

// POST /api/places
func (a *app) createPlace(w http.ResponseWriter, r *http.Request) {
	var in placeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	f := in.apply(placeFields{})
	if errs := f.validate(); len(errs) > 0 {
		fail(w, unprocessable(errs))
		return
	}
	p, err := a.insertPlace(r.Context(), currentUserID(r), f)
	if err == nil {
		w.Header().Set("Location", "/api/places/"+strconv.Itoa(p.ID))
	}
	respond(w, http.StatusCreated, p, err)
}

// updatePlaceHandler serves PUT (full replace) and PATCH (partial update) on /api/places/{id}.
// Only the owner may change a place (403 otherwise).
func (a *app) updatePlaceHandler(partial bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		cur, err := a.loadOwnedPlace(r, id)
		if err != nil {
			fail(w, err)
			return
		}
		var in placeInput
		if !decodeJSON(w, r, &in) {
			return
		}
		base := placeFields{}
		if partial {
			base = placeFields{
				Name: cur.Name, Description: cur.Description, Address: cur.Address,
				CityID: cur.CityID, CategoryID: cur.CategoryID,
			}
		}
		f := in.apply(base)
		if errs := f.validate(); len(errs) > 0 {
			fail(w, unprocessable(errs))
			return
		}
		p, err := a.updatePlace(r.Context(), id, f)
		respond(w, http.StatusOK, p, err)
	}
}

// DELETE /api/places/{id} — owner only.
func (a *app) deletePlaceHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	place, err := a.loadOwnedPlace(r, id)
	if err != nil {
		fail(w, err)
		return
	}
	if err := a.deletePlace(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	a.removePhotoFile(place.PhotoURL)
	w.WriteHeader(http.StatusNoContent)
}

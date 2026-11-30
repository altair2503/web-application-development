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

const placeSelect = `
SELECT p.id, p.name, p.description, p.address,
       p.city_id, c.name, p.category_id, k.name,
       COALESCE(r.avg_rating, 0)::float8, r.cnt, p.created_at, p.photo
FROM places p
JOIN cities c ON c.id = p.city_id
LEFT JOIN categories k ON k.id = p.category_id
LEFT JOIN LATERAL (
  SELECT ROUND(AVG(rating), 1) AS avg_rating, COUNT(*) AS cnt FROM reviews WHERE place_id = p.id
) r ON TRUE`

func scanPlace(row scanner) (Place, error) {
	var p Place
	var photo string
	err := row.Scan(&p.ID, &p.Name, &p.Description, &p.Address, &p.CityID, &p.City,
		&p.CategoryID, &p.Category, &p.AvgRating, &p.ReviewsCount, &p.CreatedAt, &photo)
	if photo != "" {
		p.PhotoURL = photoURLPrefix + photo
	}
	return p, err
}

type placeFilter struct {
	CityID, CategoryID int     // set by the nested routes (/cities/{id}/places, /categories/{id}/places)
	City, Category     string  // ?city=, ?category= (names, case-insensitive)
	Q                  string  // ?q= substring of the place name, case-insensitive
	MinRating          float64 // ?min_rating= (0..5)
	Limit, Offset      int     // ?limit= (1..200, default 50), ?offset=
}

func parsePlaceFilter(r *http.Request) (placeFilter, error) {
	q := r.URL.Query()
	f := placeFilter{
		City:     strings.TrimSpace(q.Get("city")),
		Category: strings.TrimSpace(q.Get("category")),
		Q:        strings.TrimSpace(q.Get("q")),
	}
	if raw := strings.TrimSpace(q.Get("min_rating")); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || v < 0 || v > 5 {
			return f, badRequest("min_rating must be a number between 0 and 5")
		}
		f.MinRating = v
	}
	var err error
	f.Limit, f.Offset, err = parsePage(r)
	return f, err
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// ---------------------------------------------------------------- store

func (a *app) getPlace(ctx context.Context, id int) (Place, error) {
	p, err := scanPlace(a.db.QueryRow(ctx, placeSelect+` WHERE p.id = $1`, id))
	return p, noRows(err, "place")
}

func (a *app) queryPlaces(ctx context.Context, f placeFilter) ([]Place, error) {
	rows, err := a.db.Query(ctx, placeSelect+`
WHERE ($1::int = 0 OR p.city_id = $1::int)
  AND ($2::int = 0 OR p.category_id = $2::int)
  AND ($3::text = '' OR LOWER(c.name) = LOWER($3::text))
  AND ($4::text = '' OR LOWER(k.name) = LOWER($4::text))
  AND ($5::text = '' OR p.name ILIKE '%' || $5::text || '%')
  AND COALESCE(r.avg_rating, 0) >= $6::float8
ORDER BY COALESCE(r.avg_rating, 0) DESC, p.id
LIMIT $7::int OFFSET $8::int`,
		f.CityID, f.CategoryID, f.City, f.Category, likeEscaper.Replace(f.Q), f.MinRating, f.Limit, f.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	places := []Place{}
	for rows.Next() {
		p, err := scanPlace(rows)
		if err != nil {
			return nil, err
		}
		places = append(places, p)
	}
	return places, rows.Err()
}

func (a *app) insertPlace(ctx context.Context, f placeFields) (Place, error) {
	var id int
	err := a.db.QueryRow(ctx,
		`INSERT INTO places (name, city_id, category_id, description, address)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		f.Name, f.CityID, f.CategoryID, f.Description, f.Address).Scan(&id)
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

// ---------------------------------------------------------------- handlers

// GET /api/places?city=&category=&q=&min_rating=&limit=&offset=
func (a *app) listPlaces(w http.ResponseWriter, r *http.Request) {
	f, err := parsePlaceFilter(r)
	if err != nil {
		fail(w, err)
		return
	}
	places, err := a.queryPlaces(r.Context(), f)
	respond(w, http.StatusOK, places, err)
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
	p, err := a.insertPlace(r.Context(), f)
	if err == nil {
		w.Header().Set("Location", "/api/places/"+strconv.Itoa(p.ID))
	}
	respond(w, http.StatusCreated, p, err)
}

// updatePlaceHandler serves PUT (full replace) and PATCH (partial update) on /api/places/{id}.
func (a *app) updatePlaceHandler(partial bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var in placeInput
		if !decodeJSON(w, r, &in) {
			return
		}
		base := placeFields{}
		if partial {
			cur, err := a.getPlace(r.Context(), id)
			if err != nil {
				fail(w, err)
				return
			}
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

// DELETE /api/places/{id}
func (a *app) deletePlaceHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	place, err := a.getPlace(r.Context(), id)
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

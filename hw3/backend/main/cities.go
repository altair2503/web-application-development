package main

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

type City struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Country     string    `json:"country"`
	Description string    `json:"description"`
	PlacesCount int       `json:"places_count"`
	CreatedAt   time.Time `json:"created_at"`
}

// cityInput is the request body for POST / PUT / PATCH. Pointers tell "absent" from "empty".
type cityInput struct {
	Name        *string `json:"name"`
	Country     *string `json:"country"`
	Description *string `json:"description"`
}

type cityFields struct {
	Name, Country, Description string
}

// apply overlays the provided fields onto f. POST/PUT apply onto the zero value
// (full replace); PATCH applies onto the stored city (partial update).
func (in cityInput) apply(f cityFields) cityFields {
	if in.Name != nil {
		f.Name = str(in.Name)
	}
	if in.Country != nil {
		f.Country = str(in.Country)
	}
	if in.Description != nil {
		f.Description = str(in.Description)
	}
	return f
}

func (f cityFields) validate() fieldErrors {
	errs := fieldErrors{}
	errs.text("name", f.Name, 100, true)
	errs.text("country", f.Country, 100, false)
	errs.text("description", f.Description, 1000, false)
	return errs
}

const cityCols = `c.id, c.name, c.country, c.description,
	(SELECT COUNT(*) FROM places p WHERE p.city_id = c.id), c.created_at`

func scanCity(row scanner) (City, error) {
	var c City
	err := row.Scan(&c.ID, &c.Name, &c.Country, &c.Description, &c.PlacesCount, &c.CreatedAt)
	return c, err
}

// ---------------------------------------------------------------- store

func (a *app) getCity(ctx context.Context, id int) (City, error) {
	c, err := scanCity(a.db.QueryRow(ctx, `SELECT `+cityCols+` FROM cities c WHERE c.id = $1`, id))
	return c, noRows(err, "city")
}

func (a *app) queryCities(ctx context.Context) ([]City, error) {
	rows, err := a.db.Query(ctx, `SELECT `+cityCols+` FROM cities c ORDER BY c.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cities := []City{}
	for rows.Next() {
		c, err := scanCity(rows)
		if err != nil {
			return nil, err
		}
		cities = append(cities, c)
	}
	return cities, rows.Err()
}

func (a *app) insertCity(ctx context.Context, f cityFields) (City, error) {
	var id int
	err := a.db.QueryRow(ctx,
		`INSERT INTO cities (name, country, description) VALUES ($1, $2, $3) RETURNING id`,
		f.Name, f.Country, f.Description).Scan(&id)
	if err != nil {
		return City{}, cityWriteErr(err)
	}
	return a.getCity(ctx, id)
}

func (a *app) updateCity(ctx context.Context, id int, f cityFields) (City, error) {
	var got int
	err := a.db.QueryRow(ctx,
		`UPDATE cities SET name = $2, country = $3, description = $4 WHERE id = $1 RETURNING id`,
		id, f.Name, f.Country, f.Description).Scan(&got)
	if err != nil {
		return City{}, noRows(cityWriteErr(err), "city")
	}
	return a.getCity(ctx, id)
}

func (a *app) deleteCity(ctx context.Context, id int) error {
	tag, err := a.db.Exec(ctx, `DELETE FROM cities WHERE id = $1`, id)
	if code, _ := pgErrorInfo(err); code == pgForeignKeyViolation {
		return conflict("city cannot be deleted while it still has places; delete or move them first")
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return notFound("city")
	}
	return nil
}

func cityWriteErr(err error) error {
	if code, _ := pgErrorInfo(err); code == pgUniqueViolation {
		return conflict("a city with this name already exists")
	}
	return err
}

// ---------------------------------------------------------------- handlers

// GET /api/cities
func (a *app) listCities(w http.ResponseWriter, r *http.Request) {
	cities, err := a.queryCities(r.Context())
	respond(w, http.StatusOK, cities, err)
}

// GET /api/cities/{id}
func (a *app) getCityHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	c, err := a.getCity(r.Context(), id)
	respond(w, http.StatusOK, c, err)
}

// POST /api/cities
func (a *app) createCity(w http.ResponseWriter, r *http.Request) {
	var in cityInput
	if !decodeJSON(w, r, &in) {
		return
	}
	f := in.apply(cityFields{})
	if errs := f.validate(); len(errs) > 0 {
		fail(w, unprocessable(errs))
		return
	}
	c, err := a.insertCity(r.Context(), f)
	if err == nil {
		w.Header().Set("Location", "/api/cities/"+strconv.Itoa(c.ID))
	}
	respond(w, http.StatusCreated, c, err)
}

// updateCityHandler serves PUT /api/cities/{id} (full replace)
// and PATCH /api/cities/{id} (partial update).
func (a *app) updateCityHandler(partial bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var in cityInput
		if !decodeJSON(w, r, &in) {
			return
		}
		base := cityFields{}
		if partial {
			cur, err := a.getCity(r.Context(), id)
			if err != nil {
				fail(w, err)
				return
			}
			base = cityFields{cur.Name, cur.Country, cur.Description}
		}
		f := in.apply(base)
		if errs := f.validate(); len(errs) > 0 {
			fail(w, unprocessable(errs))
			return
		}
		c, err := a.updateCity(r.Context(), id, f)
		respond(w, http.StatusOK, c, err)
	}
}

// DELETE /api/cities/{id}
func (a *app) deleteCityHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := a.deleteCity(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/cities/{id}/places — places located in the city (same filters as /api/places).
func (a *app) listCityPlaces(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	f, err := parsePlaceFilter(r)
	if err != nil {
		fail(w, err)
		return
	}
	if err := a.exists(r.Context(), "cities", id); err != nil {
		fail(w, err)
		return
	}
	f.CityID = id
	places, err := a.queryPlaces(r.Context(), f)
	respond(w, http.StatusOK, places, err)
}

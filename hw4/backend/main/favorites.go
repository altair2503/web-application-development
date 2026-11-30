package main

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// Favorite links a user and a place (many-to-many) and carries the user's own note.
type Favorite struct {
	Place
	Note        string    `json:"note"`
	FavoritedAt time.Time `json:"favorited_at"`
}

type favoriteInput struct {
	PlaceID *int    `json:"place_id"`
	Note    *string `json:"note"`
}

type favoriteUpdate struct {
	Note *string `json:"note"`
}

// ---------------------------------------------------------------- store

func (a *app) getFavorite(ctx context.Context, userID, placeID int) (Favorite, error) {
	var f Favorite
	err := a.db.QueryRow(ctx, `SELECT note, created_at FROM favorites WHERE user_id = $1 AND place_id = $2`,
		userID, placeID).Scan(&f.Note, &f.FavoritedAt)
	if err != nil {
		return Favorite{}, noRows(err, "favorite")
	}
	p, err := a.getPlace(ctx, placeID)
	if err != nil {
		return Favorite{}, err
	}
	f.Place = p
	return f, nil
}

func (a *app) listFavorites(ctx context.Context, userID int) ([]Favorite, error) {
	rows, err := a.db.Query(ctx, `SELECT place_id, note, created_at FROM favorites WHERE user_id = $1 ORDER BY created_at DESC, place_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	favs := []Favorite{}
	ids := []int{}
	for rows.Next() {
		var f Favorite
		if err := rows.Scan(&f.Place.ID, &f.Note, &f.FavoritedAt); err != nil {
			return nil, err
		}
		favs = append(favs, f)
		ids = append(ids, f.Place.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return favs, nil
	}
	places, err := a.placesByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range favs {
		favs[i].Place = places[favs[i].Place.ID]
	}
	return favs, nil
}

// placesByID loads several places with one query (same shape as getPlace).
func (a *app) placesByID(ctx context.Context, ids []int) (map[int]Place, error) {
	rows, err := a.db.Query(ctx, placeSelect+` WHERE p.id = ANY($1::int[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int]Place, len(ids))
	for rows.Next() {
		p, err := scanPlace(rows)
		if err != nil {
			return nil, err
		}
		out[p.ID] = p
	}
	return out, rows.Err()
}

func favoriteWriteErr(err error) error {
	code, _ := pgErrorInfo(err)
	switch code {
	case pgUniqueViolation:
		return conflict("this place is already in your favorites")
	case pgForeignKeyViolation:
		return unprocessable(fieldErrors{"place_id": "place does not exist"})
	}
	return err
}

// ---------------------------------------------------------------- handlers

// GET /api/me/favorites
func (a *app) listFavoritesHandler(w http.ResponseWriter, r *http.Request) {
	favs, err := a.listFavorites(r.Context(), currentUserID(r))
	respond(w, http.StatusOK, favs, err)
}

// GET /api/me/favorites/{place_id}
func (a *app) getFavoriteHandler(w http.ResponseWriter, r *http.Request) {
	placeID, ok := pathIDParam(w, r, "place_id")
	if !ok {
		return
	}
	f, err := a.getFavorite(r.Context(), currentUserID(r), placeID)
	respond(w, http.StatusOK, f, err)
}

// POST /api/me/favorites
func (a *app) createFavorite(w http.ResponseWriter, r *http.Request) {
	var in favoriteInput
	if !decodeJSON(w, r, &in) {
		return
	}
	errs := fieldErrors{}
	if in.PlaceID == nil {
		errs["place_id"] = "is required"
	} else {
		errs.id("place_id", *in.PlaceID)
	}
	note := str(in.Note)
	errs.text("note", note, 500, false)
	if len(errs) > 0 {
		fail(w, unprocessable(errs))
		return
	}

	ctx := r.Context()
	uid, placeID := currentUserID(r), *in.PlaceID
	if _, err := a.db.Exec(ctx, `INSERT INTO favorites (user_id, place_id, note) VALUES ($1, $2, $3)`, uid, placeID, note); err != nil {
		fail(w, favoriteWriteErr(err))
		return
	}
	f, err := a.getFavorite(ctx, uid, placeID)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/api/me/favorites/%d", placeID))
	writeJSON(w, http.StatusCreated, f)
}

// PATCH (partial) and PUT (full) /api/me/favorites/{place_id}; the note is the only editable field.
func (a *app) updateFavorite(full bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		placeID, ok := pathIDParam(w, r, "place_id")
		if !ok {
			return
		}
		var in favoriteUpdate
		if !decodeJSON(w, r, &in) {
			return
		}
		ctx := r.Context()
		uid := currentUserID(r)
		if !full && in.Note == nil {
			f, err := a.getFavorite(ctx, uid, placeID)
			respond(w, http.StatusOK, f, err)
			return
		}
		note := str(in.Note)
		errs := fieldErrors{}
		errs.text("note", note, 500, false)
		if len(errs) > 0 {
			fail(w, unprocessable(errs))
			return
		}
		tag, err := a.db.Exec(ctx, `UPDATE favorites SET note = $3 WHERE user_id = $1 AND place_id = $2`, uid, placeID, note)
		if err != nil {
			fail(w, err)
			return
		}
		if tag.RowsAffected() == 0 {
			fail(w, notFound("favorite"))
			return
		}
		f, err := a.getFavorite(ctx, uid, placeID)
		respond(w, http.StatusOK, f, err)
	}
}

// DELETE /api/me/favorites/{place_id}
func (a *app) deleteFavorite(w http.ResponseWriter, r *http.Request) {
	placeID, ok := pathIDParam(w, r, "place_id")
	if !ok {
		return
	}
	tag, err := a.db.Exec(r.Context(), `DELETE FROM favorites WHERE user_id = $1 AND place_id = $2`, currentUserID(r), placeID)
	if err != nil {
		fail(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, notFound("favorite"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

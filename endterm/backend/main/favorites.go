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

const favoriteSelect = `SELECT ` + placeCols + `, f.note, f.created_at
FROM favorites f JOIN places p ON p.id = f.place_id ` + placeJoins

func scanFavorite(row scanner) (Favorite, error) {
	var f Favorite
	var photo string
	dest := append(placeDest(&f.Place, &photo), &f.Note, &f.FavoritedAt)
	err := row.Scan(dest...)
	if photo != "" {
		f.PhotoURL = photoURLPrefix + photo
	}
	return f, err
}

func (a *app) getFavorite(ctx context.Context, userID, placeID int) (Favorite, error) {
	f, err := scanFavorite(a.db.QueryRow(ctx, favoriteSelect+` WHERE f.user_id = $1 AND f.place_id = $2`, userID, placeID))
	return f, noRows(err, "favorite")
}

var favoriteSorts = map[string]sortSpec{
	"added":  {"f.created_at", true},
	"name":   {"LOWER(p.name)", false},
	"rating": {"COALESCE(r.avg_rating, 0)", true},
}

const favoriteWhere = `
WHERE f.user_id = $1
  AND ($2::text = '' OR p.name ILIKE '%' || $2::text || '%' OR f.note ILIKE '%' || $2::text || '%')`

func (a *app) listFavorites(ctx context.Context, userID int, lp listParams) ([]Favorite, int, error) {
	args := []any{userID, likePattern(lp.Q)}
	var total int
	if err := a.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM favorites f JOIN places p ON p.id = f.place_id `+placeJoins+favoriteWhere, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := a.db.Query(ctx, favoriteSelect+favoriteWhere+
		` ORDER BY `+lp.orderBy(favoriteSorts, "p.id")+` LIMIT $3::int OFFSET $4::int`,
		append(args, lp.Limit, lp.offset())...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	favs := []Favorite{}
	for rows.Next() {
		f, err := scanFavorite(rows)
		if err != nil {
			return nil, 0, err
		}
		favs = append(favs, f)
	}
	return favs, total, rows.Err()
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

// GET /api/me/favorites?q=&sort=&order=&page=&limit=
func (a *app) listFavoritesHandler(w http.ResponseWriter, r *http.Request) {
	lp, err := parseListParams(r, favoriteSorts, "added")
	if err != nil {
		fail(w, err)
		return
	}
	favs, total, err := a.listFavorites(r.Context(), currentUserID(r), lp)
	respondList(w, favs, total, lp, err)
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

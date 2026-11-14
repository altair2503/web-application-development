package main

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

// Review is a rating (1-5) and comment left on a place.
type Review struct {
	ID        int       `json:"id"`
	PlaceID   int       `json:"place_id"`
	Author    string    `json:"author"`
	Rating    int       `json:"rating"`
	Comment   string    `json:"comment"`
	CreatedAt time.Time `json:"created_at"`
}

// reviewInput is the request body for POST / PUT / PATCH. place_id is fixed by the URL
// when creating and cannot be changed afterwards.
type reviewInput struct {
	Author  *string `json:"author"`
	Rating  *int    `json:"rating"`
	Comment *string `json:"comment"`
}

type reviewFields struct {
	Author  string
	Rating  int
	Comment string
}

func (in reviewInput) apply(f reviewFields) reviewFields {
	if in.Author != nil {
		f.Author = str(in.Author)
	}
	if in.Rating != nil {
		f.Rating = *in.Rating
	}
	if in.Comment != nil {
		f.Comment = str(in.Comment)
	}
	return f
}

func (f reviewFields) validate() fieldErrors {
	errs := fieldErrors{}
	errs.text("author", f.Author, 100, true)
	errs.text("comment", f.Comment, 1000, false)
	if f.Rating < 1 || f.Rating > 5 {
		errs["rating"] = "must be an integer between 1 and 5"
	}
	return errs
}

const reviewCols = `id, place_id, author, rating, comment, created_at`

func scanReview(row scanner) (Review, error) {
	var v Review
	err := row.Scan(&v.ID, &v.PlaceID, &v.Author, &v.Rating, &v.Comment, &v.CreatedAt)
	return v, err
}

// ---------------------------------------------------------------- store

func (a *app) getReview(ctx context.Context, id int) (Review, error) {
	v, err := scanReview(a.db.QueryRow(ctx, `SELECT `+reviewCols+` FROM reviews WHERE id = $1`, id))
	return v, noRows(err, "review")
}

func (a *app) queryReviews(ctx context.Context, placeID, limit, offset int) ([]Review, error) {
	rows, err := a.db.Query(ctx,
		`SELECT `+reviewCols+` FROM reviews WHERE place_id = $1
		 ORDER BY created_at DESC, id DESC LIMIT $2::int OFFSET $3::int`,
		placeID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reviews := []Review{}
	for rows.Next() {
		v, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		reviews = append(reviews, v)
	}
	return reviews, rows.Err()
}

func (a *app) insertReview(ctx context.Context, placeID int, f reviewFields) (Review, error) {
	var id int
	err := a.db.QueryRow(ctx,
		`INSERT INTO reviews (place_id, author, rating, comment) VALUES ($1, $2, $3, $4) RETURNING id`,
		placeID, f.Author, f.Rating, f.Comment).Scan(&id)
	if code, _ := pgErrorInfo(err); code == pgForeignKeyViolation {
		return Review{}, notFound("place")
	}
	if err != nil {
		return Review{}, err
	}
	return a.getReview(ctx, id)
}

func (a *app) updateReview(ctx context.Context, id int, f reviewFields) (Review, error) {
	var got int
	err := a.db.QueryRow(ctx,
		`UPDATE reviews SET author = $2, rating = $3, comment = $4 WHERE id = $1 RETURNING id`,
		id, f.Author, f.Rating, f.Comment).Scan(&got)
	if err != nil {
		return Review{}, noRows(err, "review")
	}
	return a.getReview(ctx, id)
}

func (a *app) deleteReview(ctx context.Context, id int) error {
	tag, err := a.db.Exec(ctx, `DELETE FROM reviews WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return notFound("review")
	}
	return nil
}

// ---------------------------------------------------------------- handlers

// GET /api/places/{id}/reviews?limit=&offset=
func (a *app) listPlaceReviews(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	limit, offset, err := parsePage(r)
	if err != nil {
		fail(w, err)
		return
	}
	if err := a.exists(r.Context(), "places", id); err != nil {
		fail(w, err)
		return
	}
	reviews, err := a.queryReviews(r.Context(), id, limit, offset)
	respond(w, http.StatusOK, reviews, err)
}

// POST /api/places/{id}/reviews
func (a *app) createPlaceReview(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in reviewInput
	if !decodeJSON(w, r, &in) {
		return
	}
	f := in.apply(reviewFields{})
	if errs := f.validate(); len(errs) > 0 {
		fail(w, unprocessable(errs))
		return
	}
	v, err := a.insertReview(r.Context(), id, f)
	if err == nil {
		w.Header().Set("Location", "/api/reviews/"+strconv.Itoa(v.ID))
	}
	respond(w, http.StatusCreated, v, err)
}

// GET /api/reviews/{id}
func (a *app) getReviewHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	v, err := a.getReview(r.Context(), id)
	respond(w, http.StatusOK, v, err)
}

// updateReviewHandler serves PUT (full replace) and PATCH (partial update) on /api/reviews/{id}.
func (a *app) updateReviewHandler(partial bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var in reviewInput
		if !decodeJSON(w, r, &in) {
			return
		}
		base := reviewFields{}
		if partial {
			cur, err := a.getReview(r.Context(), id)
			if err != nil {
				fail(w, err)
				return
			}
			base = reviewFields{cur.Author, cur.Rating, cur.Comment}
		}
		f := in.apply(base)
		if errs := f.validate(); len(errs) > 0 {
			fail(w, unprocessable(errs))
			return
		}
		v, err := a.updateReview(r.Context(), id, f)
		respond(w, http.StatusOK, v, err)
	}
}

// DELETE /api/reviews/{id}
func (a *app) deleteReviewHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := a.deleteReview(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

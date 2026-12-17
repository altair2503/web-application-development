package main

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Review is a rating (1-5) and comment that a user left on a place. One review per user and place.
type Review struct {
	ID        int       `json:"id"`
	PlaceID   int       `json:"place_id"`
	UserID    int       `json:"user_id"`
	Author    string    `json:"author"` // author's username
	Rating    int       `json:"rating"`
	Comment   string    `json:"comment"`
	CreatedAt time.Time `json:"created_at"`
}

// reviewInput is the request body for POST / PUT / PATCH. The author comes from the token and
// the place from the URL; neither can be sent or changed.
type reviewInput struct {
	Rating  *int    `json:"rating"`
	Comment *string `json:"comment"`
}

type reviewFields struct {
	Rating  int
	Comment string
}

func (in reviewInput) apply(f reviewFields) reviewFields {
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
	errs.text("comment", f.Comment, 1000, false)
	if f.Rating < 1 || f.Rating > 5 {
		errs["rating"] = "must be an integer between 1 and 5"
	}
	return errs
}

const reviewSelect = `
SELECT v.id, v.place_id, v.user_id, u.username, v.rating, v.comment, v.created_at
FROM reviews v JOIN users u ON u.id = v.user_id`

func scanReview(row scanner) (Review, error) {
	var v Review
	err := row.Scan(&v.ID, &v.PlaceID, &v.UserID, &v.Author, &v.Rating, &v.Comment, &v.CreatedAt)
	return v, err
}

var reviewSorts = map[string]sortSpec{
	"newest": {"v.created_at", true}, // ?sort=newest&order=asc gives oldest first
	"rating": {"v.rating", true},
}

type reviewFilter struct {
	PlaceID int
	UserID  int // ?user_id=
	Rating  int // ?rating= (exactly this many stars)
	listParams
}

func parseReviewFilter(r *http.Request, placeID int) (reviewFilter, error) {
	f := reviewFilter{PlaceID: placeID}
	var err error
	if f.listParams, err = parseListParams(r, reviewSorts, "newest"); err != nil {
		return f, err
	}
	if f.UserID, err = queryInt(r, "user_id", 0, 1, maxID); err != nil {
		return f, err
	}
	f.Rating, err = queryInt(r, "rating", 0, 1, 5)
	return f, err
}

// ---------------------------------------------------------------- store

func (a *app) getReview(ctx context.Context, id int) (Review, error) {
	v, err := scanReview(a.db.QueryRow(ctx, reviewSelect+` WHERE v.id = $1`, id))
	return v, noRows(err, "review")
}

const reviewWhere = `
WHERE v.place_id = $1
  AND ($2::int = 0 OR v.user_id = $2::int)
  AND ($3::int = 0 OR v.rating = $3::int)
  AND ($4::text = '' OR v.comment ILIKE '%' || $4::text || '%')`

func (a *app) queryReviews(ctx context.Context, f reviewFilter) ([]Review, int, error) {
	args := []any{f.PlaceID, f.UserID, f.Rating, likePattern(f.Q)}
	var total int
	if err := a.db.QueryRow(ctx, `SELECT COUNT(*) FROM reviews v`+reviewWhere, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := a.db.Query(ctx, reviewSelect+reviewWhere+
		` ORDER BY `+f.orderBy(reviewSorts, "v.id DESC")+` LIMIT $5::int OFFSET $6::int`,
		append(args, f.Limit, f.offset())...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	reviews := []Review{}
	for rows.Next() {
		v, err := scanReview(rows)
		if err != nil {
			return nil, 0, err
		}
		reviews = append(reviews, v)
	}
	return reviews, total, rows.Err()
}

func (a *app) insertReview(ctx context.Context, placeID, userID int, f reviewFields) (Review, error) {
	var id int
	err := a.db.QueryRow(ctx,
		`INSERT INTO reviews (place_id, user_id, rating, comment) VALUES ($1, $2, $3, $4) RETURNING id`,
		placeID, userID, f.Rating, f.Comment).Scan(&id)
	if code, constraint := pgErrorInfo(err); code == pgForeignKeyViolation && strings.Contains(constraint, "place_id") {
		return Review{}, notFound("place")
	} else if code == pgUniqueViolation {
		return Review{}, conflict("you have already reviewed this place; edit your review instead")
	}
	if err != nil {
		return Review{}, err
	}
	return a.getReview(ctx, id)
}

func (a *app) updateReview(ctx context.Context, id int, f reviewFields) (Review, error) {
	var got int
	err := a.db.QueryRow(ctx,
		`UPDATE reviews SET rating = $2, comment = $3 WHERE id = $1 RETURNING id`,
		id, f.Rating, f.Comment).Scan(&got)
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

// loadOwnReview returns the review, or 404 / 403 when it is missing / written by someone else.
func (a *app) loadOwnReview(r *http.Request, id int) (Review, error) {
	v, err := a.getReview(r.Context(), id)
	if err != nil {
		return v, err
	}
	owner := v.UserID
	return v, requireOwner(&owner, currentUserID(r), "review")
}

// ---------------------------------------------------------------- handlers

// GET /api/places/{id}/reviews?q=&rating=&user_id=&sort=&order=&page=&limit=
func (a *app) listPlaceReviews(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	f, err := parseReviewFilter(r, id)
	if err != nil {
		fail(w, err)
		return
	}
	if err := a.exists(r.Context(), "places", id); err != nil {
		fail(w, err)
		return
	}
	reviews, total, err := a.queryReviews(r.Context(), f)
	respondList(w, reviews, total, f.listParams, err)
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
	v, err := a.insertReview(r.Context(), id, currentUserID(r), f)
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
// Only the author may change a review (403 otherwise).
func (a *app) updateReviewHandler(partial bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		cur, err := a.loadOwnReview(r, id)
		if err != nil {
			fail(w, err)
			return
		}
		var in reviewInput
		if !decodeJSON(w, r, &in) {
			return
		}
		base := reviewFields{}
		if partial {
			base = reviewFields{cur.Rating, cur.Comment}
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

// DELETE /api/reviews/{id} — author only.
func (a *app) deleteReviewHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := a.loadOwnReview(r, id); err != nil {
		fail(w, err)
		return
	}
	if err := a.deleteReview(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

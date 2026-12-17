package main

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

type Category struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	PlacesCount int       `json:"places_count"`
	OwnerID     *int      `json:"owner_id"` // null for curated seed categories
	CreatedAt   time.Time `json:"created_at"`
}

type categoryInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

type categoryFields struct {
	Name, Description string
}

func (in categoryInput) apply(f categoryFields) categoryFields {
	if in.Name != nil {
		f.Name = str(in.Name)
	}
	if in.Description != nil {
		f.Description = str(in.Description)
	}
	return f
}

func (f categoryFields) validate() fieldErrors {
	errs := fieldErrors{}
	errs.text("name", f.Name, 50, true)
	errs.text("description", f.Description, 500, false)
	return errs
}

const categoryCols = `k.id, k.name, k.description,
	(SELECT COUNT(*) FROM places p WHERE p.category_id = k.id), k.owner_id, k.created_at`

func scanCategory(row scanner) (Category, error) {
	var k Category
	err := row.Scan(&k.ID, &k.Name, &k.Description, &k.PlacesCount, &k.OwnerID, &k.CreatedAt)
	return k, err
}

func (a *app) getCategory(ctx context.Context, id int) (Category, error) {
	k, err := scanCategory(a.db.QueryRow(ctx, `SELECT `+categoryCols+` FROM categories k WHERE k.id = $1`, id))
	return k, noRows(err, "category")
}

var categorySorts = map[string]sortSpec{
	"name":   {"LOWER(k.name)", false},
	"places": {"(SELECT COUNT(*) FROM places p WHERE p.category_id = k.id)", true},
	"newest": {"k.created_at", true},
}

const categoryWhere = `
WHERE ($1::text = '' OR k.name ILIKE '%' || $1::text || '%' OR k.description ILIKE '%' || $1::text || '%')`

func (a *app) queryCategories(ctx context.Context, lp listParams) ([]Category, int, error) {
	args := []any{likePattern(lp.Q)}
	var total int
	if err := a.db.QueryRow(ctx, `SELECT COUNT(*) FROM categories k`+categoryWhere, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := a.db.Query(ctx, `SELECT `+categoryCols+` FROM categories k`+categoryWhere+
		` ORDER BY `+lp.orderBy(categorySorts, "k.id")+` LIMIT $2::int OFFSET $3::int`,
		append(args, lp.Limit, lp.offset())...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	categories := []Category{}
	for rows.Next() {
		k, err := scanCategory(rows)
		if err != nil {
			return nil, 0, err
		}
		categories = append(categories, k)
	}
	return categories, total, rows.Err()
}

func (a *app) insertCategory(ctx context.Context, ownerID int, f categoryFields) (Category, error) {
	var id int
	err := a.db.QueryRow(ctx,
		`INSERT INTO categories (name, description, owner_id) VALUES ($1, $2, $3) RETURNING id`,
		f.Name, f.Description, ownerID).Scan(&id)
	if err != nil {
		return Category{}, categoryWriteErr(err)
	}
	return a.getCategory(ctx, id)
}

func (a *app) updateCategory(ctx context.Context, id int, f categoryFields) (Category, error) {
	var got int
	err := a.db.QueryRow(ctx,
		`UPDATE categories SET name = $2, description = $3 WHERE id = $1 RETURNING id`,
		id, f.Name, f.Description).Scan(&got)
	if err != nil {
		return Category{}, noRows(categoryWriteErr(err), "category")
	}
	return a.getCategory(ctx, id)
}

func (a *app) deleteCategory(ctx context.Context, id int) error {
	tag, err := a.db.Exec(ctx, `DELETE FROM categories WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return notFound("category")
	}
	return nil
}

func categoryWriteErr(err error) error {
	if code, _ := pgErrorInfo(err); code == pgUniqueViolation {
		return conflict("a category with this name already exists")
	}
	return err
}

// GET /api/categories?q=&sort=&order=&page=&limit=
func (a *app) listCategories(w http.ResponseWriter, r *http.Request) {
	lp, err := parseListParams(r, categorySorts, "name")
	if err != nil {
		fail(w, err)
		return
	}
	categories, total, err := a.queryCategories(r.Context(), lp)
	respondList(w, categories, total, lp, err)
}

// GET /api/categories/{id}
func (a *app) getCategoryHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	k, err := a.getCategory(r.Context(), id)
	respond(w, http.StatusOK, k, err)
}

// POST /api/categories
func (a *app) createCategory(w http.ResponseWriter, r *http.Request) {
	var in categoryInput
	if !decodeJSON(w, r, &in) {
		return
	}
	f := in.apply(categoryFields{})
	if errs := f.validate(); len(errs) > 0 {
		fail(w, unprocessable(errs))
		return
	}
	k, err := a.insertCategory(r.Context(), currentUserID(r), f)
	if err == nil {
		w.Header().Set("Location", "/api/categories/"+strconv.Itoa(k.ID))
	}
	respond(w, http.StatusCreated, k, err)
}

// updateCategoryHandler serves PUT (full replace) and PATCH (partial update) on /api/categories/{id}. Owner only.
func (a *app) updateCategoryHandler(partial bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		cur, err := a.loadOwnedCategory(r, id)
		if err != nil {
			fail(w, err)
			return
		}
		var in categoryInput
		if !decodeJSON(w, r, &in) {
			return
		}
		base := categoryFields{}
		if partial {
			base = categoryFields{cur.Name, cur.Description}
		}
		f := in.apply(base)
		if errs := f.validate(); len(errs) > 0 {
			fail(w, unprocessable(errs))
			return
		}
		k, err := a.updateCategory(r.Context(), id, f)
		respond(w, http.StatusOK, k, err)
	}
}

// loadOwnedCategory returns the category, or 404 / 403 when it is missing / not the user's.
func (a *app) loadOwnedCategory(r *http.Request, id int) (Category, error) {
	k, err := a.getCategory(r.Context(), id)
	if err != nil {
		return k, err
	}
	return k, requireOwner(k.OwnerID, currentUserID(r), "category")
}

// DELETE /api/categories/{id} — owner only.
func (a *app) deleteCategoryHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := a.loadOwnedCategory(r, id); err != nil {
		fail(w, err)
		return
	}
	if err := a.deleteCategory(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/categories/{id}/places — places in the category (same filters as /api/places).
func (a *app) listCategoryPlaces(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	f, err := parsePlaceFilter(r)
	if err != nil {
		fail(w, err)
		return
	}
	if err := a.exists(r.Context(), "categories", id); err != nil {
		fail(w, err)
		return
	}
	f.CategoryID = id
	places, total, err := a.queryPlaces(r.Context(), f)
	respondList(w, places, total, f.listParams, err)
}

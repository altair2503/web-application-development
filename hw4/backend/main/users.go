package main

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// User is the account of a signed-in person. Its profile (one-to-one) is stored in user_profiles.
type User struct {
	ID             int       `json:"id"`
	Username       string    `json:"username"`
	Bio            string    `json:"bio"`
	FavoriteCityID *int      `json:"favorite_city_id"`
	FavoriteCity   *string   `json:"favorite_city"`
	CreatedAt      time.Time `json:"created_at"`
}

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,30}$`)

func validateUsername(name string) fieldErrors {
	errs := fieldErrors{}
	switch {
	case name == "":
		errs["username"] = "is required"
	case !usernamePattern.MatchString(name):
		errs["username"] = "must be 3-30 characters: letters, digits or underscore"
	}
	return errs
}

const userSelect = `
SELECT u.id, u.username, COALESCE(p.bio, ''), p.favorite_city_id, c.name, u.created_at
FROM users u
LEFT JOIN user_profiles p ON p.user_id = u.id
LEFT JOIN cities c ON c.id = p.favorite_city_id`

func scanUser(row scanner) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.Bio, &u.FavoriteCityID, &u.FavoriteCity, &u.CreatedAt)
	return u, err
}

func (a *app) getUser(ctx context.Context, id int) (User, error) {
	u, err := scanUser(a.db.QueryRow(ctx, userSelect+` WHERE u.id = $1`, id))
	return u, noRows(err, "user")
}

func userWriteErr(err error) error {
	code, constraint := pgErrorInfo(err)
	switch {
	case code == pgUniqueViolation:
		return conflict("username is already taken")
	case code == pgForeignKeyViolation && strings.Contains(constraint, "favorite_city"):
		return unprocessable(fieldErrors{"favorite_city_id": "city does not exist"})
	}
	return err
}

// ---------------------------------------------------------------- /api/me

type userInput struct {
	Username       *string `json:"username"`
	Bio            *string `json:"bio"`
	FavoriteCityID optInt  `json:"favorite_city_id"` // may be null to clear
}

type userFields struct {
	Username       string
	Bio            string
	FavoriteCityID *int
}

func (in userInput) apply(f userFields) userFields {
	if in.Username != nil {
		f.Username = str(in.Username)
	}
	if in.Bio != nil {
		f.Bio = str(in.Bio)
	}
	if in.FavoriteCityID.Set {
		f.FavoriteCityID = in.FavoriteCityID.Value
	}
	return f
}

func (f userFields) validate() fieldErrors {
	errs := validateUsername(f.Username)
	errs.text("bio", f.Bio, 500, false)
	if f.FavoriteCityID != nil {
		errs.id("favorite_city_id", *f.FavoriteCityID)
	}
	return errs
}

func (a *app) saveUser(ctx context.Context, id int, f userFields) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE users SET username = $2 WHERE id = $1`, id, f.Username); err != nil {
		return userWriteErr(err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_profiles (user_id, bio, favorite_city_id) VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE SET bio = EXCLUDED.bio, favorite_city_id = EXCLUDED.favorite_city_id`,
		id, f.Bio, f.FavoriteCityID); err != nil {
		return userWriteErr(err)
	}
	return tx.Commit(ctx)
}

// GET /api/me
func (a *app) getMe(w http.ResponseWriter, r *http.Request) {
	u, err := a.getUser(r.Context(), currentUserID(r))
	respond(w, http.StatusOK, u, err)
}

// PATCH /api/me changes only the sent fields; PUT /api/me replaces the profile.
func (a *app) updateMe(full bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in userInput
		if !decodeJSON(w, r, &in) {
			return
		}
		ctx := r.Context()
		uid := currentUserID(r)

		var f userFields
		if full {
			f = in.apply(userFields{})
		} else {
			cur, err := a.getUser(ctx, uid)
			if err != nil {
				fail(w, err)
				return
			}
			f = in.apply(userFields{Username: cur.Username, Bio: cur.Bio, FavoriteCityID: cur.FavoriteCityID})
		}
		if errs := f.validate(); len(errs) > 0 {
			fail(w, unprocessable(errs))
			return
		}
		if err := a.saveUser(ctx, uid, f); err != nil {
			fail(w, err)
			return
		}
		u, err := a.getUser(ctx, uid)
		respond(w, http.StatusOK, u, err)
	}
}

// DELETE /api/me removes the account together with its profile and favourites.
func (a *app) deleteMe(w http.ResponseWriter, r *http.Request) {
	tag, err := a.db.Exec(r.Context(), `DELETE FROM users WHERE id = $1`, currentUserID(r))
	if err != nil {
		fail(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, notFound("user"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type passwordInput struct {
	CurrentPassword *string `json:"current_password"`
	NewPassword     *string `json:"new_password"`
}

// PUT /api/me/password
func (a *app) changePassword(w http.ResponseWriter, r *http.Request) {
	var in passwordInput
	if !decodeJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	current, next := rawStr(in.CurrentPassword), rawStr(in.NewPassword)
	errs := fieldErrors{}
	if current == "" {
		errs["current_password"] = "is required"
	}
	validatePassword("new_password", next, errs)
	if len(errs) > 0 {
		fail(w, unprocessable(errs))
		return
	}

	var hash string
	if err := a.db.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, currentUserID(r)).Scan(&hash); err != nil {
		fail(w, noRows(err, "user"))
		return
	}
	// 422 (not 401) so the client does not treat a wrong current password as an expired session.
	if !checkPassword(hash, current) {
		fail(w, unprocessable(fieldErrors{"current_password": "is incorrect"}))
		return
	}
	newHash, err := hashPassword(next)
	if err != nil {
		fail(w, err)
		return
	}
	if _, err := a.db.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, currentUserID(r), newHash); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "password changed"})
}

// ---------------------------------------------------------------- seed

const demoPassword = "Password123"

var demoUsers = []string{"aigerim", "daniyar", "madina", "timur", "sergey", "dana", "arman", "alina", "nurlan", "zhanna"}

const seedProfilesSQL = `
INSERT INTO user_profiles (user_id, bio, favorite_city_id)
SELECT u.id, v.bio, c.id
FROM (VALUES
  ('aigerim', 'Weekend hiker, always looking for alpine lakes.', 'Almaty'),
  ('daniyar', 'Architecture fan.', 'Astana'),
  ('madina', 'Coffee and bazaars.', 'Almaty'),
  ('timur', 'Road trips across the steppe.', 'Atyrau'),
  ('sergey', 'Photographer.', 'Taraz'),
  ('dana', 'Family traveller.', 'Pavlodar'),
  ('arman', 'Tower climber.', 'Astana'),
  ('alina', 'Museum lover.', 'Almaty'),
  ('nurlan', 'History nerd.', 'Shymkent'),
  ('zhanna', 'Planning a trip to every city.', 'Karaganda')
) AS v(username, bio, city)
JOIN users u ON u.username = v.username
LEFT JOIN cities c ON c.name = v.city`

const seedFavoritesSQL = `
INSERT INTO favorites (user_id, place_id, note)
SELECT u.id, p.id, v.note
FROM (VALUES
  ('aigerim', 'Charyn Canyon', 'Go at sunrise.'),
  ('aigerim', 'Big Almaty Lake', 'Bring warm clothes.'),
  ('daniyar', 'Baiterek Tower', 'Book the ticket in advance.'),
  ('daniyar', 'Hazret Sultan Mosque', ''),
  ('madina', 'Green Bazaar', 'Try the dried fruit.'),
  ('madina', 'Zenkov Cathedral', ''),
  ('timur', 'Medeu Ice Rink', 'Weekend mornings are quieter.'),
  ('timur', 'Kok Tobe', ''),
  ('sergey', 'Aisha Bibi Mausoleum', 'Visit with a local guide.'),
  ('sergey', 'Panfilov Park', 'Good for photos in autumn.'),
  ('dana', 'Khan Shatyr', 'Indoor beach for kids.'),
  ('dana', 'Museum of the First President', ''),
  ('arman', 'Dostyk Plaza', ''),
  ('arman', 'Kok Tobe', 'Go for the sunset.'),
  ('alina', 'Museum of the First President', 'Plan at least two hours.'),
  ('alina', 'Green Bazaar', ''),
  ('nurlan', 'Aisha Bibi Mausoleum', ''),
  ('nurlan', 'Charyn Canyon', 'Long drive, plan a full day.'),
  ('zhanna', 'Khan Shatyr', ''),
  ('zhanna', 'Big Almaty Lake', 'Summer only.')
) AS v(username, place, note)
JOIN users u ON u.username = v.username
JOIN places p ON p.name = v.place`

// seedUsers creates the demo accounts (password: Password123) with their profiles and favourites.
// It runs only while the users table is empty.
func seedUsers(ctx context.Context, pool *pgxpool.Pool) error {
	var n int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	hash, err := hashPassword(demoPassword)
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO users (username, password_hash) SELECT u, $1 FROM unnest($2::text[]) AS u`, hash, demoUsers); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, seedProfilesSQL); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, seedFavoritesSQL); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type scanner interface {
	Scan(dest ...any) error
}

const (
	pgForeignKeyViolation = "23503"
	pgUniqueViolation     = "23505"
)

var migrations = []string{
	// Accounts: one user has exactly one profile (one-to-one).
	`CREATE TABLE IF NOT EXISTS users (
	  id            SERIAL PRIMARY KEY,
	  username      TEXT NOT NULL,
	  password_hash TEXT NOT NULL,
	  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS users_username_lower_key ON users (LOWER(username))`,

	// Tokens revoked by logout (checked on every authenticated request until they expire).
	`CREATE TABLE IF NOT EXISTS revoked_tokens (
	  jti        TEXT PRIMARY KEY,
	  expires_at TIMESTAMPTZ NOT NULL
	)`,

	// owner_id = the user who created the row; NULL for the curated seed data (read-only for everyone).
	`CREATE TABLE IF NOT EXISTS cities (
	  id          SERIAL PRIMARY KEY,
	  name        TEXT NOT NULL,
	  country     TEXT NOT NULL DEFAULT '',
	  description TEXT NOT NULL DEFAULT '',
	  owner_id    INT REFERENCES users(id) ON DELETE SET NULL,
	  created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`ALTER TABLE cities ADD COLUMN IF NOT EXISTS owner_id INT REFERENCES users(id) ON DELETE SET NULL`,
	`CREATE UNIQUE INDEX IF NOT EXISTS cities_name_lower_key ON cities (LOWER(name))`,

	`CREATE TABLE IF NOT EXISTS categories (
	  id          SERIAL PRIMARY KEY,
	  name        TEXT NOT NULL,
	  description TEXT NOT NULL DEFAULT '',
	  owner_id    INT REFERENCES users(id) ON DELETE SET NULL,
	  created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`ALTER TABLE categories ADD COLUMN IF NOT EXISTS owner_id INT REFERENCES users(id) ON DELETE SET NULL`,
	`CREATE UNIQUE INDEX IF NOT EXISTS categories_name_lower_key ON categories (LOWER(name))`,

	`CREATE TABLE IF NOT EXISTS user_profiles (
	  user_id          INT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	  bio              TEXT NOT NULL DEFAULT '',
	  favorite_city_id INT REFERENCES cities(id) ON DELETE SET NULL
	)`,

	`CREATE TABLE IF NOT EXISTS places (
	  id          SERIAL PRIMARY KEY,
	  name        TEXT NOT NULL,
	  city_id     INT NOT NULL REFERENCES cities(id) ON DELETE RESTRICT,
	  category_id INT REFERENCES categories(id) ON DELETE SET NULL,
	  owner_id    INT REFERENCES users(id) ON DELETE SET NULL,
	  description TEXT NOT NULL DEFAULT '',
	  address     TEXT NOT NULL DEFAULT '',
	  photo       TEXT NOT NULL DEFAULT '',
	  created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`ALTER TABLE places ADD COLUMN IF NOT EXISTS owner_id INT REFERENCES users(id) ON DELETE SET NULL`,
	`CREATE INDEX IF NOT EXISTS places_city_id_idx ON places (city_id)`,
	`CREATE INDEX IF NOT EXISTS places_category_id_idx ON places (category_id)`,
	`CREATE INDEX IF NOT EXISTS places_owner_id_idx ON places (owner_id)`,

	// A review belongs to its author (user_id); one review per user and place.
	`CREATE TABLE IF NOT EXISTS reviews (
	  id         SERIAL PRIMARY KEY,
	  place_id   INT NOT NULL REFERENCES places(id) ON DELETE CASCADE,
	  user_id    INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	  rating     SMALLINT NOT NULL CHECK (rating BETWEEN 1 AND 5),
	  comment    TEXT NOT NULL DEFAULT '',
	  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	// Upgrade from the previous version, where reviews had a free-text author and no user.
	`ALTER TABLE reviews ADD COLUMN IF NOT EXISTS user_id INT REFERENCES users(id) ON DELETE CASCADE`,
	`DELETE FROM reviews WHERE user_id IS NULL`,
	`ALTER TABLE reviews ALTER COLUMN user_id SET NOT NULL`,
	`ALTER TABLE reviews DROP COLUMN IF EXISTS author`,
	`CREATE INDEX IF NOT EXISTS reviews_place_id_idx ON reviews (place_id)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS reviews_place_user_key ON reviews (place_id, user_id)`,

	// Favourite places: many-to-many between users and places.
	`CREATE TABLE IF NOT EXISTS favorites (
	  user_id    INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	  place_id   INT NOT NULL REFERENCES places(id) ON DELETE CASCADE,
	  note       TEXT NOT NULL DEFAULT '',
	  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	  PRIMARY KEY (user_id, place_id)
	)`,
	`CREATE INDEX IF NOT EXISTS favorites_place_id_idx ON favorites (place_id)`,
}

const seedSQL = `
WITH new_cities AS (
  INSERT INTO cities (name, country, description)
  SELECT * FROM (VALUES
    ('Almaty', 'Kazakhstan', 'Largest city of Kazakhstan, at the foot of the Trans-Ili Alatau.'),
    ('Astana', 'Kazakhstan', 'Capital of Kazakhstan, known for its futuristic architecture.'),
    ('Shymkent', 'Kazakhstan', 'Large southern city, one of the oldest in the country.'),
    ('Karaganda', 'Kazakhstan', 'Industrial city in the centre of the country.'),
    ('Aktobe', 'Kazakhstan', 'Industrial city in the west of the country.'),
    ('Taraz', 'Kazakhstan', 'Historic city on the Talas river, on the Great Silk Road.'),
    ('Pavlodar', 'Kazakhstan', 'City on the Irtysh river in the north-east.'),
    ('Atyrau', 'Kazakhstan', 'Oil city on the Ural river, near the Caspian Sea.'),
    ('Oral', 'Kazakhstan', 'City on the Ural river in the west of the country.'),
    ('Kostanay', 'Kazakhstan', 'Northern city on the Tobol river.')
  ) AS v(name, country, description)
  WHERE NOT EXISTS (SELECT 1 FROM cities)
  RETURNING id, name
), new_categories AS (
  INSERT INTO categories (name, description)
  SELECT * FROM (VALUES
    ('nature', 'Canyons, lakes, parks and mountains'),
    ('viewpoint', 'Panoramic spots and observation decks'),
    ('landmark', 'Iconic buildings and monuments'),
    ('entertainment', 'Leisure and family fun'),
    ('museum', 'Museums and galleries'),
    ('food', 'Bazaars, cafes and local cuisine'),
    ('park', 'City parks and gardens'),
    ('history', 'Historic sites and mausoleums'),
    ('sport', 'Sport and winter activities'),
    ('shopping', 'Malls and markets')
  ) AS v(name, description)
  WHERE NOT EXISTS (SELECT 1 FROM cities)
  RETURNING id, name
), new_places AS (
  INSERT INTO places (name, city_id, category_id, description, address)
  SELECT v.name, c.id, k.id, v.description, v.address
  FROM (VALUES
    ('Charyn Canyon', 'Almaty', 'nature', 'Red sandstone canyon, the Valley of Castles.', 'Charyn National Park'),
    ('Kok Tobe', 'Almaty', 'viewpoint', 'Hilltop with cable car and city panorama.', 'Kok Tobe Hill'),
    ('Big Almaty Lake', 'Almaty', 'nature', 'Turquoise alpine lake in the Trans-Ili Alatau.', 'Ile-Alatau National Park'),
    ('Medeu Ice Rink', 'Almaty', 'sport', 'High-mountain skating rink above the city.', 'Medeu Valley'),
    ('Zenkov Cathedral', 'Almaty', 'landmark', 'Wooden Orthodox cathedral built without nails.', 'Panfilov Park'),
    ('Panfilov Park', 'Almaty', 'park', 'Central park with tall trees and a fountain.', 'Panfilov St'),
    ('Green Bazaar', 'Almaty', 'food', 'Covered market with fresh produce and local dishes.', ''),
    ('Dostyk Plaza', 'Almaty', 'shopping', 'Shopping mall with international brands.', 'Dostyk Ave'),
    ('Baiterek Tower', 'Astana', 'landmark', 'Iconic observation tower with golden sphere.', 'Nurzhol Blvd'),
    ('Khan Shatyr', 'Astana', 'entertainment', 'Giant tent-shaped shopping and leisure centre.', '37 Turan Ave'),
    ('Hazret Sultan Mosque', 'Astana', 'landmark', 'One of the largest mosques in Central Asia.', ''),
    ('Museum of the First President', 'Astana', 'museum', 'Exhibits about the history of independent Kazakhstan.', ''),
    ('Aisha Bibi Mausoleum', 'Taraz', 'history', 'Medieval mausoleum with brick ornamentation.', '')
  ) AS v(name, city, category, description, address)
  JOIN new_cities c ON c.name = v.city
  JOIN new_categories k ON k.name = v.category
  RETURNING id, name
)
SELECT COUNT(*) FROM new_places`

// defaultPhotos maps a file from backend/images (shipped in the image as seed-photos/) to the curated
// seed place it shows. Applied on every start by applyDefaultPhotos; never overwrites an existing photo.
var defaultPhotos = map[string]string{
	"aisha.jpeg":    "Aisha Bibi Mausoleum",
	"baiterek.jpeg": "Baiterek Tower",
	"bal.jpeg":      "Big Almaty Lake",
	"bazar.jpeg":    "Green Bazaar",
	"charyn.jpeg":   "Charyn Canyon",
	"dostyk.jpg":    "Dostyk Plaza",
	"koktobe.jpeg":  "Kok Tobe",
	"medeu.jpeg":    "Medeu Ice Rink",
	"mosque.jpeg":   "Hazret Sultan Mosque",
	"museum.webp":   "Museum of the First President",
	"panfilov.jpeg": "Panfilov Park",
	"shatyr.jpeg":   "Khan Shatyr",
	"zenkov.jpg":    "Zenkov Cathedral",
}

func connectDB(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	const maxAttempts = 30
	const delay = 2 * time.Second

	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		pool, err := pgxpool.New(ctx, databaseURL)
		if err == nil {
			if err = pool.Ping(ctx); err == nil {
				err = migrate(ctx, pool)
			}
			if err == nil {
				return pool, nil
			}
			pool.Close()
		}
		lastErr = err
		log.Printf("database not ready (attempt %d/%d): %v", attempt, maxAttempts, err)
		time.Sleep(delay)
	}
	return nil, fmt.Errorf("database unavailable after %d attempts: %w", maxAttempts, lastErr)
}

func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	for i, stmt := range migrations {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("migration step %d: %w", i+1, err)
		}
	}
	if _, err := pool.Exec(ctx, seedSQL); err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	return nil
}

func pgErrorInfo(err error) (code, constraint string) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.ConstraintName
	}
	return "", ""
}

func noRows(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound(what)
	}
	return err
}

// exists returns 404 (naming `what`, e.g. "city") unless the row exists. `table` is always a
// literal from our own code, never user input.
func (a *app) exists(ctx context.Context, table, what string, id int) error {
	var found int
	err := a.db.QueryRow(ctx, `SELECT id FROM `+table+` WHERE id = $1`, id).Scan(&found)
	return noRows(err, what)
}

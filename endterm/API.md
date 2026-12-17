# City Insights API

Base URL: `http://localhost:8080` (or `http://localhost:3000` through the frontend's nginx proxy). All bodies are JSON (`Content-Type: application/json`) except the photo upload (multipart).

## Conventions

**Authentication.** `POST /api/auth/signup` or `/login` returns a JWT (HS256, 24 h). Send it as `Authorization: Bearer <token>`. `POST /api/auth/logout` revokes the token. Reading data is public; every write needs a token.

**Permissions.** Cities, categories, places and reviews have an owner (the creator / author). Only the owner can `PUT`/`PATCH`/`DELETE` them (otherwise **403**). Curated seed data has no owner and is read-only. Favorites and `/api/me/*` always belong to the token's user.

**Lists** (every collection endpoint) return

```json
{ "data": [ ... ], "meta": { "total": 25, "page": 2, "limit": 12, "pages": 3 } }
```

| query param | meaning |
|---|---|
| `q` | case-insensitive search (fields listed per endpoint) |
| `sort`, `order` | sort key (listed per endpoint) and `asc` / `desc` (each key has a sensible default) |
| `page` | 1-based page number (default 1) |
| `limit` | page size 1–100 (default 12) |

**Errors** always have the shape `{"error": "message", "details": {"field": "problem"}}` (`details` only for 422).

| status | when |
|---|---|
| 200 / 201 / 204 | OK / created (+`Location` header) / deleted, no body |
| 400 | malformed JSON, unknown field, wrong type, invalid id or query parameter |
| 401 | missing, invalid, expired or revoked token; wrong login |
| 403 | authenticated, but not the owner |
| 404 | resource not found, unknown route |
| 405 | method not allowed (`Allow` header lists the right ones) |
| 409 | duplicate name / username, second review of a place, city that still has places |
| 413 | photo larger than 5 MB |
| 422 | validation failed (`details` per field) |

## Data model

```
users 1──1 user_profiles          users 1──N reviews N──1 places
users N──N places  (favorites: note)      cities 1──N places N──1 categories
owner_id (users) on cities, categories, places
```

| model | fields |
|---|---|
| City | `id, name*, country, description, places_count, owner_id, created_at` |
| Category | `id, name*, description, places_count, owner_id, created_at` |
| Place | `id, name*, city_id*, city, category_id, category, address, description, photo_url, avg_rating, reviews_count, owner_id, owner, created_at` |
| Review | `id, place_id, user_id, author, rating* (1–5), comment, created_at` |
| User | `id, username, bio, favorite_city_id, favorite_city, created_at` |
| Favorite | the Place fields + `note, favorited_at` |

`*` required. `avg_rating` / `reviews_count` are computed from reviews.

## Endpoint index (45)

| # | method & path | auth | description |
|---|---|---|---|
| 1 | `GET /health` | – | liveness + DB check |
| 2 | `POST /api/auth/signup` | – | create account, returns token |
| 3 | `POST /api/auth/login` | – | log in, returns token |
| 4 | `POST /api/auth/logout` | token | revoke the current token |
| 5 | `GET /api/me` | token | current user + profile |
| 6 | `PUT /api/me` | token | replace profile |
| 7 | `PATCH /api/me` | token | partial profile update |
| 8 | `DELETE /api/me` | token | delete account |
| 9 | `PUT /api/me/password` | token | change password |
| 10 | `GET /api/me/places` | token | my places (same filters as places) |
| 11 | `GET /api/me/favorites` | token | my favorites |
| 12 | `POST /api/me/favorites` | token | add favorite |
| 13 | `GET /api/me/favorites/{place_id}` | token | one favorite |
| 14 | `PUT /api/me/favorites/{place_id}` | token | replace note |
| 15 | `PATCH /api/me/favorites/{place_id}` | token | change note |
| 16 | `DELETE /api/me/favorites/{place_id}` | token | remove favorite |
| 17 | `GET /api/cities` | – | list cities |
| 18 | `POST /api/cities` | token | create city |
| 19 | `GET /api/cities/{id}` | – | one city |
| 20 | `PUT /api/cities/{id}` | owner | replace city |
| 21 | `PATCH /api/cities/{id}` | owner | update city |
| 22 | `DELETE /api/cities/{id}` | owner | delete city (409 if it has places) |
| 23 | `GET /api/cities/{id}/places` | – | places of a city |
| 24 | `GET /api/categories` | – | list categories |
| 25 | `POST /api/categories` | token | create category |
| 26 | `GET /api/categories/{id}` | – | one category |
| 27 | `PUT /api/categories/{id}` | owner | replace category |
| 28 | `PATCH /api/categories/{id}` | owner | update category |
| 29 | `DELETE /api/categories/{id}` | owner | delete category (places become uncategorised) |
| 30 | `GET /api/categories/{id}/places` | – | places of a category |
| 31 | `GET /api/places` | – | list places |
| 32 | `POST /api/places` | token | create place |
| 33 | `GET /api/places/{id}` | – | one place |
| 34 | `PUT /api/places/{id}` | owner | replace place |
| 35 | `PATCH /api/places/{id}` | owner | update place |
| 36 | `DELETE /api/places/{id}` | owner | delete place (+ its reviews, favorites, photo) |
| 37 | `PUT /api/places/{id}/photo` | owner | upload photo (multipart) |
| 38 | `DELETE /api/places/{id}/photo` | owner | remove photo |
| 39 | `GET /api/places/{id}/reviews` | – | reviews of a place |
| 40 | `POST /api/places/{id}/reviews` | token | add my review |
| 41 | `GET /api/reviews/{id}` | – | one review |
| 42 | `PUT /api/reviews/{id}` | author | replace review |
| 43 | `PATCH /api/reviews/{id}` | author | update review |
| 44 | `DELETE /api/reviews/{id}` | author | delete review |
| 45 | `GET /uploads/{name}` | – | uploaded photo file |

## Authentication

### `POST /api/auth/signup`, `POST /api/auth/login`
Body: `{"username": "alex_1", "password": "at-least-8-chars"}`. Username 3–30 chars (letters, digits, `_`), unique case-insensitively; password 8–72 bytes (stored as a bcrypt hash).

`201` (signup) / `200` (login):
```json
{ "token": "eyJ…", "token_type": "Bearer", "expires_at": "2026-12-15T10:00:00Z",
  "user": { "id": 1, "username": "alex_1", "bio": "", "favorite_city_id": null, "favorite_city": null, "created_at": "…" } }
```
Errors: signup `409` username taken, `422` invalid; login `401` wrong username or password, `422` missing fields.

### `POST /api/auth/logout`  (token)
`204`. The token's id is stored as revoked until it would have expired; any later use returns `401`.

## Profile — `/api/me` (token)

| request | body | result |
|---|---|---|
| `GET /api/me` | – | User |
| `PATCH /api/me` | any of `username, bio (≤500), favorite_city_id (id or null)` | User (`409` username taken, `422`) |
| `PUT /api/me` | `username` required; omitted fields are reset | User |
| `PUT /api/me/password` | `{"current_password", "new_password"}` | `200 {"message": "password changed"}`; `422` if the current password is wrong |
| `DELETE /api/me` | – | `204`; removes profile, reviews, favorites; your places stay without an owner |

## Cities

`GET /api/cities` — `q` (name or country), `country` (exact), `sort` = `name` (default, asc) \| `places` (desc) \| `newest` (desc), `order`, `page`, `limit`.

`POST /api/cities` body `{"name": "Kokshetau", "country": "Kazakhstan", "description": ""}` → `201` City (owner = you). `409` name exists (case-insensitive), `422` invalid.
`GET /api/cities/{id}` → City. `PUT` replaces (name required), `PATCH` changes the sent fields. `DELETE` → `204`, `409` while the city still has places. `403` unless you own it.
`GET /api/cities/{id}/places` → places, same query parameters as `GET /api/places`.

## Categories

Same as cities without `country`: `GET /api/categories` (`q` in name/description, `sort` = `name` \| `places` \| `newest`), `POST`, `GET/PUT/PATCH/DELETE /api/categories/{id}`, `GET /api/categories/{id}/places`.

## Places

`GET /api/places`

| param | meaning |
|---|---|
| `q` | substring of name, description or address |
| `city`, `category` | exact name, case-insensitive |
| `min_rating` | 0–5, keeps places whose average rating is ≥ value |
| `sort` | `rating` (default, desc) \| `reviews` (desc) \| `name` (asc) \| `newest` (desc) |
| `order`, `page`, `limit` | see Conventions |

```
GET /api/places?q=lake&city=Almaty&min_rating=4&sort=name&page=1&limit=6
```

`POST /api/places` (token) body `{"name": "…", "city_id": 1, "category_id": 3 | null, "address": "", "description": ""}` → `201` Place with `Location` header. `422` if `name` or `city_id` is missing, or the city / category does not exist.
`GET /api/places/{id}` → Place. `PUT` (replace; `name` and `city_id` required) / `PATCH` (partial; `category_id: null` clears it) / `DELETE` → owner only (`403` otherwise).
`GET /api/me/places` — places you created, same query parameters.

**Photo.** `PUT /api/places/{id}/photo` — `multipart/form-data`, field `photo`, JPEG/PNG/WebP, ≤ 5 MB (`413` larger, `422` wrong type or missing). Returns the Place with `photo_url` (`/uploads/<file>`). `DELETE /api/places/{id}/photo` → `204`, `404` if there is none.

## Reviews

`GET /api/places/{id}/reviews` — `q` (comment), `rating` (1–5, exact), `user_id`, `sort` = `newest` (default, desc) \| `rating` (desc), `order`, `page`, `limit`. `404` if the place does not exist.

`POST /api/places/{id}/reviews` (token) body `{"rating": 5, "comment": "…"}`. The author is the token's user; `409` if you already reviewed this place; `422` rating outside 1–5.

`GET /api/reviews/{id}` → Review. `PUT` (replace; `rating` required) / `PATCH` / `DELETE` — author only.

## Favorites — `/api/me/favorites` (token)

`GET` — `q` (place name or note), `sort` = `added` (default, desc) \| `name` \| `rating`, `order`, `page`, `limit`. Each item is a Place plus `note`, `favorited_at`.
`POST` `{"place_id": 5, "note": "optional"}` → `201`; `409` already saved; `422` unknown place.
`GET/PUT/PATCH/DELETE /api/me/favorites/{place_id}` — `PUT`/`PATCH` body `{"note": "…"}` (≤ 500 chars); `404` if not in your favorites.

## Example errors

```json
HTTP 422  { "error": "validation failed", "details": { "name": "is required", "city_id": "is required" } }
HTTP 403  { "error": "only the owner can change this place" }
HTTP 409  { "error": "you have already reviewed this place; edit your review instead" }
HTTP 400  { "error": "sort must be one of: name, newest, rating, reviews" }
HTTP 401  { "error": "invalid or expired token" }
```

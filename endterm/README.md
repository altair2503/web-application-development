# City Insights

A guide to places worth visiting in a city. Visitors browse, search and filter places; registered users add their own places and photos, review places, and keep a personal list of favourites with notes.

**Stack:** Go REST API (`net/http`, PostgreSQL 16 via `pgx`, JWT) · React SPA (Vite, React Router) · Docker Compose (`frontend` + `api` + `db`).

- API reference: **[API.md](API.md)**
- Postman: **[postman/](postman/)** — collection (127 requests, 262 assertions) + environment

## Run

```bash
cp .env.example .env        # set POSTGRES_PASSWORD and JWT_SECRET (16+ random chars: openssl rand -hex 32)
docker compose up --build
```

- App: http://localhost:3000 (nginx serves the React build and proxies `/api` and `/uploads` to the API)
- API: http://localhost:8080 (e.g. `curl localhost:8080/api/places`)

There are **no built-in accounts**: sign up in the app. First start creates the tables and seeds reference data only (10 cities, 10 categories, 13 curated places). Upgrading from an older version of this project: run `docker compose down -v` once to start with a clean database.

## What guests and signed-in users can do

| | guest | signed-in user |
|---|---|---|
| browse, search, filter, sort places; read reviews, cities, categories | ✅ | ✅ |
| add / edit / delete **own** places, upload photos | – | ✅ |
| add / edit / delete **own** cities and categories | – | ✅ |
| write, edit, delete **own** review (one per place) | – | ✅ |
| favourites with personal notes; "My places"; profile; change password; delete account | – | ✅ |

Curated seed data has no owner and is read-only. Editing someone else's data returns `403`.

## Requirements checklist

| requirement | where |
|---|---|
| Frontend + REST API + relational DB | `frontend/`, `backend/`, PostgreSQL |
| ≥ 3 models with relations, data-access layer | 1–1 `users`↔`user_profiles`; 1–N city→places, category→places, place→reviews, user→places/reviews; N–N `users`↔`places` via `favorites`; SQL through `pgx` (parameterised queries, pool, transactions) |
| ≥ 12 endpoints incl. related data | 45 — [API.md](API.md#endpoint-index-45); e.g. `GET /api/cities/{id}/places`, `GET /api/places/{id}/reviews` |
| Validation, status codes, error handling | strict JSON decoding, per-field `422 details`, `400/401/403/404/405/409/413/422`, uniform `{"error": …}`, panic recovery |
| Auth: signup, login, logout, protected routes, permissions | bcrypt + HS256 JWT; logout **revokes** the token server-side; frontend `RequireAuth` routes; owner-only writes (`403`) |
| Guest vs user content | table above |
| Filtering, search, sorting, pagination via query params | `q`, filters, `sort`, `order`, `page`, `limit` on every list; responses carry `meta` (total, pages) |
| Frontend CRUD | places, reviews, cities, categories, favourites, profile |
| API calls separated from UI | `frontend/src/services/` — components never call `fetch` |
| Routes + query params survive reload | filters, sort and page live in the URL (`useUrlParams`); login redirect uses `?next=`; nginx falls back to `index.html` |
| API docs + Postman | `API.md`, `postman/` |
| No secrets in the repo, no demo accounts | `.env` is git-ignored, only `.env.example` is committed; users register themselves |

## Data model

```
users 1──1 user_profiles
users 1──N places   (owner, SET NULL)      cities 1──N places (RESTRICT)
users 1──N reviews  (CASCADE)              categories 1──N places (SET NULL)
places 1──N reviews (CASCADE)              users N──N places via favorites (CASCADE)
revoked_tokens(jti, expires_at)            unique (place_id, user_id) on reviews
```

Tables are created and seeded automatically on startup (`backend/main/db.go`). A place's `avg_rating` and `reviews_count` are computed from its reviews.

## Docker

- `backend/Dockerfile` — multi-stage: `golang:1.23-alpine` builds a static binary, `alpine` runs it as a non-root user.
- `frontend/Dockerfile` — multi-stage: `node:22-alpine` builds the Vite bundle, `nginx` serves it.
- Healthchecks: `db` (`pg_isready`) → `api` (`/health`) → `frontend`; each waits for the previous one to be healthy.
- Volumes: `city_insights_pg_data` (database), `city_insights_uploads` (photos). `docker compose down -v` wipes both.
- Network `city-insights-net`; Postgres is published on `127.0.0.1:5432` only.

## Project layout

```
backend/main/
  main.go        startup, route table, JSON 404/405, logging + recover middleware
  db.go          migrations and seed data
  httpx.go       errors, JSON decoding, list params (search/sort/pagination), ownership check
  auth.go        JWT, bcrypt, requireAuth, signup / login / logout
  users.go       /api/me, password change
  cities.go categories.go places.go reviews.go favorites.go photos.go   resources
  *_test.go      unit tests (no database needed)
frontend/src/
  services/      http.js + one service per resource (the only code that calls the API)
  hooks/         useAsync, useUrlParams, useDebouncedSearch
  context/       AuthContext (session, token expiry, logout)
  components/    Header, PlaceCard, ReviewsSection, RequireAuth, ui (Loader, ErrorBox, Pagination…)
  pages/         PlacesList (also "My places"), PlaceDetail, PlaceFormPage, Catalog (cities/categories),
                 Favorites, Profile, Login, Signup
postman/         collection, environment, sample.png (for the photo upload)
```

## Testing

```bash
cd backend && go test ./main/...      # unit tests

# Postman collection from the command line (stack must be running)
npx newman run postman/City-Insights.postman_collection.json \
  -e postman/City-Insights.postman_environment.json --working-dir postman
```

In the Postman app: import the collection and the environment, select *City Insights local*, and set Settings → General → *Working directory* to the `postman` folder (for the photo upload request). The collection creates two users with random names and deletes everything it created, so it can be re-run.

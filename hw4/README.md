# City Insights — final project

Places worth visiting in a city. **Go** REST API (standard library `net/http`, PostgreSQL 16 via `pgx`, JWT auth) + **React** SPA (Vite, React Router), run as three services with Docker Compose: `frontend`, `api`, `db`.

- Full endpoint reference: **[API.md](API.md)** (method, URL, parameters/body, responses, errors for every endpoint)
- Postman: **[postman/](postman/)** — collection with a request and test assertions for every endpoint

## Requirements checklist

| requirement | how it is met |
|---|---|
| ≥ 3 related entities | `cities`, `categories`, `places`, `reviews`, `users`, `user_profiles`, `favorites` |
| one-to-one | `users` 1—1 `user_profiles` (bio, favourite city) |
| one-to-many | city 1→N places, category 1→N places, place 1→N reviews |
| many-to-many | `users` N↔N `places` through `favorites` (with a personal note) |
| ≥ 10 records per table | seeded on first start: 10 cities, 10 categories, 13 places, 21 reviews, 10 users, 10 profiles, 20 favourites |
| public GET + protected writes | all `GET` on data are public; `POST/PUT/PATCH/DELETE` need a JWT |
| signup / login / JWT | `POST /api/auth/signup`, `POST /api/auth/login`, HS256 token, 24 h |
| protected routes in the frontend | `/profile` (username, bio, favourite city, password change) and `/favorites` (saved places with notes) |
| logo and place photos | SVG logo (header + favicon); signed-in users upload JPEG/PNG/WebP photos (≤ 5 MB) on the place page, places without a photo get a coloured category placeholder |
| loading / errors / JWT handling | loading states, error boxes with per-field details, token expiry handled, automatic sign-out on 401 |
| Relational DB + data-access layer | PostgreSQL 16; SQL through the `pgx` driver (parameterised queries, connection pool) |
| ≥ 10 endpoints | 42 endpoints + `/health` |
| GET / POST / PUT / PATCH / DELETE | all five, on every resource (`/api/me` and favourites included) |
| Endpoints on related data | `GET /api/cities/{id}/places`, `GET /api/categories/{id}/places`, `GET` + `POST /api/places/{id}/reviews` |
| Validation + proper status/error responses | 400 / 401 / 404 / 405 / 409 / 422, uniform `{"error": ...}` body with per-field `details` |
| Documentation | [API.md](API.md) (including the Authentication section) |
| Postman collection | [postman/City-Insights.postman_collection.json](postman/City-Insights.postman_collection.json) |

## Data model

```
cities 1 ──< N places N >── 1 categories
                │
                1
                │
                N
             reviews
```

| relationship | foreign key | on delete |
|---|---|---|
| city → places | `places.city_id` (required) | RESTRICT — city with places can't be deleted (409) |
| category → places | `places.category_id` (optional) | SET NULL — places become uncategorised |
| place → reviews | `reviews.place_id` (required) | CASCADE — reviews are deleted with their place |

A place's `avg_rating` and `reviews_count` are computed from its reviews (not stored twice).
Tables are created automatically on startup and seeded with 2 cities, 4 categories, 5 places and 11 reviews on the first start.

## Architecture
```
client ──:3000──> [ frontend (nginx + React build) ] ──/api──> [ api (Go) ] ──city-insights-net──> [ db (postgres:16-alpine) ]
client ──:8080──────────────────────────────────────────────────────> [ api (Go) ]
                                                                              │
                                                              named volume city_insights_pg_data
```

## Run
```bash
cp .env.example .env      # set JWT_SECRET (16+ random characters) and the DB values
docker compose up --build
```
- Frontend: http://localhost:3000 (nginx serves the React app and forwards `/api` to the API)
- API: http://localhost:8080, e.g. `curl localhost:8080/api/places`

Demo accounts (seeded on first start): `aigerim`, `daniyar`, `madina`, `timur`, `sergey`, `dana`, `arman`, `alina`, `nurlan`, `zhanna`, password **`Password123`**.

Places have no photos in the seed data (a coloured placeholder is shown); open a place while logged in and press “Upload photo”. Seed data is written only into an empty database. If you started the project before, run `docker compose down -v` once to get the full seed data.

## Docker pieces
- **Dockerfile** (`backend/`): multi-stage — `golang:1.23-alpine` builds a static binary, `alpine` runs it (small image).
- **Dockerfile** (`frontend/`): multi-stage — `node:22-alpine` builds the Vite bundle, `nginx:1.27-alpine` serves it and proxies `/api` to the API service (same origin, no CORS needed).
- **Volume** `city_insights_uploads`: uploaded place photos (`UPLOAD_DIR=/data/uploads` in the API container) survive restarts.
- **Network** `city-insights-net`: services reach each other by name (`DB_HOST=db`); Postgres port 5432 is not published to the host.
- **Volume** `city_insights_pg_data`: DB files survive `docker compose down`; `docker compose down -v` wipes them (fresh schema + seed on next start).
- **Env vars** from `.env` (`POSTGRES_*`, `DB_HOST`, `DB_PORT`, `APP_PORT`, `JWT_SECRET`, `FRONTEND_PORT`); `.env` is gitignored, `.env.example` is committed.
- **Healthcheck + `depends_on: service_healthy`**: API starts only once Postgres accepts connections (API also retries on connect).

## Project layout
```
backend/main/
  main.go         startup, route table (writes wrapped in requireAuth), JSON 404/405, middleware
  db.go           schema migrations, seed data, DB error helpers
  httpx.go        error model, strict JSON decoding, id/query parsing, validation helpers
  auth.go         JWT (HS256), bcrypt, requireAuth middleware, signup / login
  users.go        User + profile (one-to-one): /api/me, password change, demo-user seed
  favorites.go    Favorite (many-to-many users ↔ places): /api/me/favorites
  photos.go       place photo upload (multipart), delete, and serving /uploads/{name}
  cities.go, categories.go, places.go, reviews.go   entities: model, validation, SQL, handlers
  *_test.go       unit tests (no database needed)
frontend/
  src/api.js        fetch wrapper: Bearer token, JSON errors, 401 → sign out
  src/auth.jsx      auth context: login/signup/logout, token expiry, current user
  src/components.jsx  Logo, PlacePhoto, Loader, ErrorBox, Stars, RequireAuth (protected routes)
  public/logo.svg   logo / favicon
  src/pages/        PlacesList, PlaceDetail, Login, Signup, Favorites, Profile
  nginx.conf        serves the build, proxies /api to the api service
postman/          collection (with an Auth folder that stores the token) + local environment
API.md            endpoint documentation
```

## Test with Postman
Import `postman/City-Insights.postman_collection.json` and `postman/City-Insights.postman_environment.json`, select the *City Insights local* environment and run the collection top to bottom (Collection Runner). Folder `0b. Auth` logs in and stores the JWT that the other requests send. Requests that create data save the new ids into collection variables used by later requests, and the last folder deletes everything again, so the run can be repeated. Or from the command line:
```bash
npx newman run postman/City-Insights.postman_collection.json -e postman/City-Insights.postman_environment.json
```

## Unit tests
```bash
cd backend/main && go test ./...
```

## Upgrading from the first version (single `places` table)
A database created by the first version is upgraded automatically on start: distinct city and category names become rows in `cities` / `categories` and places are linked by foreign key. The old free-text `rating` column is dropped — ratings now come from reviews. Or start clean with `docker compose down -v`.

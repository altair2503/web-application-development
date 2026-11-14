# City Insights — midterm project

REST API for places worth visiting in a city. **Go** (standard library `net/http`) + **PostgreSQL 16** via the `pgx` driver, run with Docker Compose.

- Full endpoint reference: **[API.md](API.md)** (method, URL, parameters/body, responses, errors for every endpoint)
- Postman: **[postman/](postman/)** — collection with a request and test assertions for every endpoint

## Requirements checklist

| requirement | how it is met |
|---|---|
| ≥ 3 related entities | `cities`, `categories`, `places`, `reviews` |
| ≥ 2 relationships, ≥ 1 one-to-many | city 1→N places, category 1→N places, place 1→N reviews (all one-to-many, enforced by foreign keys) |
| Relational DB + data-access layer | PostgreSQL 16; SQL through the `pgx` driver (parameterised queries, connection pool) |
| ≥ 10 endpoints | 26 data endpoints + `/health` |
| GET / POST / PUT / PATCH / DELETE | all five, on every resource |
| Endpoints on related data | `GET /api/cities/{id}/places`, `GET /api/categories/{id}/places`, `GET` + `POST /api/places/{id}/reviews` |
| Validation + proper status/error responses | 400 / 404 / 405 / 409 / 422, uniform `{"error": ...}` body with per-field `details` |
| Documentation | [API.md](API.md) |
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
client ──:8080──> [ api (Go, custom Dockerfile) ] ──city-insights-net──> [ db (postgres:16-alpine) ]
                                                                              │
                                                              named volume city_insights_pg_data
```

## Run
```bash
cp .env.example .env      # edit values if needed
docker compose up --build
curl localhost:8080/api/places
curl localhost:8080/api/cities/1/places
```

## Docker pieces
- **Dockerfile** (`backend/`): multi-stage — `golang:1.23-alpine` builds a static binary, `alpine` runs it (small image).
- **Network** `city-insights-net`: services reach each other by name (`DB_HOST=db`); Postgres port 5432 is not published to the host.
- **Volume** `city_insights_pg_data`: DB files survive `docker compose down`; `docker compose down -v` wipes them (fresh schema + seed on next start).
- **Env vars** from `.env` (`POSTGRES_*`, `DB_HOST`, `DB_PORT`, `APP_PORT`); `.env` is gitignored, `.env.example` is committed.
- **Healthcheck + `depends_on: service_healthy`**: API starts only once Postgres accepts connections (API also retries on connect).

## Project layout
```
backend/main/
  main.go         startup, route table, JSON 404/405, middleware (timeout, panic recovery, access log)
  db.go           schema migrations, seed data, DB error helpers
  httpx.go        error model, strict JSON decoding, id/query parsing, validation helpers
  cities.go       City: model, validation, SQL, handlers
  categories.go   Category: model, validation, SQL, handlers
  places.go       Place: model, validation, SQL, handlers (filtering, search)
  reviews.go      Review: model, validation, SQL, handlers
postman/          collection + local environment
API.md            endpoint documentation
```

## Test with Postman
Import `postman/City-Insights.postman_collection.json` and `postman/City-Insights.postman_environment.json`, select the *City Insights local* environment and run the collection top to bottom (Collection Runner). Requests that create data save the new ids into collection variables used by later requests, and the last folder deletes everything again, so the run can be repeated. Or from the command line:
```bash
npx newman run postman/City-Insights.postman_collection.json -e postman/City-Insights.postman_environment.json
```

## Upgrading from the first version (single `places` table)
A database created by the first version is upgraded automatically on start: distinct city and category names become rows in `cities` / `categories` and places are linked by foreign key. The old free-text `rating` column is dropped — ratings now come from reviews. Or start clean with `docker compose down -v`.

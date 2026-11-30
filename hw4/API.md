# City Insights API

REST API for places worth visiting in a city: **cities**, **categories**, **places** and **reviews**.
Go + PostgreSQL. Base URL: `http://localhost:8080`.

- [Conventions](#conventions) · [Data model](#data-model) · [Endpoint index](#endpoint-index)
- [Authentication](#authentication) · [Cities](#cities) · [Categories](#categories) · [Places](#places) · [Reviews](#reviews) · [Account and favourites](#account-and-favourites) · [Health](#health)

## Conventions

- Request and response bodies are JSON (`Content-Type: application/json`). Unknown fields in a request body are rejected.
- Text values are trimmed of surrounding whitespace before validation.
- `{id}` in a URL must be a positive integer (max 2147483647), otherwise `400`.
- Every error has the same shape: `{"error": "message"}`; validation errors (422) add `"details": {"field": "problem"}`.
- Timestamps are RFC 3339 / UTC.
- `PUT` replaces the whole resource: required fields must be sent again and omitted optional fields are reset (`""` / `null`).
  `PATCH` changes only the fields that are sent. In `PATCH`, `"category_id": null` clears a place's category.
- Create endpoints answer `201` with a `Location` header pointing at the new resource. Delete endpoints answer `204` with no body.
- **Authentication:** every `POST`, `PUT`, `PATCH` and `DELETE` on the data endpoints, and every `/api/me...` endpoint, requires `Authorization: Bearer <token>` (see [Authentication](#authentication)). Without a valid token the answer is `401`. All `GET` endpoints on cities, categories, places and reviews are public.

### Status codes

| code | meaning | when |
|---|---|---|
| 200 | OK | successful read / update |
| 201 | Created | successful create |
| 204 | No Content | successful delete |
| 400 | Bad Request | malformed JSON, unknown field, wrong JSON type, invalid `{id}` or query parameter, empty body |
| 404 | Not Found | the resource in the URL does not exist, or the route does not exist |
| 405 | Method Not Allowed | known path, unsupported method (response has an `Allow` header) |
| 409 | Conflict | duplicate city/category/username name; deleting a city that still has places; place already in favourites |
| 401 | Unauthorized | missing, invalid or expired token; login with wrong credentials |
| 422 | Unprocessable Entity | valid JSON that fails validation (missing/too long/out-of-range field, `city_id`/`category_id` that does not exist) |
| 500 | Internal Server Error | unexpected failure (details are logged, not returned) |

### Pagination and filtering

List endpoints for places and reviews accept `limit` (1–200, default 50) and `offset` (≥ 0, default 0).

## Data model

```
cities 1 ────< N places N >──── 1 categories          places N >──── 1 cities   (required)
                  │                                    places N >──── 1 categories (optional)
                  1
                  │
                  N
               reviews
```

| relationship | foreign key | on delete |
|---|---|---|
| city **1 → N** places | `places.city_id` NOT NULL | **RESTRICT** – a city that still has places cannot be deleted (409) |
| category **1 → N** places | `places.category_id` NULL | **SET NULL** – the places stay, but become uncategorised |
| place **1 → N** reviews | `reviews.place_id` NOT NULL | **CASCADE** – deleting a place deletes its reviews |

### City
| field | type | notes |
|---|---|---|
| id | integer | server-generated |
| name | string | **required**, ≤ 100 chars, unique (case-insensitive) |
| country | string | optional, ≤ 100 chars |
| description | string | optional, ≤ 1000 chars |
| places_count | integer | read-only, number of places in the city |
| created_at | string | read-only |

### Category
| field | type | notes |
|---|---|---|
| id | integer | server-generated |
| name | string | **required**, ≤ 50 chars, unique (case-insensitive) |
| description | string | optional, ≤ 500 chars |
| places_count | integer | read-only |
| created_at | string | read-only |

### Place
| field | type | notes |
|---|---|---|
| id | integer | server-generated |
| name | string | **required**, ≤ 150 chars |
| city_id | integer | **required**, must be an existing city |
| category_id | integer \| null | optional, must be an existing category |
| description | string | optional, ≤ 2000 chars |
| address | string | optional, ≤ 300 chars |
| city | string | read-only, name of the city |
| category | string \| null | read-only, name of the category |
| avg_rating | number | read-only, average of the place's review ratings, 1 decimal; `0` if no reviews |
| reviews_count | integer | read-only |
| photo_url | string | read-only, e.g. `/uploads/1-42f03f260584.png`; `""` when the place has no photo (set it with `PUT /api/places/{id}/photo`) |
| created_at | string | read-only |

### Review
| field | type | notes |
|---|---|---|
| id | integer | server-generated |
| place_id | integer | read-only; set from the URL when created, cannot be changed |
| author | string | **required**, ≤ 100 chars |
| rating | integer | **required**, 1–5 |
| comment | string | optional, ≤ 1000 chars |
| created_at | string | read-only |

## Endpoint index

| # | method | URL | description | success |
|---|---|---|---|---|
| 1 | GET | `/api/cities` | list cities | 200 |
| 2 | POST | `/api/cities` | create a city | 201 |
| 3 | GET | `/api/cities/{id}` | get a city | 200 |
| 4 | PUT | `/api/cities/{id}` | replace a city | 200 |
| 5 | PATCH | `/api/cities/{id}` | partially update a city | 200 |
| 6 | DELETE | `/api/cities/{id}` | delete a city | 204 |
| 7 | GET | `/api/cities/{id}/places` | **places of a city** | 200 |
| 8 | GET | `/api/categories` | list categories | 200 |
| 9 | POST | `/api/categories` | create a category | 201 |
| 10 | GET | `/api/categories/{id}` | get a category | 200 |
| 11 | PUT | `/api/categories/{id}` | replace a category | 200 |
| 12 | PATCH | `/api/categories/{id}` | partially update a category | 200 |
| 13 | DELETE | `/api/categories/{id}` | delete a category | 204 |
| 14 | GET | `/api/categories/{id}/places` | **places of a category** | 200 |
| 15 | GET | `/api/places` | list / filter / search places | 200 |
| 16 | POST | `/api/places` | create a place | 201 |
| 17 | GET | `/api/places/{id}` | get a place | 200 |
| 18 | PUT | `/api/places/{id}` | replace a place | 200 |
| 19 | PATCH | `/api/places/{id}` | partially update a place | 200 |
| 20 | DELETE | `/api/places/{id}` | delete a place (and its reviews) | 204 |
| 21 | GET | `/api/places/{id}/reviews` | **reviews of a place** | 200 |
| 22 | POST | `/api/places/{id}/reviews` | **add a review to a place** | 201 |
| 23 | GET | `/api/reviews/{id}` | get a review | 200 |
| 24 | PUT | `/api/reviews/{id}` | replace a review | 200 |
| 25 | PATCH | `/api/reviews/{id}` | partially update a review | 200 |
| 26 | DELETE | `/api/reviews/{id}` | delete a review | 204 |
| 27 | POST | `/api/auth/signup` | create an account, returns a token | 201 |
| 28 | POST | `/api/auth/login` | log in, returns a token | 200 |
| 29 | GET | `/api/me` | **current user and profile** (auth) | 200 |
| 30 | PUT | `/api/me` | replace profile (auth) | 200 |
| 31 | PATCH | `/api/me` | update username / bio / favourite city (auth) | 200 |
| 32 | DELETE | `/api/me` | delete own account (auth) | 204 |
| 33 | PUT | `/api/me/password` | change password (auth) | 200 |
| 34 | GET | `/api/me/favorites` | **my favourite places** (auth) | 200 |
| 35 | POST | `/api/me/favorites` | add a place to favourites (auth) | 201 |
| 36 | GET | `/api/me/favorites/{place_id}` | get one favourite (auth) | 200 |
| 37 | PUT | `/api/me/favorites/{place_id}` | replace the note (auth) | 200 |
| 38 | PATCH | `/api/me/favorites/{place_id}` | update the note (auth) | 200 |
| 39 | DELETE | `/api/me/favorites/{place_id}` | remove from favourites (auth) | 204 |
| 40 | PUT | `/api/places/{id}/photo` | **upload / replace the photo of a place** (auth) | 200 |
| 41 | DELETE | `/api/places/{id}/photo` | remove the photo of a place (auth) | 204 |
| 42 | GET | `/uploads/{name}` | the photo file itself (public) | 200 |
| – | GET | `/health` | liveness probe (not part of the data API) | 200 |

Endpoints 7, 14, 21 and 22 work with related data; 27–39 are the authentication, account and favourites endpoints; 40–42 are place photos. Any other method on a listed path returns `405`; any other path returns `404`.

---

## Cities

### 1. `GET /api/cities`
Lists all cities, ordered by name. No parameters.

**200**
```json
[
  {"id": 1, "name": "Almaty", "country": "Kazakhstan", "description": "Largest city of Kazakhstan, at the foot of the Trans-Ili Alatau.", "places_count": 3, "created_at": "2026-11-14T06:37:59Z"},
  {"id": 2, "name": "Astana", "country": "Kazakhstan", "description": "Capital of Kazakhstan, known for its futuristic architecture.", "places_count": 2, "created_at": "2026-11-14T06:37:59Z"}
]
```

### 2. `POST /api/cities`
Creates a city.

**Body**
```json
{"name": "Shymkent", "country": "Kazakhstan", "description": "Southern city"}
```
Only `name` is required.

**201** – the created city, `Location: /api/cities/3`
```json
{"id": 3, "name": "Shymkent", "country": "Kazakhstan", "description": "Southern city", "places_count": 0, "created_at": "2026-11-14T06:38:01Z"}
```
**Errors:** `400` malformed JSON / unknown field / wrong type · `409` a city with this name already exists · `422` `name` missing or too long.

### 3. `GET /api/cities/{id}`
**Path:** `id` – city id. **200** – a city object (see above).
**Errors:** `400` invalid id · `404` `{"error": "city not found"}`.

### 4. `PUT /api/cities/{id}`
Replaces the city. **Body:** same as create (`name` required; omitted `country` / `description` become `""`).
**200** – the updated city.
**Errors:** `400` · `404` city not found · `409` another city already has this name · `422` validation.

### 5. `PATCH /api/cities/{id}`
Updates only the fields in the body (any of `name`, `country`, `description`).
```json
{"description": "Updated text"}
```
**200** – the updated city. **Errors:** same as PUT.

### 6. `DELETE /api/cities/{id}`
**204** – no body.
**Errors:** `400` invalid id · `404` city not found · `409` `{"error": "city cannot be deleted while it still has places; delete or move them first"}`.

### 7. `GET /api/cities/{id}/places`
Places located in the city (related data). Accepts the same optional query parameters as [`GET /api/places`](#15-get-apiplaces) except `city`: `category`, `q`, `min_rating`, `limit`, `offset`.

```bash
curl "http://localhost:8080/api/cities/1/places?min_rating=4.5&limit=2"
```
**200** – array of place objects (best rated first). An existing city without places returns `[]`.
**Errors:** `400` invalid id / query parameter · `404` city not found.

---

## Categories

### 8. `GET /api/categories`
Lists all categories, ordered by name. **200** – array of category objects.
```json
[{"id": 1, "name": "nature", "description": "Canyons, lakes, parks and mountains", "places_count": 2, "created_at": "2026-11-14T06:37:59Z"}]
```

### 9. `POST /api/categories`
**Body:** `{"name": "museum", "description": "Museums and galleries"}` (`name` required).
**201** – the created category, with `Location` header.
**Errors:** `400` · `409` a category with this name already exists · `422` `name` missing or too long.

### 10. `GET /api/categories/{id}`
**200** – a category object. **Errors:** `400` invalid id · `404` category not found.

### 11. `PUT /api/categories/{id}`
Replaces the category. **Body:** as create. **200** – updated category.
**Errors:** `400` · `404` · `409` duplicate name · `422`.

### 12. `PATCH /api/categories/{id}`
Updates only the fields sent (`name`, `description`). **200** – updated category. **Errors:** as PUT.

### 13. `DELETE /api/categories/{id}`
**204** – no body. Places in the category are **not** deleted; their `category_id` becomes `null`.
**Errors:** `400` · `404` category not found.

### 14. `GET /api/categories/{id}/places`
Places in the category (related data). Accepts `city`, `q`, `min_rating`, `limit`, `offset` (see [`GET /api/places`](#15-get-apiplaces)).
**200** – array of place objects. **Errors:** `400` · `404` category not found.

---

## Places

### 15. `GET /api/places`
Lists places, best rated first (then by id). All query parameters are optional and combine with AND.

| parameter | type | description |
|---|---|---|
| `city` | string | city name, case-insensitive exact match |
| `category` | string | category name, case-insensitive exact match |
| `q` | string | case-insensitive substring of the place name |
| `min_rating` | number 0–5 | only places with `avg_rating` ≥ this value |
| `limit` | integer 1–200 | page size, default 50 |
| `offset` | integer ≥ 0 | rows to skip, default 0 |

```bash
curl "http://localhost:8080/api/places?city=almaty&category=nature&min_rating=4.5"
```
**200**
```json
[
  {
    "id": 2, "name": "Charyn Canyon",
    "description": "Red sandstone canyon, the Valley of Castles.", "address": "Charyn National Park",
    "city_id": 1, "city": "Almaty", "category_id": 1, "category": "nature",
    "avg_rating": 5, "reviews_count": 2, "created_at": "2026-11-14T06:37:59Z"
  }
]
```
**Errors:** `400` invalid `limit`, `offset` or `min_rating`.

### 16. `POST /api/places`
Creates a place in an existing city.

**Body**
```json
{
  "name": "Medeu",
  "city_id": 1,
  "category_id": 1,
  "description": "High-mountain skating rink",
  "address": "Gornaya St"
}
```
`name` and `city_id` are required; `category_id` is optional.

**201** – the created place (with `city`, `category`, `avg_rating: 0`, `reviews_count: 0`), `Location: /api/places/6`.
**Errors**
- `400` malformed JSON / unknown field / wrong type (e.g. `"city_id": "abc"`)
- `422` validation: `{"error": "validation failed", "details": {"city_id": "city does not exist"}}`; also for missing `name` / `city_id`, or a `category_id` that does not exist.

### 17. `GET /api/places/{id}`
**200** – a place object. **Errors:** `400` invalid id · `404` `{"error": "place not found"}`.

### 18. `PUT /api/places/{id}`
Replaces the place. **Body:** as create (`name`, `city_id` required; omitted `category_id` becomes `null`, omitted `description` / `address` become `""`).
**200** – the updated place. **Errors:** `400` · `404` · `422`.

### 19. `PATCH /api/places/{id}`
Updates only the fields sent (`name`, `city_id`, `category_id`, `description`, `address`).
```json
{"address": "New address"}
```
```json
{"category_id": null}
```
The second example removes the place's category. **200** – the updated place. **Errors:** as PUT.

### 20. `DELETE /api/places/{id}`
**204** – no body. The place's reviews are deleted with it. **Errors:** `400` · `404` place not found.

### 21. `GET /api/places/{id}/reviews`
Reviews of the place, newest first (related data). **Query:** `limit` (1–200, default 50), `offset`.
**200**
```json
[
  {"id": 12, "place_id": 2, "author": "Aigerim", "rating": 5, "comment": "Great place!", "created_at": "2026-11-14T06:40:11Z"}
]
```
An existing place without reviews returns `[]`. **Errors:** `400` invalid id / `limit` / `offset` · `404` place not found.

### 22. `POST /api/places/{id}/reviews`
Adds a review to the place; `place_id` comes from the URL.

**Body**
```json
{"author": "Aigerim", "rating": 5, "comment": "Great place!"}
```
`author` and `rating` (integer 1–5) are required.

**201** – the created review, `Location: /api/reviews/12`. The place's `avg_rating` and `reviews_count` update accordingly.
**Errors:** `400` malformed JSON / `"rating": 4.5` (not an integer) · `404` place not found · `422` `{"error": "validation failed", "details": {"rating": "must be an integer between 1 and 5"}}`.

### 40. `PUT /api/places/{id}/photo`  (auth)
Uploads the photo of a place, replacing the previous one (the old file is deleted).
**Body:** `multipart/form-data` with one file field named `photo` — JPEG, PNG or WebP, at most 5 MB. The type is detected from the file content, not from its name.
```bash
curl -X PUT http://localhost:8080/api/places/1/photo -H "Authorization: Bearer $TOKEN" -F photo=@charyn.jpg
```
**200** – the updated place (`photo_url` is set).
**Errors:** `400` not multipart · `401` no/invalid token · `404` place not found · `413` file larger than 5 MB · `422` `photo` missing or not JPEG/PNG/WebP.

### 41. `DELETE /api/places/{id}/photo`  (auth)
**204** – no body. **Errors:** `400` · `401` · `404` place not found, or the place has no photo. Deleting a place also deletes its photo file.

### 42. `GET /uploads/{name}`
Public, cacheable file download of a stored photo (use the `photo_url` from a place). **404** `{"error": "photo not found"}`.

---

## Reviews

### 23. `GET /api/reviews/{id}`
**200** – a review object. **Errors:** `400` invalid id · `404` `{"error": "review not found"}`.

### 24. `PUT /api/reviews/{id}`
Replaces the review. **Body:** `{"author": "...", "rating": 4, "comment": "..."}` (`author`, `rating` required). `place_id` cannot be changed.
**200** – the updated review. **Errors:** `400` · `404` · `422`.

### 25. `PATCH /api/reviews/{id}`
Updates only the fields sent (`author`, `rating`, `comment`).
```json
{"rating": 4}
```
**200** – the updated review. **Errors:** as PUT.

### 26. `DELETE /api/reviews/{id}`
**204** – no body. **Errors:** `400` · `404` review not found.

## Authentication

Login uses a **JWT** (HS256, signed with the server secret `JWT_SECRET`, valid 24 hours). Send it on protected requests:

```
Authorization: Bearer <token>
```

Passwords are stored as bcrypt hashes. A token of a deleted account stops working immediately.

### `POST /api/auth/signup`  (public)
**Body:** `{"username": "nurlan_k", "password": "Password123"}`
- `username`: 3–30 characters, letters, digits and `_`, unique (case-insensitive).
- `password`: 8–72 characters.

**201**
```json
{"token": "eyJhbGciOi...", "token_type": "Bearer", "expires_at": "2026-12-01T16:00:00Z",
 "user": {"id": 11, "username": "nurlan_k", "bio": "", "favorite_city_id": null, "favorite_city": null, "created_at": "2026-11-30T16:00:00Z"}}
```
**Errors:** `400` malformed JSON · `409` username already taken · `422` validation (`details` per field).

### `POST /api/auth/login`  (public)
**Body:** `{"username": "aigerim", "password": "Password123"}` → **200**, same body as signup.
**Errors:** `400` · `401` `{"error": "invalid username or password"}` · `422` missing field.

### Users and profile (one-to-one)
Every user has exactly one profile row (`user_profiles`). The profile holds `bio` and an optional favourite city.

### `GET /api/me`  (auth)
**200** – the user object: `{"id", "username", "bio", "favorite_city_id", "favorite_city", "created_at"}`.

### `PATCH /api/me`  (auth)
Changes only the fields sent: `username`, `bio` (≤ 500 chars), `favorite_city_id` (existing city, or `null` to clear).
```json
{"username": "aigerim_new", "favorite_city_id": 3}
```
**200** – the updated user. **Errors:** `409` username taken · `422` validation or unknown city.

### `PUT /api/me`  (auth)
Replaces the profile: `username` required; omitted `bio` becomes `""`, omitted `favorite_city_id` becomes `null`. Same responses as PATCH.

### `PUT /api/me/password`  (auth)
**Body:** `{"current_password": "Password123", "new_password": "Newpass123"}`
**200** `{"message": "password changed"}`.
**Errors:** `401` no/invalid token · `422` `{"details": {"current_password": "is incorrect"}}` or new password too short/long. A wrong current password is `422`, not `401`, so the client does not log the user out.

### `DELETE /api/me`  (auth)
Deletes the account with its profile and favourites. **204**.

---

## Account and favourites

Favourites are the many-to-many link between users and places (`favorites` table, primary key `(user_id, place_id)`). Every item carries the place plus the user's own `note`.

Item shape:
```json
{"id": 1, "name": "Charyn Canyon", "description": "...", "address": "...", "city_id": 1, "city": "Almaty",
 "category_id": 1, "category": "nature", "avg_rating": 5, "reviews_count": 2, "created_at": "...",
 "note": "Go at sunrise.", "favorited_at": "2026-11-14T06:40:00Z"}
```

### `GET /api/me/favorites`  (auth)
Lists my favourites, newest first. **200** – array of items.

### `POST /api/me/favorites`  (auth)
**Body:** `{"place_id": 13, "note": "Test note"}` (`note` optional, ≤ 500 chars).
**201** – the created item, `Location: /api/me/favorites/13`.
**Errors:** `409` place already in favourites · `422` `place_id` missing or does not exist.

### `GET /api/me/favorites/{place_id}`  (auth)
**200** – one item. **Errors:** `400` invalid id · `404` `{"error": "favorite not found"}`.

### `PATCH /api/me/favorites/{place_id}`  (auth)
**Body:** `{"note": "Updated"}` → **200** the updated item. **Errors:** `404` · `422`.

### `PUT /api/me/favorites/{place_id}`  (auth)
Replaces the note (omitted `note` becomes `""`). Same responses as PATCH.

### `DELETE /api/me/favorites/{place_id}`  (auth)
**204** – no body. **Errors:** `400` · `404` favorite not found.

---

## Health

### `GET /health`
Liveness probe for Docker / load balancers; checks the database connection.
**200** `{"status": "ok"}` · **503** `{"error": "database unavailable"}`.

---

## Example error responses

```http
POST /api/places                       → 422
{"error": "validation failed", "details": {"city_id": "is required", "name": "is required"}}

POST /api/cities  (body: {"name": "x", "bogus": 1})  → 400
{"error": "unknown field \"bogus\""}

DELETE /api/cities/1                   → 409
{"error": "city cannot be deleted while it still has places; delete or move them first"}

PATCH /api/places                      → 405   (header: Allow: GET, POST)
{"error": "method PATCH not allowed on this path"}
```

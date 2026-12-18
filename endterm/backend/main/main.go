package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type app struct {
	db        *pgxpool.Pool
	jwtSecret []byte
	uploadDir string // where place photos are stored
}

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	secret := os.Getenv("JWT_SECRET")
	if len(secret) < minSecretSize {
		log.Fatalf("JWT_SECRET must be set and at least %d characters long", minSecretSize)
	}

	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "./uploads"
	}
	if err := os.MkdirAll(uploadDir, 0o755); err != nil {
		log.Fatalf("upload dir: %v", err)
	}

	pool, err := connectDB(context.Background(), databaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer pool.Close()

	a := &app{db: pool, jwtSecret: []byte(secret), uploadDir: uploadDir}
	if err := a.applyDefaultPhotos(context.Background(), seedPhotoDir); err != nil {
		log.Fatalf("default photos: %v", err)
	}

	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           middleware(a.routes()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	log.Printf("listening on :%s", port)
	log.Fatal(srv.ListenAndServe())
}

func (a *app) routes() http.Handler {
	rt := newRouter()

	rt.handle("GET", "/health", a.health)

	// authentication (public) and the signed-in user's own resources
	rt.handle("POST", "/api/auth/signup", a.signup)
	rt.handle("POST", "/api/auth/login", a.login)
	rt.handle("POST", "/api/auth/logout", a.requireAuth(a.logout))
	rt.handle("GET", "/api/me", a.requireAuth(a.getMe))
	rt.handle("PUT", "/api/me", a.requireAuth(a.updateMe(true)))
	rt.handle("PATCH", "/api/me", a.requireAuth(a.updateMe(false)))
	rt.handle("DELETE", "/api/me", a.requireAuth(a.deleteMe))
	rt.handle("PUT", "/api/me/password", a.requireAuth(a.changePassword))
	rt.handle("GET", "/api/me/places", a.requireAuth(a.listMyPlaces))
	rt.handle("GET", "/api/me/favorites", a.requireAuth(a.listFavoritesHandler))
	rt.handle("POST", "/api/me/favorites", a.requireAuth(a.createFavorite))
	rt.handle("GET", "/api/me/favorites/{place_id}", a.requireAuth(a.getFavoriteHandler))
	rt.handle("PUT", "/api/me/favorites/{place_id}", a.requireAuth(a.updateFavorite(true)))
	rt.handle("PATCH", "/api/me/favorites/{place_id}", a.requireAuth(a.updateFavorite(false)))
	rt.handle("DELETE", "/api/me/favorites/{place_id}", a.requireAuth(a.deleteFavorite))

	// cities (1) ─> places (N)
	rt.handle("GET", "/api/cities", a.listCities)
	rt.handle("POST", "/api/cities", a.requireAuth(a.createCity))
	rt.handle("GET", "/api/cities/{id}", a.getCityHandler)
	rt.handle("PUT", "/api/cities/{id}", a.requireAuth(a.updateCityHandler(false)))
	rt.handle("PATCH", "/api/cities/{id}", a.requireAuth(a.updateCityHandler(true)))
	rt.handle("DELETE", "/api/cities/{id}", a.requireAuth(ownedDelete(a.loadOwnedCity, a.deleteCity)))
	rt.handle("GET", "/api/cities/{id}/places", a.listCityPlaces)

	// categories (1) ─> places (N)
	rt.handle("GET", "/api/categories", a.listCategories)
	rt.handle("POST", "/api/categories", a.requireAuth(a.createCategory))
	rt.handle("GET", "/api/categories/{id}", a.getCategoryHandler)
	rt.handle("PUT", "/api/categories/{id}", a.requireAuth(a.updateCategoryHandler(false)))
	rt.handle("PATCH", "/api/categories/{id}", a.requireAuth(a.updateCategoryHandler(true)))
	rt.handle("DELETE", "/api/categories/{id}", a.requireAuth(ownedDelete(a.loadOwnedCategory, a.deleteCategory)))
	rt.handle("GET", "/api/categories/{id}/places", a.listCategoryPlaces)

	// places (1) ─> reviews (N)
	rt.handle("GET", "/api/places", a.listPlaces)
	rt.handle("POST", "/api/places", a.requireAuth(a.createPlace))
	rt.handle("GET", "/api/places/{id}", a.getPlaceHandler)
	rt.handle("PUT", "/api/places/{id}", a.requireAuth(a.updatePlaceHandler(false)))
	rt.handle("PATCH", "/api/places/{id}", a.requireAuth(a.updatePlaceHandler(true)))
	rt.handle("DELETE", "/api/places/{id}", a.requireAuth(a.deletePlaceHandler))
	rt.handle("PUT", "/api/places/{id}/photo", a.requireAuth(a.setPlacePhoto))
	rt.handle("DELETE", "/api/places/{id}/photo", a.requireAuth(a.deletePlacePhoto))
	rt.handle("GET", "/api/places/{id}/reviews", a.listPlaceReviews)
	rt.handle("POST", "/api/places/{id}/reviews", a.requireAuth(a.createPlaceReview))

	rt.handle("GET", "/api/reviews/{id}", a.getReviewHandler)
	rt.handle("PUT", "/api/reviews/{id}", a.requireAuth(a.updateReviewHandler(false)))
	rt.handle("PATCH", "/api/reviews/{id}", a.requireAuth(a.updateReviewHandler(true)))
	rt.handle("DELETE", "/api/reviews/{id}", a.requireAuth(ownedDelete(a.loadOwnReview, a.deleteReview)))

	// uploaded place photos (public, immutable file names)
	rt.mux.HandleFunc("GET /uploads/{name}", a.servePhoto)

	return rt.build()
}

// health is a liveness probe for Docker / load balancers; it is not part of the data API.
func (a *app) health(w http.ResponseWriter, r *http.Request) {
	if err := a.db.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type router struct {
	mux     *http.ServeMux
	methods map[string][]string // path -> methods registered for it
}

func newRouter() *router {
	return &router{mux: http.NewServeMux(), methods: map[string][]string{}}
}

func (rt *router) handle(method, path string, h http.HandlerFunc) {
	rt.mux.HandleFunc(method+" "+path, h)
	rt.methods[path] = append(rt.methods[path], method)
}

func (rt *router) build() http.Handler {
	for path, methods := range rt.methods {
		sort.Strings(methods)
		allow := strings.Join(methods, ", ")
		// ServeMux prefers the method-specific patterns above; this catches the other methods.
		rt.mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Allow", allow)
			writeError(w, http.StatusMethodNotAllowed, "method "+r.Method+" not allowed on this path")
		})
	}
	rt.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "route not found")
	})
	return rt.mux
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (s *statusRecorder) WriteHeader(code int) {
	if !s.wrote {
		s.status, s.wrote = code, true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if !s.wrote {
		s.status, s.wrote = http.StatusOK, true
	}
	return s.ResponseWriter.Write(b)
}

func middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		defer func() {
			if p := recover(); p != nil {
				log.Printf("panic: %v\n%s", p, debug.Stack())
				if !rec.wrote {
					writeError(rec, http.StatusInternalServerError, "internal server error")
				}
			}
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Round(time.Millisecond))
		}()
		next.ServeHTTP(rec, r.WithContext(ctx))
	})
}

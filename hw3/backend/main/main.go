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
	db *pgxpool.Pool
}

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	pool, err := connectDB(context.Background(), databaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer pool.Close()

	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           middleware((&app{db: pool}).routes()),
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

	// cities (1) ─> places (N)
	rt.handle("GET", "/api/cities", a.listCities)
	rt.handle("POST", "/api/cities", a.createCity)
	rt.handle("GET", "/api/cities/{id}", a.getCityHandler)
	rt.handle("PUT", "/api/cities/{id}", a.updateCityHandler(false))
	rt.handle("PATCH", "/api/cities/{id}", a.updateCityHandler(true))
	rt.handle("DELETE", "/api/cities/{id}", a.deleteCityHandler)
	rt.handle("GET", "/api/cities/{id}/places", a.listCityPlaces)

	// categories (1) ─> places (N)
	rt.handle("GET", "/api/categories", a.listCategories)
	rt.handle("POST", "/api/categories", a.createCategory)
	rt.handle("GET", "/api/categories/{id}", a.getCategoryHandler)
	rt.handle("PUT", "/api/categories/{id}", a.updateCategoryHandler(false))
	rt.handle("PATCH", "/api/categories/{id}", a.updateCategoryHandler(true))
	rt.handle("DELETE", "/api/categories/{id}", a.deleteCategoryHandler)
	rt.handle("GET", "/api/categories/{id}/places", a.listCategoryPlaces)

	// places (1) ─> reviews (N)
	rt.handle("GET", "/api/places", a.listPlaces)
	rt.handle("POST", "/api/places", a.createPlace)
	rt.handle("GET", "/api/places/{id}", a.getPlaceHandler)
	rt.handle("PUT", "/api/places/{id}", a.updatePlaceHandler(false))
	rt.handle("PATCH", "/api/places/{id}", a.updatePlaceHandler(true))
	rt.handle("DELETE", "/api/places/{id}", a.deletePlaceHandler)
	rt.handle("GET", "/api/places/{id}/reviews", a.listPlaceReviews)
	rt.handle("POST", "/api/places/{id}/reviews", a.createPlaceReview)

	rt.handle("GET", "/api/reviews/{id}", a.getReviewHandler)
	rt.handle("PUT", "/api/reviews/{id}", a.updateReviewHandler(false))
	rt.handle("PATCH", "/api/reviews/{id}", a.updateReviewHandler(true))
	rt.handle("DELETE", "/api/reviews/{id}", a.deleteReviewHandler)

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

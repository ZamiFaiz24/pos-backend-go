package router

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ZamiFaiz24/pos-backend-go/internal/handler"
	"github.com/ZamiFaiz24/pos-backend-go/internal/repository"
)

func New(pool *pgxpool.Pool) http.Handler {
	r := chi.NewRouter()

	r.Get("/health", func(w http.ResponseWriter, req *http.Request) {
		if err := pool.Ping(req.Context()); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"status": "error", "database": "down",
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "ok", "database": "up",
		})
	})

	categories := handler.NewCategoryHandler(repository.NewCategoryRepo(pool))
	r.Route("/api/categories", func(r chi.Router) {
		r.Get("/", categories.List)
		r.Get("/{id}", categories.Get)
		r.Post("/", categories.Create)
		r.Put("/{id}", categories.Update)
		r.Delete("/{id}", categories.Delete)
	})

	suppliers := handler.NewSupplierHandler(repository.NewSupplierRepo(pool))
	r.Route("/api/suppliers", func(r chi.Router) {
		r.Get("/", suppliers.List)
		r.Get("/{id}", suppliers.Get)
		r.Post("/", suppliers.Create)
		r.Put("/{id}", suppliers.Update)
		r.Delete("/{id}", suppliers.Delete)
	})

	products := handler.NewProductHandler(repository.NewProductRepo(pool))
	r.Route("/api/products", func(r chi.Router) {
		r.Get("/", products.List)
		r.Get("/{id}", products.Get)
		r.Post("/", products.Create)
		r.Put("/{id}", products.Update)
		r.Delete("/{id}", products.Delete)
	})

	return r
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
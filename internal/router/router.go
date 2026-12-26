package router

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ZamiFaiz24/pos-backend-go/internal/handler"
	"github.com/ZamiFaiz24/pos-backend-go/internal/middleware"
	"github.com/ZamiFaiz24/pos-backend-go/internal/repository"
	"github.com/ZamiFaiz24/pos-backend-go/internal/service"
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

	userRepo := repository.NewUserRepo(pool)
	tokenRepo := repository.NewTokenRepo(pool)
	authH := handler.NewAuthHandler(service.NewAuthService(userRepo, tokenRepo))
	requireAuth := middleware.Auth(tokenRepo)

	categories := handler.NewCategoryHandler(repository.NewCategoryRepo(pool))
	suppliers := handler.NewSupplierHandler(repository.NewSupplierRepo(pool))
	products := handler.NewProductHandler(repository.NewProductRepo(pool))
	saleH := handler.NewSaleHandler(service.NewSaleService(pool, repository.NewSaleRepo()))

	r.Route("/api", func(r chi.Router) {
		r.Post("/login", authH.Login)

		r.Group(func(r chi.Router) {
			r.Use(requireAuth)
			r.Post("/logout", authH.Logout)
			r.Get("/user", authH.Me)
			r.Post("/sales", saleH.Create)
		})

		// Public reads. Writes require a token and the admin role.
		r.Route("/categories", func(r chi.Router) {
			r.Get("/", categories.List)
			r.Get("/{id}", categories.Get)
			r.Group(func(r chi.Router) {
				r.Use(requireAuth, middleware.Admin)
				r.Post("/", categories.Create)
				r.Put("/{id}", categories.Update)
				r.Delete("/{id}", categories.Delete)
			})
		})

		r.Route("/suppliers", func(r chi.Router) {
			r.Get("/", suppliers.List)
			r.Get("/{id}", suppliers.Get)
			r.Group(func(r chi.Router) {
				r.Use(requireAuth, middleware.Admin)
				r.Post("/", suppliers.Create)
				r.Put("/{id}", suppliers.Update)
				r.Delete("/{id}", suppliers.Delete)
			})
		})

		r.Route("/products", func(r chi.Router) {
			r.Get("/", products.List)
			r.Get("/{id}", products.Get)
			r.Group(func(r chi.Router) {
				r.Use(requireAuth, middleware.Admin)
				r.Post("/", products.Create)
				r.Put("/{id}", products.Update)
				r.Delete("/{id}", products.Delete)
			})
		})
	})

	return r
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
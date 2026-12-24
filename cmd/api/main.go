package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/joho/godotenv"

	"github.com/ZamiFaiz24/pos-backend-go/internal/config"
	"github.com/ZamiFaiz24/pos-backend-go/internal/database"
	"github.com/ZamiFaiz24/pos-backend-go/internal/router"
)

func main() {
	// Load .env for local development. Errors are ignored because
	// production sets variables directly in the environment.
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	pool, err := database.NewPool(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	srv := &http.Server{
		Addr:         ":" + cfg.AppPort,
		Handler:      router.New(pool),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	log.Printf("server running on :%s (env: %s)", cfg.AppPort, cfg.AppEnv)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
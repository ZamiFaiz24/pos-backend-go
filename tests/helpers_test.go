package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/joho/godotenv"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ZamiFaiz24/pos-backend-go/internal/database"
	"github.com/ZamiFaiz24/pos-backend-go/internal/router"
)

// setupTestServer resets the test database, seeds one category, one supplier,
// and one product, then returns the HTTP handler.
//
// After TRUNCATE ... RESTART IDENTITY, the seeded rows always get id 1,
// so tests can refer to them directly.
func setupTestServer(t *testing.T) http.Handler {
	t.Helper()

	_ = godotenv.Load("../.env")
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	pool, err := database.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	t.Cleanup(pool.Close)

	resetAndSeed(t, ctx, pool)
	return router.New(pool)
}

func resetAndSeed(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()

	_, err := pool.Exec(ctx, `
		TRUNCATE sale_items, sales, stock_movements, personal_access_tokens,
		         products, categories, suppliers, users
		RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seeds := []string{
		`INSERT INTO categories (name) VALUES ('Minuman')`,
		`INSERT INTO suppliers (name, contact_info) VALUES ('PT Test', '021-000-0001')`,
		`INSERT INTO products (category_id, supplier_id, sku, name, price_cents, stock)
		 VALUES (1, 1, 'SKU-001', 'Kopi Susu', 1800000, 50)`,
	}
	for _, q := range seeds {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
}

// doRequest sends a request straight into the handler, without starting a real server.
func doRequest(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
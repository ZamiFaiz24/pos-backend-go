package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"

	"github.com/ZamiFaiz24/pos-backend-go/internal/database"
	"github.com/ZamiFaiz24/pos-backend-go/internal/router"
)

const (
	adminEmail   = "admin@example.com"
	cashierEmail = "cashier@example.com"
	testPassword = "password"
)

// setupTestServer resets the test database, seeds users and master data,
// and returns the HTTP handler.
//
// After TRUNCATE ... RESTART IDENTITY, admin is id 1, cashier is id 2,
// category is id 1, supplier is id 1, and product is id 1.
// setupTestEnv resets and seeds the test database and returns the handler
// together with the pool, so tests can check tables directly.
func setupTestEnv(t *testing.T) (http.Handler, *pgxpool.Pool) {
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
	return router.New(pool), pool
}

// setupTestServer is the shorter form for tests that do not query tables directly.
func setupTestServer(t *testing.T) http.Handler {
	t.Helper()
	h, _ := setupTestEnv(t)
	return h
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

	// MinCost keeps tests fast. Production code uses bcrypt.DefaultCost.
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	seeds := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users (name, email, password_hash, role) VALUES ('Admin', $1, $2, 'admin')`,
			[]any{adminEmail, string(hash)}},
		{`INSERT INTO users (name, email, password_hash, role) VALUES ('Cashier', $1, $2, 'cashier')`,
			[]any{cashierEmail, string(hash)}},
		{`INSERT INTO categories (name) VALUES ('Minuman')`, nil},
		{`INSERT INTO suppliers (name, contact_info) VALUES ('PT Test', '021-000-0001')`, nil},
		{`INSERT INTO products (category_id, supplier_id, sku, name, price_cents, stock)
		  VALUES (1, 1, 'SKU-001', 'Kopi Susu', 1800000, 50)`, nil},
	}
	for _, s := range seeds {
		if _, err := pool.Exec(ctx, s.query, s.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
}

// doRequest sends a request straight into the handler. An empty token sends no Authorization header.
func doRequest(t *testing.T, h http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// loginAs calls the real /api/login endpoint and returns the token.
func loginAs(t *testing.T, h http.Handler, email string) string {
	t.Helper()

	body := fmt.Sprintf(`{"email":%q,"password":%q}`, email, testPassword)
	rec := doRequest(t, h, "", http.MethodPost, "/api/login", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s: status = %d, body: %s", email, rec.Code, rec.Body)
	}
	return decode(t, rec.Body.Bytes())["token"].(string)
}

func adminToken(t *testing.T, h http.Handler) string {
	t.Helper()
	return loginAs(t, h, adminEmail)
}

func cashierToken(t *testing.T, h http.Handler) string {
	t.Helper()
	return loginAs(t, h, cashierEmail)
}

func decode(t *testing.T, body []byte) map[string]any {
	t.Helper()

	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	return m
}

// formatID turns a JSON number (float64) into a URL-safe string id.
func formatID(id float64) string {
	return strconv.FormatInt(int64(id), 10)
}
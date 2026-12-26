package tests

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// queryInt runs a query that returns one integer, for checking table state.
func queryInt(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int64 {
	t.Helper()

	var n int64
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return n
}

// createProduct creates a product through the API and returns its id.
func createProduct(t *testing.T, h http.Handler, token, sku, name, price string, stock int) int64 {
	t.Helper()

	body := fmt.Sprintf(
		`{"category_id":1,"supplier_id":1,"sku":%q,"name":%q,"price":%q,"stock":%d}`,
		sku, name, price, stock)
	rec := doRequest(t, h, token, http.MethodPost, "/api/products", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create product: status = %d, body: %s", rec.Code, rec.Body)
	}
	return int64(decode(t, rec.Body.Bytes())["data"].(map[string]any)["id"].(float64))
}

func TestCreateSale_Valid(t *testing.T) {
	h, pool := setupTestEnv(t)
	token := cashierToken(t, h)

	rec := doRequest(t, h, token, http.MethodPost, "/api/sales",
		`{"items":[{"product_id":1,"quantity":2}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201. body: %s", rec.Code, rec.Body)
	}

	data := decode(t, rec.Body.Bytes())["data"].(map[string]any)
	if data["total_amount"] != "36000.00" {
		t.Errorf("total_amount = %v, want 36000.00", data["total_amount"])
	}
	if got := queryInt(t, pool, `SELECT stock FROM products WHERE id = 1`); got != 48 {
		t.Errorf("stock = %d, want 48", got)
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'out'`); got != 1 {
		t.Errorf("stock_movements = %d, want 1", got)
	}
}

func TestCreateSale_RequiresToken(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, "", http.MethodPost, "/api/sales",
		`{"items":[{"product_id":1,"quantity":1}]}`)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

// Empty items, zero quantity, duplicate product, and unknown product all return 422.
func TestCreateSale_Validation(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		wantField string
	}{
		{"empty items", `{"items":[]}`, "items"},
		{"quantity zero", `{"items":[{"product_id":1,"quantity":0}]}`, "quantity"},
		{"duplicate product", `{"items":[{"product_id":1,"quantity":1},{"product_id":1,"quantity":1}]}`, "items"},
		{"unknown product", `{"items":[{"product_id":999,"quantity":1}]}`, "product_id"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := setupTestServer(t)
			token := cashierToken(t, h)

			rec := doRequest(t, h, token, http.MethodPost, "/api/sales", tc.body)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422. body: %s", rec.Code, rec.Body)
			}

			errs := decode(t, rec.Body.Bytes())["errors"].(map[string]any)
			if _, ok := errs[tc.wantField]; !ok {
				t.Errorf("errors = %v, want key %q", errs, tc.wantField)
			}
		})
	}
}

// Product 1 is processed first because its id is lower. Its stock decrement
// must be rolled back when product 2 fails. No row may remain from the sale.
func TestCreateSale_InsufficientStock_RollsBackEverything(t *testing.T) {
	h, pool := setupTestEnv(t)
	admin := adminToken(t, h)
	cashier := cashierToken(t, h)

	lowID := createProduct(t, h, admin, "SKU-LOW", "Teh Botol", "5000", 1)

	body := fmt.Sprintf(`{"items":[{"product_id":1,"quantity":2},{"product_id":%d,"quantity":5}]}`, lowID)
	rec := doRequest(t, h, cashier, http.MethodPost, "/api/sales", body)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422. body: %s", rec.Code, rec.Body)
	}

	msg := decode(t, rec.Body.Bytes())["message"]
	if msg != "Insufficient stock for product: Teh Botol." {
		t.Errorf("message = %v", msg)
	}

	if got := queryInt(t, pool, `SELECT stock FROM products WHERE id = 1`); got != 50 {
		t.Errorf("product 1 stock = %d, want 50 (decrement must be rolled back)", got)
	}
	for _, q := range []string{
		`SELECT count(*) FROM sales`,
		`SELECT count(*) FROM sale_items`,
		`SELECT count(*) FROM stock_movements WHERE type = 'out'`,
	} {
		if got := queryInt(t, pool, q); got != 0 {
			t.Errorf("%s = %d, want 0 after rollback", q, got)
		}
	}
}

// Stored price must not change when the product price changes later (BR-05).
func TestCreateSale_PriceSnapshotSurvivesPriceChange(t *testing.T) {
	h, pool := setupTestEnv(t)
	admin := adminToken(t, h)
	cashier := cashierToken(t, h)

	rec := doRequest(t, h, cashier, http.MethodPost, "/api/sales",
		`{"items":[{"product_id":1,"quantity":1}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sale: status = %d, body: %s", rec.Code, rec.Body)
	}
	saleID := int64(decode(t, rec.Body.Bytes())["data"].(map[string]any)["id"].(float64))

	rec = doRequest(t, h, admin, http.MethodPut, "/api/products/1",
		`{"category_id":1,"sku":"SKU-001","name":"Kopi Susu","price":"25000","stock":0}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update price: status = %d, body: %s", rec.Code, rec.Body)
	}

	if got := queryInt(t, pool,
		`SELECT price_at_sale_cents FROM sale_items WHERE sale_id = $1`, saleID); got != 1800000 {
		t.Errorf("price_at_sale_cents = %d, want 1800000 (snapshot)", got)
	}
}

// 20 buyers compete for 10 units. Exactly 10 must succeed, the rest must get 422,
// and stock must end at 0, never below.
func TestCreateSale_Concurrent_NeverNegativeStock(t *testing.T) {
	h, pool := setupTestEnv(t)
	admin := adminToken(t, h)
	cashier := cashierToken(t, h)

	pid := createProduct(t, h, admin, "SKU-RACE", "Produk Rebutan", "1000", 10)
	body := fmt.Sprintf(`{"items":[{"product_id":%d,"quantity":1}]}`, pid)

	const buyers = 20
	var succeeded, rejected atomic.Int64
	var wg sync.WaitGroup

	for i := 0; i < buyers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := doRequest(t, h, cashier, http.MethodPost, "/api/sales", body)
			switch rec.Code {
			case http.StatusCreated:
				succeeded.Add(1)
			case http.StatusUnprocessableEntity:
				rejected.Add(1)
			default:
				t.Errorf("unexpected status %d: %s", rec.Code, rec.Body)
			}
		}()
	}
	wg.Wait()

	if s, r := succeeded.Load(), rejected.Load(); s != 10 || r != 10 {
		t.Errorf("succeeded = %d, rejected = %d, want 10 and 10", s, r)
	}
	if got := queryInt(t, pool, `SELECT stock FROM products WHERE id = $1`, pid); got != 0 {
		t.Errorf("final stock = %d, want 0", got)
	}
}
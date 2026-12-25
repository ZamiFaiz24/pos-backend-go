package tests

import (
	"encoding/json"
	"net/http"
	"testing"
)

func decode(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	return m
}

// Listing endpoint: checks response shape and pagination meta.
func TestListProducts(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, http.MethodGet, "/api/products?per_page=10", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", rec.Code, rec.Body)
	}

	body := decode(t, rec.Body.Bytes())
	data, ok := body["data"].([]any)
	if !ok || len(data) != 1 {
		t.Fatalf("data = %v, want 1 product", body["data"])
	}

	meta := body["meta"].(map[string]any)
	if meta["total"].(float64) != 1 {
		t.Errorf("meta.total = %v, want 1", meta["total"])
	}
	if meta["last_page"].(float64) != 1 {
		t.Errorf("meta.last_page = %v, want 1", meta["last_page"])
	}

	product := data[0].(map[string]any)
	if product["price"] != "18000.00" {
		t.Errorf("price = %v, want 18000.00 (stored as 1800000 cents)", product["price"])
	}
}

// Search filter should match by name.
func TestListProducts_Search(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, http.MethodGet, "/api/products?search=kopi", "")
	body := decode(t, rec.Body.Bytes())
	if n := len(body["data"].([]any)); n != 1 {
		t.Errorf("search=kopi returned %d items, want 1", n)
	}

	rec = doRequest(t, h, http.MethodGet, "/api/products?search=tidakada", "")
	body = decode(t, rec.Body.Bytes())
	if n := len(body["data"].([]any)); n != 0 {
		t.Errorf("search=tidakada returned %d items, want 0", n)
	}
}

// Create with valid input returns 201 and the price formatted back to a string.
func TestCreateProduct_Valid(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, http.MethodPost, "/api/products",
		`{"category_id":1,"supplier_id":1,"sku":"SKU-NEW","name":"Teh","price":"4000.50","stock":20}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201. body: %s", rec.Code, rec.Body)
	}

	data := decode(t, rec.Body.Bytes())["data"].(map[string]any)
	if data["price"] != "4000.50" {
		t.Errorf("price = %v, want 4000.50", data["price"])
	}
	if data["stock"].(float64) != 20 {
		t.Errorf("stock = %v, want 20", data["stock"])
	}
}

// Duplicate SKU must return 422 with the error on the sku field.
func TestCreateProduct_DuplicateSKU(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, http.MethodPost, "/api/products",
		`{"category_id":1,"sku":"SKU-001","name":"Duplikat","price":"1000","stock":1}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422. body: %s", rec.Code, rec.Body)
	}

	errs := decode(t, rec.Body.Bytes())["errors"].(map[string]any)
	if _, ok := errs["sku"]; !ok {
		t.Errorf("errors = %v, want key 'sku'", errs)
	}
}

// Missing stock on create must return 422 on the stock field.
func TestCreateProduct_StockRequired(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, http.MethodPost, "/api/products",
		`{"category_id":1,"sku":"SKU-X","name":"Tes","price":"1000"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422. body: %s", rec.Code, rec.Body)
	}

	errs := decode(t, rec.Body.Bytes())["errors"].(map[string]any)
	if _, ok := errs["stock"]; !ok {
		t.Errorf("errors = %v, want key 'stock'", errs)
	}
}

// BR-10: stock sent on update must be ignored.
func TestUpdateProduct_IgnoresStock(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, http.MethodPut, "/api/products/1",
		`{"category_id":1,"sku":"SKU-001","name":"Kopi Susu","price":"4500","stock":9999}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", rec.Code, rec.Body)
	}

	data := decode(t, rec.Body.Bytes())["data"].(map[string]any)
	if data["stock"].(float64) != 50 {
		t.Errorf("stock = %v, want 50 (seeded value, update must ignore stock)", data["stock"])
	}
	if data["price"] != "4500.00" {
		t.Errorf("price = %v, want 4500.00", data["price"])
	}
}

// Deleting a product that has never been sold must succeed.
func TestDeleteProduct(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, http.MethodDelete, "/api/products/1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", rec.Code, rec.Body)
	}

	rec = doRequest(t, h, http.MethodGet, "/api/products/1", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("after delete, status = %d, want 404", rec.Code)
	}
}
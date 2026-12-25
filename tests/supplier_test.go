package tests

import (
	"net/http"
	"testing"
)

func TestListSuppliers(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, "", http.MethodGet, "/api/suppliers", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", rec.Code, rec.Body)
	}

	data := decode(t, rec.Body.Bytes())["data"].([]any)
	if len(data) != 1 {
		t.Errorf("data has %d items, want 1 (seeded PT Test)", len(data))
	}
}

func TestCreateSupplier_Valid(t *testing.T) {
	h := setupTestServer(t)
	token := adminToken(t, h)

	rec := doRequest(t, h, token, http.MethodPost, "/api/suppliers",
		`{"name":"CV Maju","contact_info":"021-000-0002"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201. body: %s", rec.Code, rec.Body)
	}
}

// ADR-011: unique violation on contact_info must return 422 on that field.
func TestCreateSupplier_DuplicateContact(t *testing.T) {
	h := setupTestServer(t)
	token := adminToken(t, h)

	rec := doRequest(t, h, token, http.MethodPost, "/api/suppliers",
		`{"name":"Duplikat","contact_info":"021-000-0001"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422. body: %s", rec.Code, rec.Body)
	}

	errs := decode(t, rec.Body.Bytes())["errors"].(map[string]any)
	if _, ok := errs["contact_info"]; !ok {
		t.Errorf("errors = %v, want key 'contact_info'", errs)
	}
}

func TestUpdateSupplier(t *testing.T) {
	h := setupTestServer(t)
	token := adminToken(t, h)

	rec := doRequest(t, h, token, http.MethodPut, "/api/suppliers/1",
		`{"name":"PT Test Baru","contact_info":"021-000-0009"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", rec.Code, rec.Body)
	}

	data := decode(t, rec.Body.Bytes())["data"].(map[string]any)
	if data["name"] != "PT Test Baru" {
		t.Errorf("name = %v, want PT Test Baru", data["name"])
	}
}

// BR-08: deleting a supplier succeeds and the related product keeps its row
// with supplier_id set to NULL (ON DELETE SET NULL).
func TestDeleteSupplier_SetsProductSupplierNull(t *testing.T) {
	h := setupTestServer(t)
	token := adminToken(t, h)

	rec := doRequest(t, h, token, http.MethodDelete, "/api/suppliers/1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", rec.Code, rec.Body)
	}

	rec = doRequest(t, h, "", http.MethodGet, "/api/products/1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("product should still exist, status = %d", rec.Code)
	}

	data := decode(t, rec.Body.Bytes())["data"].(map[string]any)
	if data["supplier"] != nil {
		t.Errorf("supplier = %v, want null", data["supplier"])
	}
}
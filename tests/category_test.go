package tests

import (
	"net/http"
	"testing"
)

func TestListCategories(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, "", http.MethodGet, "/api/categories", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", rec.Code, rec.Body)
	}

	data := decode(t, rec.Body.Bytes())["data"].([]any)
	if len(data) != 1 {
		t.Errorf("data has %d items, want 1 (seeded Minuman)", len(data))
	}
}

func TestCreateCategory_Valid(t *testing.T) {
	h := setupTestServer(t)
	token := adminToken(t, h)

	rec := doRequest(t, h, token, http.MethodPost, "/api/categories", `{"name":"Snack"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201. body: %s", rec.Code, rec.Body)
	}

	data := decode(t, rec.Body.Bytes())["data"].(map[string]any)
	if data["name"] != "Snack" {
		t.Errorf("name = %v, want Snack", data["name"])
	}
}

func TestCreateCategory_NameRequired(t *testing.T) {
	h := setupTestServer(t)
	token := adminToken(t, h)

	rec := doRequest(t, h, token, http.MethodPost, "/api/categories", `{"name":""}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422. body: %s", rec.Code, rec.Body)
	}

	errs := decode(t, rec.Body.Bytes())["errors"].(map[string]any)
	if _, ok := errs["name"]; !ok {
		t.Errorf("errors = %v, want key 'name'", errs)
	}
}

func TestUpdateCategory(t *testing.T) {
	h := setupTestServer(t)
	token := adminToken(t, h)

	rec := doRequest(t, h, token, http.MethodPut, "/api/categories/1", `{"name":"Minuman Dingin"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", rec.Code, rec.Body)
	}

	data := decode(t, rec.Body.Bytes())["data"].(map[string]any)
	if data["name"] != "Minuman Dingin" {
		t.Errorf("name = %v, want Minuman Dingin", data["name"])
	}
}

// Category 1 is used by seeded product SKU-001, so delete must return 409.
func TestDeleteCategory_InUse(t *testing.T) {
	h := setupTestServer(t)
	token := adminToken(t, h)

	rec := doRequest(t, h, token, http.MethodDelete, "/api/categories/1", "")
	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409. body: %s", rec.Code, rec.Body)
	}
}

func TestDeleteCategory_Unused(t *testing.T) {
	h := setupTestServer(t)
	token := adminToken(t, h)

	created := doRequest(t, h, token, http.MethodPost, "/api/categories", `{"name":"Kosong"}`)
	id := decode(t, created.Body.Bytes())["data"].(map[string]any)["id"].(float64)

	rec := doRequest(t, h, token, http.MethodDelete, "/api/categories/"+formatID(id), "")
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200. body: %s", rec.Code, rec.Body)
	}
}

func TestGetCategory_NotFound(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, "", http.MethodGet, "/api/categories/999", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}
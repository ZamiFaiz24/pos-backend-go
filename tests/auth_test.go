package tests

import (
	"net/http"
	"strings"
	"testing"
)

func TestLogin_Valid(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, "", http.MethodPost, "/api/login",
		`{"email":"admin@example.com","password":"password"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", rec.Code, rec.Body)
	}

	token := decode(t, rec.Body.Bytes())["token"].(string)
	if !strings.Contains(token, "|") {
		t.Errorf("token = %q, want format {id}|{plain}", token)
	}
}

// Wrong password and unknown email must return the same message,
// so the response does not reveal which emails exist.
func TestLogin_WrongPasswordAndUnknownEmailLookTheSame(t *testing.T) {
	h := setupTestServer(t)

	wrongPass := doRequest(t, h, "", http.MethodPost, "/api/login",
		`{"email":"admin@example.com","password":"salah"}`)
	unknown := doRequest(t, h, "", http.MethodPost, "/api/login",
		`{"email":"tidakada@example.com","password":"password"}`)

	if wrongPass.Code != http.StatusUnauthorized || unknown.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d and %d, want both 401", wrongPass.Code, unknown.Code)
	}
	if wrongPass.Body.String() != unknown.Body.String() {
		t.Errorf("messages differ:\n  wrong password: %s\n  unknown email:  %s",
			wrongPass.Body, unknown.Body)
	}
}

func TestWrite_RequiresToken(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, "", http.MethodPost, "/api/categories", `{"name":"Tes"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestWrite_CashierForbidden(t *testing.T) {
	h := setupTestServer(t)
	token := cashierToken(t, h)

	rec := doRequest(t, h, token, http.MethodPost, "/api/categories", `{"name":"Tes"}`)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403. body: %s", rec.Code, rec.Body)
	}
}

// Public reads must keep working without a token.
func TestRead_PublicWithoutToken(t *testing.T) {
	h := setupTestServer(t)

	rec := doRequest(t, h, "", http.MethodGet, "/api/categories", "")
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestLogout_RevokesToken(t *testing.T) {
	h := setupTestServer(t)
	token := adminToken(t, h)

	rec := doRequest(t, h, token, http.MethodGet, "/api/user", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("before logout: status = %d, want 200", rec.Code)
	}

	rec = doRequest(t, h, token, http.MethodPost, "/api/logout", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("logout: status = %d, want 200", rec.Code)
	}

	rec = doRequest(t, h, token, http.MethodGet, "/api/user", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("after logout: status = %d, want 401", rec.Code)
	}
}
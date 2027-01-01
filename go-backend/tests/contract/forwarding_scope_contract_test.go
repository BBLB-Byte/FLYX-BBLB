package contract_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-backend/internal/auth"
	"go-backend/internal/http/response"
)

func TestForwardingOnlyScopeContract(t *testing.T) {
	const secret = "scope-contract-secret"
	router, _ := setupContractRouter(t, secret)
	admin, err := auth.GenerateToken(1, "admin_user", 0, secret)
	if err != nil {
		t.Fatal(err)
	}

	removed := []string{
		"/api/v1/inbound/list",
		"/api/v1/kernel/list",
		"/api/v1/subscription/list",
		"/api/v1/user/list",
		"/api/v1/user/create",
		"/api/v1/panel-sharing/list",
		"/api/v1/federation/share/list",
		"/api/v1/tunnel/user/tunnel",
		"/api/v1/inbound/relay/list",
		"/api/v1/open_api/sub_store",
	}
	for _, path := range removed {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set("Authorization", admin)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusNotFound {
			t.Fatalf("removed endpoint %s returned HTTP %d, want 404", path, res.Code)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/node/create", bytes.NewBufferString(`{"name":"no-address-yet"}`))
	req.Header.Set("Authorization", admin)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	var out response.R
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("decode node create: %v", err)
	}
	if out.Code != 0 {
		t.Fatalf("creating a server without address must succeed: %+v", out)
	}
}

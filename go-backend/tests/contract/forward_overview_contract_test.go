package contract_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/response"
	"go-backend/internal/store/repo"
)

func TestForwardOverviewContract(t *testing.T) {
	secret := "contract-jwt-secret"
	router, r := setupContractRouter(t, secret)
	now := time.Now().UnixMilli()

	if err := r.DB().Exec(`
		INSERT INTO tunnel(name, traffic_ratio, type, protocol, flow, created_time, updated_time, status, in_ip, inx)
		VALUES(?, 1.0, 1, 'tls', 99999, ?, ?, 1, NULL, 0)
	`, "overview-tunnel", now, now).Error; err != nil {
		t.Fatalf("insert tunnel: %v", err)
	}
	tunnelID := mustLastInsertID(t, r, "overview-tunnel")

	statuses := []int{1, 1, 1, 1, 1, 1, 1, 1, 0, -1}
	for i := 0; i < 10; i++ {
		inFlow := int64((i + 1) * 100)
		outFlow := int64((i + 1) * 50)
		if err := r.DB().Exec(`
			INSERT INTO forward(user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx)
			VALUES(1, 'admin_user', ?, ?, ?, 'fifo', ?, ?, ?, ?, ?, ?)
		`, fmt.Sprintf("overview-forward-%d", i), tunnelID, fmt.Sprintf("10.0.0.%d:443", i+1), inFlow, outFlow, now+int64(i), now+int64(i), statuses[i], i).Error; err != nil {
			t.Fatalf("insert forward %d: %v", i, err)
		}
	}

	adminToken, err := auth.GenerateToken(1, "admin_user", 0, secret)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/forward/overview", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Authorization", adminToken)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	var out response.R
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	if out.Code != 0 {
		t.Fatalf("overview failed: code=%d msg=%s", out.Code, out.Msg)
	}
	raw, err := json.Marshal(out.Data)
	if err != nil {
		t.Fatalf("remarshal overview data: %v", err)
	}
	var overview repo.ForwardOverview
	if err := json.Unmarshal(raw, &overview); err != nil {
		t.Fatalf("decode overview data: %v", err)
	}

	if overview.TotalCount != 10 || overview.ActiveCount != 8 || overview.PausedCount != 2 {
		t.Fatalf("unexpected counts: %+v", overview)
	}
	if overview.TotalInFlow != 5500 || overview.TotalOutFlow != 2750 {
		t.Fatalf("unexpected flow totals: %+v", overview)
	}
	if len(overview.TopForwards) != 6 || overview.TopForwards[0].ID == 0 {
		t.Fatalf("unexpected top list: %+v", overview.TopForwards)
	}
	for i := 0; i < len(overview.TopForwards)-1; i++ {
		left := overview.TopForwards[i].InFlow + overview.TopForwards[i].OutFlow
		right := overview.TopForwards[i+1].InFlow + overview.TopForwards[i+1].OutFlow
		if left < right {
			t.Fatalf("top list not descending: %+v", overview.TopForwards)
		}
	}
	// "Recent" follows creation time, not the manual list order (inx): the
	// newest eight are forwards 9..2 even though inx ASC would start at 0.
	if len(overview.RecentForwards) != 8 || overview.RecentForwards[0].Name != "overview-forward-9" || overview.RecentForwards[7].Name != "overview-forward-2" {
		t.Fatalf("unexpected recent list: %+v", overview.RecentForwards)
	}
	if len(overview.PausedForwards) != 2 || overview.PausedForwards[0].Status != 0 || overview.PausedForwards[1].Status != -1 {
		t.Fatalf("unexpected paused list: %+v", overview.PausedForwards)
	}
}

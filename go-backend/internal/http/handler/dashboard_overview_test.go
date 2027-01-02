package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestDashboardOverviewReturnsCompactServerAndTunnelSummary(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "dashboard-overview.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()
	nodes := []model.Node{
		{
			ID:                      1,
			Name:                    "香港 HKT",
			Secret:                  "dashboard-secret-1",
			ServerIP:                "203.0.113.11",
			ServerIPV4:              sql.NullString{String: "203.0.113.11", Valid: true},
			ServerHost:              sql.NullString{String: "hk.example.com", Valid: true},
			Port:                    "30000",
			Status:                  1,
			ForwardMode:             "nftables",
			TrafficResetDay:         5,
			ExpiryTime:              sql.NullInt64{Int64: now + 5*86400000, Valid: true},
			ExpiryReminderDismissed: 1,
			Region:                  "HK",
			RegionDetected:          "US",
		},
		{
			ID:       2,
			Name:     "日本 东京",
			Secret:   "dashboard-secret-2",
			ServerIP: "",
			Port:     "30000",
			Status:   0,
		},
	}
	for i := range nodes {
		if err := r.DB().Create(&nodes[i]).Error; err != nil {
			t.Fatalf("create node %d: %v", nodes[i].ID, err)
		}
	}

	tunnels := []model.Tunnel{
		{Name: "active-tunnel", Type: 1, Protocol: "tls", Flow: 99999, CreatedTime: now, UpdatedTime: now, Status: 1},
		{Name: "paused-tunnel", Type: 1, Protocol: "tls", Flow: 99999, CreatedTime: now, UpdatedTime: now, Status: 0},
	}
	for i := range tunnels {
		if err := r.DB().Create(&tunnels[i]).Error; err != nil {
			t.Fatalf("create tunnel %d: %v", i, err)
		}
	}

	h := &Handler{repo: r, nodeLatency: newNodeLatencyStore()}
	h.nodeLatency.results[1] = reachProbe{
		OK:        true,
		CheckedAt: now,
		Points: []latencyPoint{
			{Name: "unpinned", OK: true, LatencyMs: 40},
			{Name: "pinned", OK: true, Pinned: true, LatencyMs: 25},
		},
	}

	adminCtx := context.WithValue(context.Background(), middleware.ClaimsContextKey, auth.Claims{Sub: "1", RoleID: 0})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/dashboard/overview", nil).WithContext(adminCtx)
	res := httptest.NewRecorder()
	h.dashboardOverview(res, req)

	var body struct {
		Code int                    `json:"code"`
		Data repo.DashboardOverview `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response %q: %v", res.Body.String(), err)
	}
	if body.Code != 0 {
		t.Fatalf("code = %d: %s", body.Code, res.Body.String())
	}

	data := body.Data
	if data.ServerTotal != 2 || data.ServerOnline != 1 {
		t.Fatalf("server counts = total %d online %d, want 2/1", data.ServerTotal, data.ServerOnline)
	}
	if data.TunnelTotal != 2 || data.TunnelActive != 1 {
		t.Fatalf("tunnel counts = total %d active %d, want 2/1", data.TunnelTotal, data.TunnelActive)
	}
	if len(data.Servers) != 2 {
		t.Fatalf("servers = %+v, want 2 rows", data.Servers)
	}

	first := data.Servers[0]
	if first.ID != 1 || first.Name != "香港 HKT" || first.Status != 1 {
		t.Fatalf("first server identity = %+v", first)
	}
	if first.ServerIPv4 != "203.0.113.11" || first.ServerHost != "hk.example.com" {
		t.Fatalf("first server addresses = %+v", first)
	}
	if first.ForwardMode != "nftables" || first.TrafficResetDay != 5 || first.Region != "HK" || first.RegionDetected != "US" {
		t.Fatalf("first server display fields = %+v", first)
	}
	if first.LatencyMs != 25 {
		t.Fatalf("first server latency = %d, want pinned 25", first.LatencyMs)
	}
	if first.ExpiryReminderDismissed != 1 || first.ExpiryTime != now+5*86400000 {
		t.Fatalf("first server expiry fields = %+v", first)
	}

	second := data.Servers[1]
	if second.ID != 2 || second.Status != 0 || second.LatencyMs != 0 {
		t.Fatalf("second server = %+v", second)
	}
	if second.ServerIPv4 != "" || second.ServerIPv6 != "" || second.ServerHost != "" {
		t.Fatalf("null addresses must scan as empty strings: %+v", second)
	}

	// The payload must stay compact: no probe points or other full-list fields.
	if strings.Contains(res.Body.String(), "points") || strings.Contains(res.Body.String(), "sshConfig") {
		t.Fatalf("overview response leaked full node details: %s", res.Body.String())
	}

	// Non-admin callers are rejected.
	userCtx := context.WithValue(context.Background(), middleware.ClaimsContextKey, auth.Claims{Sub: "2", RoleID: 1})
	deniedReq := httptest.NewRequest(http.MethodPost, "/api/v1/dashboard/overview", nil).WithContext(userCtx)
	deniedRes := httptest.NewRecorder()
	h.dashboardOverview(deniedRes, deniedReq)
	if !strings.Contains(deniedRes.Body.String(), `"code":-1`) && !strings.Contains(deniedRes.Body.String(), `"code": -1`) {
		t.Fatalf("expected non-admin rejection, got %s", deniedRes.Body.String())
	}
}

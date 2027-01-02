package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// BenchmarkDashboardOverviewPayloadScaling compares the legacy full node and
// tunnel list requests with the compact dashboard overview endpoint.
// Run with:
//
//	go test ./internal/http/handler -run '^$' -bench BenchmarkDashboardOverviewPayloadScaling -benchtime=1x
func BenchmarkDashboardOverviewPayloadScaling(b *testing.B) {
	for _, count := range []int{20, 100, 300} {
		b.Run(fmt.Sprintf("servers=%d", count), func(b *testing.B) {
			r, err := repo.Open(filepath.Join(b.TempDir(), "dashboard-perf.db"))
			if err != nil {
				b.Fatalf("open repo: %v", err)
			}
			b.Cleanup(func() { _ = r.Close() })

			now := time.Now().UnixMilli()
			nodes := make([]model.Node, 0, count)
			for i := 0; i < count; i++ {
				nodes = append(nodes, model.Node{
					Name:            fmt.Sprintf("perf-server-%d", i),
					Secret:          fmt.Sprintf("perf-secret-%d", i),
					ServerIP:        fmt.Sprintf("203.0.113.%d", i%250+1),
					Port:            "30000-39999",
					Status:          1,
					Region:          "HK",
					TrafficResetDay: 1,
				})
			}
			if err := r.DB().CreateInBatches(&nodes, 100).Error; err != nil {
				b.Fatalf("seed nodes: %v", err)
			}
			tunnels := make([]model.Tunnel, 0, count)
			for i := 0; i < count; i++ {
				tunnels = append(tunnels, model.Tunnel{
					Name:        fmt.Sprintf("perf-tunnel-%d", i),
					Type:        1,
					Protocol:    "tls",
					Flow:        99999,
					CreatedTime: now,
					UpdatedTime: now,
					Status:      1,
				})
			}
			if err := r.DB().CreateInBatches(&tunnels, 100).Error; err != nil {
				b.Fatalf("seed tunnels: %v", err)
			}

			h := New(r, "perf-jwt-secret")
			points := []latencyPoint{
				{Name: "beijing", Pinned: true, OK: true, LatencyMs: 37},
				{Name: "shanghai", Pinned: true, OK: true, LatencyMs: 42},
				{Name: "guangdong", OK: true, LatencyMs: 45},
				{Name: "sichuan", OK: true, LatencyMs: 51},
				{Name: "zhejiang", OK: true, LatencyMs: 44},
				{Name: "hubei", OK: true, LatencyMs: 48},
			}
			for _, node := range nodes {
				h.nodeLatency.results[node.ID] = reachProbe{OK: true, CheckedAt: now, Points: points}
			}

			adminCtx := context.WithValue(context.Background(), middleware.ClaimsContextKey, auth.Claims{Sub: "1", RoleID: 0})
			request := func(fn http.HandlerFunc, path string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodPost, path, nil).WithContext(adminCtx)
				res := httptest.NewRecorder()
				fn(res, req)
				return res
			}

			// Warm up.
			_ = request(h.nodeList, "/api/v1/node/list")
			_ = request(h.tunnelList, "/api/v1/tunnel/list")
			_ = request(h.dashboardOverview, "/api/v1/dashboard/overview")

			var legacyBytes, overviewBytes int
			var legacyMicros, overviewMicros int64
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				start := time.Now()
				nodeRes := request(h.nodeList, "/api/v1/node/list")
				tunnelRes := request(h.tunnelList, "/api/v1/tunnel/list")
				legacyMicros += time.Since(start).Microseconds()
				legacyBytes += nodeRes.Body.Len() + tunnelRes.Body.Len()

				start = time.Now()
				overviewRes := request(h.dashboardOverview, "/api/v1/dashboard/overview")
				overviewMicros += time.Since(start).Microseconds()
				overviewBytes += overviewRes.Body.Len()
			}
			b.StopTimer()

			divisor := int64(b.N)
			b.ReportMetric(float64(legacyBytes)/float64(b.N), "legacy-bytes")
			b.ReportMetric(float64(overviewBytes)/float64(b.N), "overview-bytes")
			b.ReportMetric(float64(legacyMicros)/float64(divisor), "legacy-us")
			b.ReportMetric(float64(overviewMicros)/float64(divisor), "overview-us")
		})
	}
}

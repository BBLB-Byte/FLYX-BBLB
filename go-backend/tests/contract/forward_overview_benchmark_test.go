package contract_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/auth"
	httpserver "go-backend/internal/http"
	"go-backend/internal/http/handler"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// BenchmarkForwardOverviewPayloadScaling compares the legacy full-list
// endpoint with the compact dashboard overview endpoint. It is a benchmark,
// so it is not part of the normal test runtime; run with:
// go test ./tests/contract -run '^$' -bench BenchmarkForwardOverviewPayloadScaling -benchtime=1x
func BenchmarkForwardOverviewPayloadScaling(b *testing.B) {
	const secret = "contract-jwt-secret"

	for _, count := range []int{100, 1000, 5000} {
		b.Run(fmt.Sprintf("rules=%d", count), func(b *testing.B) {
			r, err := repo.Open(filepath.Join(b.TempDir(), "overview-perf.db"))
			if err != nil {
				b.Fatalf("open repo: %v", err)
			}
			b.Cleanup(func() { _ = r.Close() })

			now := time.Now().UnixMilli()
			if err := r.DB().Exec(`
				INSERT INTO tunnel(name, traffic_ratio, type, protocol, flow, created_time, updated_time, status, in_ip, inx)
				VALUES('perf-tunnel', 1.0, 1, 'tls', 99999, ?, ?, 1, NULL, 0)
			`, now, now).Error; err != nil {
				b.Fatalf("insert tunnel: %v", err)
			}
			var tunnelID int64
			if err := r.DB().Raw(`SELECT last_insert_rowid()`).Scan(&tunnelID).Error; err != nil {
				b.Fatalf("tunnel id: %v", err)
			}

			rows := make([]model.Forward, 0, count)
			for i := 0; i < count; i++ {
				rows = append(rows, model.Forward{
					UserID:      1,
					UserName:    "admin_user",
					Name:        fmt.Sprintf("perf-forward-%d", i),
					TunnelID:    tunnelID,
					RemoteAddr:  fmt.Sprintf("10.0.0.%d:443", i%250+1),
					Strategy:    "fifo",
					InFlow:      int64((i%100 + 1) * 100),
					OutFlow:     int64((i%100 + 1) * 50),
					CreatedTime: now,
					UpdatedTime: now,
					Status:      1,
					Inx:         i,
				})
			}
			if err := r.DB().CreateInBatches(&rows, 500).Error; err != nil {
				b.Fatalf("seed forwards: %v", err)
			}

			h := handler.New(r, secret)
			router := httpserver.NewRouter(h, secret)
			token, err := auth.GenerateToken(1, "admin_user", 0, secret)
			if err != nil {
				b.Fatalf("generate token: %v", err)
			}
			body, _ := json.Marshal(map[string]interface{}{})
			request := func(path string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
				req.Header.Set("Authorization", token)
				req.Header.Set("Content-Type", "application/json")
				res := httptest.NewRecorder()
				router.ServeHTTP(res, req)
				return res
			}

			// Warm up SQLite/HTTP paths before measuring.
			_ = request("/api/v1/forward/list")
			_ = request("/api/v1/forward/overview")

			var legacyBytes, overviewBytes int
			var legacyMicros, overviewMicros int64
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				start := time.Now()
				legacy := request("/api/v1/forward/list")
				legacyMicros += time.Since(start).Microseconds()
				legacyBytes += legacy.Body.Len()

				start = time.Now()
				overview := request("/api/v1/forward/overview")
				overviewMicros += time.Since(start).Microseconds()
				overviewBytes += overview.Body.Len()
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

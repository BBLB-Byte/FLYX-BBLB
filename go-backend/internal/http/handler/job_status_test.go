package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/repo"
)

func TestJobStatusRecordsSuccessAndConsecutiveFailures(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "job-status.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()

	if err := r.RecordJobRun("forward_cleanup", now, 120*time.Millisecond, nil); err != nil {
		t.Fatalf("record success: %v", err)
	}
	rows, err := r.ListJobStatuses()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(rows) != 1 || rows[0].Name != "forward_cleanup" {
		t.Fatalf("job rows = %+v, want forward_cleanup", rows)
	}
	if rows[0].ConsecutiveFailures != 0 || rows[0].LastError != "" {
		t.Fatalf("success must clear failures: %+v", rows[0])
	}
	if rows[0].LastSuccessTime != now || rows[0].LastRunTime != now || rows[0].LastDurationMs != 120 {
		t.Fatalf("success fields = %+v", rows[0])
	}

	firstFailure := now + 1000
	if err := r.RecordJobRun("forward_cleanup", firstFailure, 40*time.Millisecond, errors.New("boom")); err != nil {
		t.Fatalf("record failure: %v", err)
	}
	rows, _ = r.ListJobStatuses()
	row := rows[0]
	if row.ConsecutiveFailures != 1 || row.LastError != "boom" {
		t.Fatalf("first failure = %+v", row)
	}
	if row.LastSuccessTime != now {
		t.Fatalf("failure must keep last success time %d, got %d", now, row.LastSuccessTime)
	}
	if row.LastRunTime != firstFailure || row.LastDurationMs != 40 {
		t.Fatalf("failure run fields = %+v", row)
	}

	if err := r.RecordJobRun("forward_cleanup", firstFailure+500, 30*time.Millisecond, errors.New("boom again")); err != nil {
		t.Fatalf("record second failure: %v", err)
	}
	rows, _ = r.ListJobStatuses()
	if rows[0].ConsecutiveFailures != 2 || rows[0].LastError != "boom again" {
		t.Fatalf("second failure = %+v", rows[0])
	}

	recoverAt := firstFailure + 1500
	if err := r.RecordJobRun("forward_cleanup", recoverAt, 15*time.Millisecond, nil); err != nil {
		t.Fatalf("record recovery: %v", err)
	}
	rows, _ = r.ListJobStatuses()
	row = rows[0]
	if row.ConsecutiveFailures != 0 || row.LastError != "" {
		t.Fatalf("recovery must clear failures: %+v", row)
	}
	if row.LastSuccessTime != recoverAt || row.LastRunTime != recoverAt {
		t.Fatalf("recovery times = %+v", row)
	}
}

func TestRunRecordedJobRecordsDurationAndError(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "job-record.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	h := &Handler{repo: r}

	boom := errors.New("job exploded")
	if err := h.runRecordedJob("test_job", func() error {
		time.Sleep(5 * time.Millisecond)
		return boom
	}); !errors.Is(err, boom) {
		t.Fatalf("runRecordedJob error = %v, want boom", err)
	}

	rows, err := r.ListJobStatuses()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(rows) != 1 || rows[0].Name != "test_job" {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[0].ConsecutiveFailures != 1 || rows[0].LastError != "job exploded" {
		t.Fatalf("failure not recorded: %+v", rows[0])
	}
	if rows[0].LastDurationMs < 5 {
		t.Fatalf("duration = %dms, want >= 5ms", rows[0].LastDurationMs)
	}

	if err := h.runRecordedJob("test_job", func() error { return nil }); err != nil {
		t.Fatalf("successful run: %v", err)
	}
	rows, _ = r.ListJobStatuses()
	if rows[0].ConsecutiveFailures != 0 || rows[0].LastSuccessTime == 0 {
		t.Fatalf("success not recorded: %+v", rows[0])
	}
}

func TestJobStatusListAdminEndpoint(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "job-api.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	if err := r.RecordJobRun("forward_cleanup", time.Now().UnixMilli(), 10*time.Millisecond, errors.New("boom")); err != nil {
		t.Fatalf("seed job: %v", err)
	}

	h := &Handler{repo: r}
	adminCtx := context.WithValue(context.Background(), middleware.ClaimsContextKey, auth.Claims{Sub: "1", RoleID: 0})
	req := httptest.NewRequest(http.MethodPost, "/", nil).WithContext(adminCtx)
	res := httptest.NewRecorder()
	h.jobStatusList(res, req)

	var body struct {
		Code int `json:"code"`
		Data struct {
			Total int `json:"total"`
			Items []struct {
				Name                string `json:"name"`
				LastSuccessTime     int64  `json:"lastSuccessTime"`
				LastDurationMs      int64  `json:"lastDurationMs"`
				ConsecutiveFailures int    `json:"consecutiveFailures"`
				LastError           string `json:"lastError"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response %q: %v", res.Body.String(), err)
	}
	if body.Code != 0 || body.Data.Total != 1 || len(body.Data.Items) != 1 {
		t.Fatalf("unexpected response: %s", res.Body.String())
	}
	item := body.Data.Items[0]
	if item.Name != "forward_cleanup" || item.ConsecutiveFailures != 1 || item.LastError != "boom" || item.LastDurationMs != 10 {
		t.Fatalf("unexpected item: %+v", item)
	}

	userCtx := context.WithValue(context.Background(), middleware.ClaimsContextKey, auth.Claims{Sub: "2", RoleID: 1})
	deniedReq := httptest.NewRequest(http.MethodPost, "/", nil).WithContext(userCtx)
	deniedRes := httptest.NewRecorder()
	h.jobStatusList(deniedRes, deniedReq)

	if !strings.Contains(deniedRes.Body.String(), `"code":-1`) && !strings.Contains(deniedRes.Body.String(), `"code": -1`) {
		t.Fatalf("expected non-admin rejection, got %s", deniedRes.Body.String())
	}
}

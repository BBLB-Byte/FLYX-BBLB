package handler

import (
	"log"
	"net/http"
	"time"

	"go-backend/internal/http/response"
)

// Names of the periodic background jobs recorded in job_status.
const (
	jobForwardCleanup     = "forward_cleanup"
	jobTrafficGuard       = "traffic_guard"
	jobReachProbe         = "reach_probe"
	jobNodeReconnectProbe = "node_reconnect_probe"
	jobGistBackup         = "gist_backup"
	jobNftablesTraffic    = "nftables_traffic"
)

// runRecordedJob runs one iteration of a periodic background job and stores
// its duration and outcome. It returns the job error unchanged.
func (h *Handler) runRecordedJob(name string, fn func() error) error {
	if h == nil {
		return nil
	}
	started := time.Now()
	err := fn()
	h.recordJobRun(name, started, time.Since(started), err)
	return err
}

func (h *Handler) recordJobRun(name string, started time.Time, duration time.Duration, err error) {
	if h == nil || h.repo == nil {
		return
	}
	if saveErr := h.repo.RecordJobRun(name, started.UnixMilli(), duration, err); saveErr != nil {
		log.Printf("job status save failed job=%s: %v", name, saveErr)
	}
}

// jobStatusList returns the most recent outcome of every tracked background
// job. Admin-only diagnostics.
func (h *Handler) jobStatusList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	_, roleID, err := userRoleFromRequest(r)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}

	if roleID != 0 {
		response.WriteJSON(w, response.ErrDefault("无权限"))
		return
	}

	rows, err := h.repo.ListJobStatuses()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		items = append(items, map[string]interface{}{
			"name":                row.Name,
			"lastRunTime":         row.LastRunTime,
			"lastSuccessTime":     row.LastSuccessTime,
			"lastDurationMs":      row.LastDurationMs,
			"consecutiveFailures": row.ConsecutiveFailures,
			"lastError":           row.LastError,
			"updatedTime":         row.UpdatedTime,
		})
	}

	response.WriteJSON(w, response.OK(map[string]interface{}{
		"items": items,
		"total": len(items),
	}))
}

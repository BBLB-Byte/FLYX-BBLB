package handler

import (
	"net/http"

	"go-backend/internal/http/response"
)

// dashboardOverview returns the compact server and tunnel summary the admin
// dashboard renders, so the page no longer pulls the full node and tunnel
// lists every 15 seconds.
func (h *Handler) dashboardOverview(w http.ResponseWriter, r *http.Request) {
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

	overview, err := h.repo.GetDashboardOverview()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	if h.nodeLatency != nil {
		for i := range overview.Servers {
			if probe, ok := h.nodeLatency.get(overview.Servers[i].ID); ok {
				overview.Servers[i].LatencyMs = probeLatencyMs(probe)
			}
		}
	}

	response.WriteJSON(w, response.OK(overview))
}

// probeLatencyMs picks the latency the dashboard card shows for a server: the
// pinned reference point when there is one, otherwise the first reachable
// point. It mirrors the frontend's serverLatencyMs helper.
func probeLatencyMs(probe reachProbe) int64 {
	if probe.Skipped {
		return 0
	}
	if len(probe.Points) == 0 {
		if probe.OK {
			return probe.LatencyMs
		}
		return 0
	}
	var firstOK int64
	for _, point := range probe.Points {
		if !point.OK || point.LatencyMs <= 0 {
			continue
		}
		if point.Pinned {
			return point.LatencyMs
		}
		if firstOK == 0 {
			firstOK = point.LatencyMs
		}
	}
	return firstOK
}

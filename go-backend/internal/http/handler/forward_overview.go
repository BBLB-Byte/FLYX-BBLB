package handler

import (
	"net/http"
	"sort"

	"go-backend/internal/http/response"
	"go-backend/internal/store/repo"
)

// forwardOverview returns only the forwarding fields needed by the dashboard.
// The admin path uses SQL aggregates; the legacy non-admin path keeps the old
// user-scoped behaviour without loading per-rule ingress details.
func (h *Handler) forwardOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	userID, roleID, err := userRoleFromRequest(r)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}

	if roleID == 0 {
		overview, err := h.repo.GetForwardOverview()
		if err != nil {
			response.WriteJSON(w, response.Err(-2, err.Error()))
			return
		}
		response.WriteJSON(w, response.OK(overview))
		return
	}

	items, err := h.repo.ListForwards()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(buildForwardOverviewForUser(items, userID)))
}

func buildForwardOverviewForUser(items []map[string]interface{}, userID int64) *repo.ForwardOverview {
	overview := &repo.ForwardOverview{
		TopForwards:    make([]repo.ForwardOverviewRow, 0, 6),
		RecentForwards: make([]repo.ForwardOverviewRow, 0, 8),
		PausedForwards: make([]repo.ForwardOverviewRow, 0, 8),
	}
	rows := make([]repo.ForwardOverviewRow, 0, len(items))
	for _, item := range items {
		if userID > 0 && asInt64(item["userId"], 0) != userID {
			continue
		}
		row := repo.ForwardOverviewRow{
			ID:         asInt64(item["id"], 0),
			Name:       asString(item["name"]),
			TunnelID:   asInt64(item["tunnelId"], 0),
			TunnelName: asString(item["tunnelName"]),
			RemoteAddr: asString(item["remoteAddr"]),
			Status:     asInt(item["status"], 0),
			InFlow:     asInt64(item["inFlow"], 0),
			OutFlow:    asInt64(item["outFlow"], 0),
		}
		rows = append(rows, row)
		overview.TotalCount++
		overview.TotalInFlow += row.InFlow
		overview.TotalOutFlow += row.OutFlow
		if row.Status == 1 {
			overview.ActiveCount++
		}
		if len(overview.RecentForwards) < 8 {
			overview.RecentForwards = append(overview.RecentForwards, row)
		}
		if row.Status != 1 && len(overview.PausedForwards) < 8 {
			overview.PausedForwards = append(overview.PausedForwards, row)
		}
	}
	overview.PausedCount = overview.TotalCount - overview.ActiveCount

	top := make([]repo.ForwardOverviewRow, 0, len(rows))
	for _, row := range rows {
		if row.InFlow+row.OutFlow > 0 {
			top = append(top, row)
		}
	}
	sort.SliceStable(top, func(i, j int) bool {
		left := top[i].InFlow + top[i].OutFlow
		right := top[j].InFlow + top[j].OutFlow
		if left == right {
			return top[i].ID < top[j].ID
		}
		return left > right
	})
	if len(top) > 6 {
		top = top[:6]
	}
	overview.TopForwards = top
	return overview
}

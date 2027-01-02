package repo

import (
	"errors"

	"go-backend/internal/store/model"
)

// ForwardOverviewRow is the compact row shape used by the dashboard overview.
// It intentionally excludes per-rule runtime details that the dashboard does
// not render.
type ForwardOverviewRow struct {
	ID         int64  `gorm:"column:id" json:"id"`
	Name       string `gorm:"column:name" json:"name"`
	TunnelID   int64  `gorm:"column:tunnel_id" json:"tunnelId"`
	TunnelName string `gorm:"column:tunnel_name" json:"tunnelName"`
	RemoteAddr string `gorm:"column:remote_addr" json:"remoteAddr,omitempty"`
	Status     int    `gorm:"column:status" json:"status"`
	InFlow     int64  `gorm:"column:in_flow" json:"inFlow"`
	OutFlow    int64  `gorm:"column:out_flow" json:"outFlow"`
}

type ForwardOverview struct {
	TotalCount     int64                `json:"totalCount"`
	ActiveCount    int64                `json:"activeCount"`
	PausedCount    int64                `json:"pausedCount"`
	TotalInFlow    int64                `json:"totalInFlow"`
	TotalOutFlow   int64                `json:"totalOutFlow"`
	TopForwards    []ForwardOverviewRow `json:"topForwards"`
	RecentForwards []ForwardOverviewRow `json:"recentForwards"`
	PausedForwards []ForwardOverviewRow `json:"pausedForwards"`
}

// GetForwardOverview computes the dashboard's forwarding summary with a fixed
// number of aggregate queries instead of loading and resolving every rule.
func (r *Repository) GetForwardOverview() (*ForwardOverview, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}

	var summary struct {
		TotalCount   int64
		ActiveCount  int64
		TotalInFlow  int64
		TotalOutFlow int64
	}
	if err := r.db.Model(&model.Forward{}).
		Select("COUNT(*) AS total_count, COALESCE(SUM(CASE WHEN status = 1 THEN 1 ELSE 0 END), 0) AS active_count, COALESCE(SUM(in_flow), 0) AS total_in_flow, COALESCE(SUM(out_flow), 0) AS total_out_flow").
		Scan(&summary).Error; err != nil {
		return nil, err
	}

	top := make([]ForwardOverviewRow, 0, 6)
	if err := r.db.Table("forward").
		Select("forward.id, forward.name, forward.tunnel_id, COALESCE(tunnel.name, '') AS tunnel_name, COALESCE(forward.remote_addr, '') AS remote_addr, forward.status, forward.in_flow, forward.out_flow").
		Joins("LEFT JOIN tunnel ON tunnel.id = forward.tunnel_id").
		Where("(forward.in_flow + forward.out_flow) > 0").
		Order("(forward.in_flow + forward.out_flow) DESC, forward.id ASC").
		Limit(6).
		Scan(&top).Error; err != nil {
		return nil, err
	}

	// "Recent" means most recently created, independent of the manual list
	// order (inx) the user may have arranged on the forward page.
	recent := make([]ForwardOverviewRow, 0, 8)
	if err := r.db.Table("forward").
		Select("forward.id, forward.name, forward.tunnel_id, COALESCE(tunnel.name, '') AS tunnel_name, COALESCE(forward.remote_addr, '') AS remote_addr, forward.status, forward.in_flow, forward.out_flow").
		Joins("LEFT JOIN tunnel ON tunnel.id = forward.tunnel_id").
		Order("forward.created_time DESC, forward.id DESC").
		Limit(8).
		Scan(&recent).Error; err != nil {
		return nil, err
	}

	paused := make([]ForwardOverviewRow, 0, 8)
	if err := r.db.Table("forward").
		Select("forward.id, forward.name, forward.tunnel_id, COALESCE(tunnel.name, '') AS tunnel_name, COALESCE(forward.remote_addr, '') AS remote_addr, forward.status, forward.in_flow, forward.out_flow").
		Joins("LEFT JOIN tunnel ON tunnel.id = forward.tunnel_id").
		Where("forward.status <> 1").
		Order("forward.inx ASC, forward.id ASC").
		Limit(8).
		Scan(&paused).Error; err != nil {
		return nil, err
	}

	return &ForwardOverview{
		TotalCount:     summary.TotalCount,
		ActiveCount:    summary.ActiveCount,
		PausedCount:    summary.TotalCount - summary.ActiveCount,
		TotalInFlow:    summary.TotalInFlow,
		TotalOutFlow:   summary.TotalOutFlow,
		TopForwards:    top,
		RecentForwards: recent,
		PausedForwards: paused,
	}, nil
}

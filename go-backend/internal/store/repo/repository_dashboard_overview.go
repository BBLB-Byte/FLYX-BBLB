package repo

import (
	"errors"

	"go-backend/internal/store/model"
)

// DashboardNodeRow is the compact server row the dashboard renders. It
// intentionally excludes per-node runtime details (probe points, ssh config,
// latency targets, notify settings, …) the overview never shows.
type DashboardNodeRow struct {
	ID                      int64  `gorm:"column:id" json:"id"`
	Name                    string `gorm:"column:name" json:"name"`
	Status                  int    `gorm:"column:status" json:"status"`
	ServerIPv4              string `gorm:"column:server_ip_v4" json:"serverIpV4,omitempty"`
	ServerIPv6              string `gorm:"column:server_ip_v6" json:"serverIpV6,omitempty"`
	ServerHost              string `gorm:"column:server_host" json:"serverHost,omitempty"`
	ForwardMode             string `gorm:"column:forward_mode" json:"forwardMode,omitempty"`
	TrafficResetDay         int    `gorm:"column:traffic_reset_day" json:"trafficResetDay,omitempty"`
	ExpiryTime              int64  `gorm:"column:expiry_time" json:"expiryTime,omitempty"`
	ExpiryReminderDismissed int    `gorm:"column:expiry_reminder_dismissed" json:"expiryReminderDismissed,omitempty"`
	Region                  string `gorm:"column:region" json:"region,omitempty"`
	RegionDetected          string `gorm:"column:region_detected" json:"regionDetected,omitempty"`
	// LatencyMs is filled in by the handler from the in-memory probe store so
	// the dashboard does not need the full per-target latency points.
	LatencyMs int64 `gorm:"-" json:"latencyMs,omitempty"`
}

// DashboardOverview is the compact data the admin dashboard needs: server
// rows with only the displayed fields, plus server and tunnel counters.
type DashboardOverview struct {
	ServerTotal  int                `json:"serverTotal"`
	ServerOnline int                `json:"serverOnline"`
	TunnelTotal  int                `json:"tunnelTotal"`
	TunnelActive int                `json:"tunnelActive"`
	Servers      []DashboardNodeRow `json:"servers"`
}

// GetDashboardOverview loads the dashboard's server and tunnel summary with
// two simple queries instead of the full node / tunnel list endpoints.
func (r *Repository) GetDashboardOverview() (*DashboardOverview, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}

	overview := &DashboardOverview{Servers: make([]DashboardNodeRow, 0, 16)}
	if err := r.db.Table("node").
		Select(`id, name, status,
			COALESCE(server_ip_v4, '') AS server_ip_v4,
			COALESCE(server_ip_v6, '') AS server_ip_v6,
			COALESCE(server_host, '') AS server_host,
			COALESCE(forward_mode, 'agent') AS forward_mode,
			COALESCE(traffic_reset_day, 0) AS traffic_reset_day,
			COALESCE(expiry_time, 0) AS expiry_time,
			COALESCE(expiry_reminder_dismissed, 0) AS expiry_reminder_dismissed,
			COALESCE(region, '') AS region,
			COALESCE(region_detected, '') AS region_detected`).
		Order("inx ASC, id ASC").
		Scan(&overview.Servers).Error; err != nil {
		return nil, err
	}
	for _, server := range overview.Servers {
		if server.Status == 1 {
			overview.ServerOnline++
		}
	}
	overview.ServerTotal = len(overview.Servers)

	var tunnels struct {
		Total  int64
		Active int64
	}
	if err := r.db.Model(&model.Tunnel{}).
		Select("COUNT(*) AS total, COALESCE(SUM(CASE WHEN status <> 0 THEN 1 ELSE 0 END), 0) AS active").
		Scan(&tunnels).Error; err != nil {
		return nil, err
	}
	overview.TunnelTotal = int(tunnels.Total)
	overview.TunnelActive = int(tunnels.Active)

	return overview, nil
}

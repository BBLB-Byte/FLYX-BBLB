package repo

import (
	"database/sql"
	"errors"
	"net"
	"strings"

	"gorm.io/gorm"

	"go-backend/internal/store/model"
)

// ─── Node Queries ────────────────────────────────────────────────────

func (r *Repository) NodeExistsBySecret(secret string) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("repository not initialized")
	}
	if strings.TrimSpace(secret) == "" {
		return false, nil
	}
	var count int64
	err := r.db.Model(&model.Node{}).Where("secret = ?", secret).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *Repository) GetNodeBySecret(secret string) (*model.Node, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	if strings.TrimSpace(secret) == "" {
		return nil, nil
	}
	var n model.Node
	err := r.db.Where("secret = ?", secret).First(&n).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func (r *Repository) GetNodeByID(id int64) (*model.Node, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var n model.Node
	err := r.db.Where("id = ?", id).First(&n).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func (r *Repository) UpdateNodeOnline(nodeID int64, status int, version string, httpVal, tlsVal, socksVal int) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
		"status": status, "version": version, "http": httpVal, "tls": tlsVal,
		"socks": socksVal, "updated_time": unixMilliNow(),
	}).Error
}

func (r *Repository) UpdateNodeStatus(nodeID int64, status int) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
		"status": status, "updated_time": unixMilliNow(),
	}).Error
}

// ─── List Methods (return map[string]interface{}) ────────────────────

func (r *Repository) ListNodes() ([]map[string]interface{}, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var nodes []model.Node
	if err := r.db.Order("inx ASC, id ASC").Find(&nodes).Error; err != nil {
		return nil, err
	}
	nodeIDs := make([]int64, 0, len(nodes))
	for _, n := range nodes {
		if defaultNodeForwardMode(n.ForwardMode) == "nftables" {
			nodeIDs = append(nodeIDs, n.ID)
		}
	}
	sshConfigByNodeID := make(map[int64]map[string]interface{}, len(nodeIDs))
	if len(nodeIDs) > 0 {
		var configs []model.NodeSSHConfig
		if err := r.db.Where("node_id IN ?", nodeIDs).Find(&configs).Error; err != nil {
			return nil, err
		}
		for _, cfg := range configs {
			sshConfigByNodeID[cfg.NodeID] = map[string]interface{}{
				"host":     cfg.Host,
				"port":     cfg.Port,
				"username": cfg.Username,
				"authType": cfg.AuthType,
				"sudoMode": cfg.SudoMode,
			}
		}
	}
	items := make([]map[string]interface{}, 0, len(nodes))
	for _, n := range nodes {
		items = append(items, map[string]interface{}{
			"id": n.ID, "inx": n.Inx, "name": n.Name,
			"remark":       nullableString(n.Remark),
			"expiryTime":   nullableInt64(n.ExpiryTime),
			"renewalCycle": nullableString(n.RenewalCycle),
			"ip":           n.ServerIP, "serverIp": n.ServerIP,
			"serverIpV4":    nullableString(n.ServerIPV4),
			"serverIpV6":    nullableString(n.ServerIPV6),
			"serverHost":    nullableString(n.ServerHost),
			"extraIPs":      nullableString(n.ExtraIPs),
			"port":          n.Port,
			"tcpListenAddr": n.TCPListenAddr,
			"udpListenAddr": n.UDPListenAddr,
			"version":       nullableString(n.Version),
			"http":          n.HTTP, "tls": n.TLS, "socks": n.Socks,
			"status": n.Status, "isRemote": n.IsRemote,
			"forwardMode":             defaultNodeForwardMode(n.ForwardMode),
			"remoteUrl":               nullableString(n.RemoteURL),
			"remoteToken":             nullableString(n.RemoteToken),
			"remoteConfig":            nullableString(n.RemoteConfig),
			"expiryReminderDismissed": n.ExpiryReminderDismissed,
			"interfaceName":           nullableString(n.InterfaceName),
			"sshConfig":               sshConfigByNodeID[n.ID],
			"latencyTargets":          n.LatencyTargets,
			"notifyEvents":            n.NotifyEvents,
			"nftError":                n.NftError,
			"hostOs":                  n.HostOS,
			"hostKernel":              n.HostKernel,
			"hostArch":                n.HostArch,
			"hostCpuName":             n.HostCPUName,
			"hostVirtualization":      n.HostVirtualization,
			"region":                  n.Region,
			"regionDetected":          n.RegionDetected,
			"group":                   n.GroupName,
			"publicNote":              n.PublicNote,
			"price":                   n.Price,
			"currency":                n.Currency,
			"trafficQuotaGb":          n.TrafficQuotaGB,
			"trafficGuard":            n.TrafficGuard,
			"trafficPaused":           n.TrafficPaused,
			"trafficGuardError":       n.TrafficGuardError,
			"trafficCalc":             n.TrafficCalc,
			"trafficResetDay":         n.TrafficResetDay,
		})
	}
	return items, nil
}

// SetNodeServerHost stores the server's own domain name. An empty string clears it.
func (r *Repository) SetNodeServerHost(nodeID int64, host string) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	host = normalizeDetectedHost(host)
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
		"server_host":  sql.NullString{String: host, Valid: host != ""},
		"updated_time": unixMilliNow(),
	}).Error
}

// FillNodeDetectedAddresses fills address fields that are still empty. Values
// entered by the admin are never overwritten; this is how an Agent can report
// its own IPv4/IPv6/hostname after installation.
func (r *Repository) FillNodeDetectedAddresses(nodeID int64, ipv4, ipv6, host string) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	node, err := r.GetNodeByID(nodeID)
	if err != nil || node == nil {
		return err
	}
	v4 := normalizeDetectedIP(ipv4, false)
	v6 := normalizeDetectedIP(ipv6, true)
	h := normalizeDetectedHost(host)
	updates := map[string]interface{}{}
	if v4 != "" && strings.TrimSpace(node.ServerIPV4.String) == "" {
		updates["server_ip_v4"] = sql.NullString{String: v4, Valid: true}
	}
	if v6 != "" && strings.TrimSpace(node.ServerIPV6.String) == "" {
		updates["server_ip_v6"] = sql.NullString{String: v6, Valid: true}
	}
	if h != "" && strings.TrimSpace(node.ServerHost.String) == "" {
		updates["server_host"] = sql.NullString{String: h, Valid: true}
	}
	if strings.TrimSpace(node.ServerIP) == "" {
		switch {
		case v4 != "":
			updates["server_ip"] = v4
		case v6 != "":
			updates["server_ip"] = v6
		case h != "":
			updates["server_ip"] = h
		}
	}
	if len(updates) == 0 {
		return nil
	}
	updates["updated_time"] = unixMilliNow()
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(updates).Error
}

func normalizeDetectedIP(raw string, wantV6 bool) string {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return ""
	}
	if wantV6 {
		if ip.To4() != nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
			return ""
		}
		return ip.String()
	}
	v4 := ip.To4()
	if v4 == nil || v4.IsLoopback() || v4.IsUnspecified() || v4.IsLinkLocalUnicast() || v4.IsMulticast() {
		return ""
	}
	return v4.String()
}

func normalizeDetectedHost(raw string) string {
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
	if host == "" || len(host) > 253 || !strings.Contains(host, ".") {
		return ""
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return ""
		}
		for _, ch := range label {
			if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '-' {
				return ""
			}
		}
	}
	return host
}

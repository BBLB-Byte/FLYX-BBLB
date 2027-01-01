package handler

import (
	"strings"
	"testing"
	"time"

	"go-backend/internal/ws"
)

func TestNodeCreateAllowsEmptyAddressAndStoresManualHost(t *testing.T) {
	h, r := newNodeChangeHandler(t)

	if res := postNodeChange(t, h.nodeCreate, map[string]any{"name": "auto-server"}); res.Code != 0 {
		t.Fatalf("create without address: %+v", res)
	}
	nodes, err := r.ListNodes()
	if err != nil || len(nodes) != 1 {
		t.Fatalf("list nodes: %v len=%d", err, len(nodes))
	}
	id := int64(nodes[0]["id"].(int64))
	node, err := r.GetNodeByID(id)
	if err != nil || node == nil {
		t.Fatalf("get node: %v", err)
	}
	if node.ServerIP != "" || node.ServerIPV4.String != "" || node.ServerIPV6.String != "" || node.ServerHost.String != "" {
		t.Fatalf("new server should have no address yet: %+v", node)
	}

	if res := postNodeChange(t, h.nodeUpdate, map[string]any{
		"id":          id,
		"name":        "auto-server",
		"serverHost":  "Node.Example.com",
		"serverIp":    "",
		"forwardMode": "agent",
	}); res.Code != 0 {
		t.Fatalf("update host: %+v", res)
	}
	node, _ = r.GetNodeByID(id)
	if node.ServerHost.String != "node.example.com" || !strings.EqualFold(node.ServerIP, "node.example.com") {
		t.Fatalf("manual host not saved: %+v", node)
	}
}

func TestStoreNodeHostFactsFillsEmptyDetectedAddresses(t *testing.T) {
	h, r := newNodeChangeHandler(t)
	now := time.Now().UnixMilli()
	if err := r.DB().Exec(`INSERT INTO node(name, secret, server_ip, port, created_time, updated_time, status, tcp_listen_addr, udp_listen_addr, inx)
		VALUES('detect-host', 'detect-host-secret', '', '1000-65535', ?, ?, 0, '[::]', '[::]', 0)`, now, now).Error; err != nil {
		t.Fatal(err)
	}
	id := mustLastInsertID(t, r, "node")
	h.storeNodeHostFacts(id, &ws.HostFacts{
		OS:     "Linux",
		IPv4:   "203.0.113.20",
		IPv6:   "2001:db8::20",
		Domain: "Detect.Example.com",
	})
	node, err := r.GetNodeByID(id)
	if err != nil || node == nil {
		t.Fatalf("get node: %v", err)
	}
	if node.ServerIP != "203.0.113.20" || node.ServerIPV4.String != "203.0.113.20" || node.ServerIPV6.String != "2001:db8::20" || node.ServerHost.String != "detect.example.com" {
		t.Fatalf("detected host facts not stored: %+v", node)
	}
}

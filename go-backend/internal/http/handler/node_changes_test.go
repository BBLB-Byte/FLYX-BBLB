package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/kernel"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func newNodeChangeHandler(t *testing.T) (*Handler, *repo.Repository) {
	t.Helper()
	r, err := repo.Open(t.TempDir() + "/audit.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return New(r, "unit-test-secret"), r
}

func postNodeChange(t *testing.T, f http.HandlerFunc, v map[string]any) response.R {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	f(w, httptest.NewRequest(http.MethodPost, "/api/v1/node/update", strings.NewReader(string(b))))
	var res response.R
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func TestManagedRelayTracksInboundAndNodeChanges(t *testing.T) {
	for _, test := range []string{"landing_ip", "listen_port", "fixed_listen", "invalid_loopback", "local_exit_control", "fixed_ip_control", "port_forward", "manual"} {
		t.Run(test, func(t *testing.T) {
			h, r := newNodeChangeHandler(t)
			front := seedRelayTargetNode(t, r, "front", "198.51.100.1")
			ix := seedRelayTargetNode(t, r, "ix", "198.51.100.2")
			landing := seedRelayTargetNode(t, r, "landing", "203.0.113.10")
			if test == "local_exit_control" {
				ix = landing
			}
			tun := &tunnelRecord{ID: seedRelayTargetTunnel(t, r, "via", front, ix), Type: 2}
			if test == "port_forward" {
				tun = &tunnelRecord{ID: seedTunnelForNftables(t, h, "port", front), Type: 1}
			}
			managed := 1
			if test == "manual" {
				managed = 0
			}
			k := seedChainKernel(t, r, landing, kernel.TypeXray)
			host := "::"
			if test == "fixed_ip_control" {
				host = "203.0.113.20"
			}
			row := seedChainInbound(t, r, k, "in", kernel.Inbound{Protocol: kernel.ProtocolVLESS, Listen: host, Port: 443, Security: kernel.Security{Type: kernel.SecurityNone}}, 0)
			before, err := h.relayTarget(row, tun)
			if err != nil {
				t.Fatal(err)
			}
			fwd, err := r.CreateForwardTx(1, "admin", "relay", tun.ID, before, "fifo", time.Now().UnixMilli(), 1, []int64{front}, 31001, "", 0, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err := r.CreateInboundRelay(&model.NodeInboundRelay{InboundID: row.ID, ForwardID: fwd, Managed: managed, Name: "relay"}); err != nil {
				t.Fatal(err)
			}
			if managed == 0 {
				// GORM applies the managed default for zero-valued numeric fields.
				if err := r.DB().Model(&model.NodeInboundRelay{}).Where("forward_id = ?", fwd).Update("managed", 0).Error; err != nil {
					t.Fatal(err)
				}
			}
			if test == "invalid_loopback" {
				res := postNodeChange(t, h.inboundUpdate, map[string]any{"id": row.ID, "nodeId": landing, "name": "in", "protocol": "vless", "listen": "127.0.0.1", "port": 443, "security": map[string]any{"type": "none"}})
				if res.Code == 0 || !strings.Contains(res.Msg, "只监听本机") {
					t.Fatalf("unexpected loopback response: %v", res)
				}
			} else if test == "listen_port" || test == "fixed_listen" {
				port := 443
				if test == "listen_port" {
					port = 8443
				} else {
					host = "203.0.113.20"
				}
				res := postNodeChange(t, h.inboundUpdate, map[string]any{"id": row.ID, "nodeId": landing, "name": "in", "protocol": "vless", "listen": host, "port": port, "security": map[string]any{"type": "none"}})
				if res.Code != 0 {
					t.Fatal("rejected")
				}
			} else {
				res := postNodeChange(t, h.nodeUpdate, map[string]any{"id": landing, "name": "landing", "serverIp": "203.0.113.99", "serverIpV4": "203.0.113.99", "forwardMode": "agent"})
				if res.Code != 0 {
					t.Fatal("rejected")
				}
			}
			updated, err := r.GetNodeInbound(row.ID)
			if err != nil {
				t.Fatal(err)
			}
			want, err := h.relayTarget(updated, tun)
			if err != nil {
				t.Fatal(err)
			}
			rows, err := r.ListInboundRelays(row.ID)
			if err != nil || len(rows) != 1 || !rows[0].ForwardExists || rows[0].Managed != managed {
				t.Fatalf("bad fixture: %+v %v", rows, err)
			}
			got := rows[0].RemoteAddr
			if managed == 0 {
				want = before
			}
			if want != got {
				t.Error("stale managed relay")
			}
		})
	}
}

func TestNodeSaveRejectionIsAtomic(t *testing.T) {
	for _, test := range []string{"update_bad_traffic", "update_bad_ssh", "create_bad_ssh", "create_bad_traffic", "bad_quota_control"} {
		t.Run(test, func(t *testing.T) {
			h, r := newNodeChangeHandler(t)
			req := map[string]any{"name": "new-name", "serverIp": "203.0.113.99", "serverIpV4": "203.0.113.99", "forwardMode": "agent"}
			switch {
			case strings.HasSuffix(test, "bad_traffic"):
				req["trafficCorrection"] = map[string]any{"upGb": 10000001}
			case strings.HasSuffix(test, "bad_ssh"):
				req["forwardMode"] = "nftables"
				req["sshConfig"] = map[string]any{"username": "test", "port": 65536}
			default:
				req["trafficQuotaGb"] = -20
			}
			method := h.nodeUpdate
			if strings.HasPrefix(test, "create") {
				method = h.nodeCreate
			} else {
				req["id"] = seedRelayTargetNode(t, r, "old-name", "203.0.113.10")
			}
			res := postNodeChange(t, method, req)
			if res.Code == 0 {
				t.Fatal("unexpectedly accepted")
			}
			nodes, err := r.ListNodes()
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(test, "create") {
				if len(nodes) != 0 {
					t.Fatalf("rejected create persisted %d rows", len(nodes))
				}
			} else if len(nodes) != 1 || nodes[0]["serverIp"] != "203.0.113.10" || nodes[0]["name"] != "old-name" {
				t.Fatal("rejected update changed original row")
			}
		})
	}
}

func TestAddressChangeUpdatesChainAndWhitelist(t *testing.T) {
	h, r := newNodeChangeHandler(t)
	front := seedRelayTargetNode(t, r, "entry", "192.0.2.1")
	landing := seedRelayTargetNode(t, r, "landing", "192.0.2.2")
	k := seedChainKernel(t, r, landing, kernel.TypeSingbox)
	target := seedChainInbound(t, r, k, "target", kernel.Inbound{Protocol: kernel.ProtocolVLESS, Port: 443, Security: kernel.Security{Type: kernel.SecurityReality}}, 0)
	target.RelayWhitelist = 1
	if err := r.SaveNodeInbound(target); err != nil {
		t.Fatal(err)
	}
	tid := seedTunnelForNftables(t, h, "port", front)
	fwd, err := r.CreateForwardTx(1, "admin", "relay", tid, "192.0.2.2:443", "fifo", time.Now().UnixMilli(), 1, []int64{front}, 31001, "", 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.CreateInboundRelay(&model.NodeInboundRelay{InboundID: target.ID, ForwardID: fwd, Managed: 1}); err != nil {
		t.Fatal(err)
	}
	update := func(id int64, ip string) {
		t.Helper()
		res := postNodeChange(t, h.nodeUpdate, map[string]any{"id": id, "name": "changed", "serverIp": ip, "serverIpV4": ip})
		if res.Code != 0 || !strings.Contains(res.Msg, "不在线") {
			t.Fatalf("missing sync warning: %v", res)
		}
	}
	update(front, "192.0.2.3")
	stored, err := r.GetNodeKernel(k.ID)
	if err != nil || stored.ConfigHash == "" {
		t.Fatal("missing whitelist refresh")
	}
	sources := strings.Join(h.inboundAllowList(*target), ",")
	if strings.Contains(sources, "192.0.2.1/32") || !strings.Contains(sources, "192.0.2.3/32") {
		t.Fatal(sources)
	}
	entry := seedChainKernel(t, r, front, kernel.TypeXray)
	seedChainInbound(t, r, entry, "entry", kernel.Inbound{Protocol: kernel.ProtocolVLESS, Port: 8443, Security: kernel.Security{Type: kernel.SecurityNone}}, target.ID)
	update(landing, "192.0.2.4")
	_, hash, err := h.buildKernelApplyPayload(entry)
	if err != nil {
		t.Fatal(err)
	}
	stored, err = r.GetNodeKernel(entry.ID)
	if err != nil || stored.ConfigHash != hash {
		t.Fatal("stale chain target")
	}
}

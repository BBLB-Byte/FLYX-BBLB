package handler

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go-backend/internal/kernel"
)

func TestTrafficGuardPeriodAndAcknowledgment(t *testing.T) {
	h, r := newNodeChangeHandler(t)
	id := seedRelayTargetNode(t, r, "hk", "192.0.2.2")
	if nodes, err := r.ListTrafficGuardNodes(); err != nil || len(nodes) != 0 {
		t.Fatalf("unexpected default: %v %v", nodes, err)
	}
	update := map[string]any{"id": id, "name": "hk", "serverIp": "192.0.2.2", "trafficGuard": true, "trafficResetDay": 31, "trafficCalc": "max"}
	if res := postNodeChange(t, h.nodeUpdate, update); res.Code == 0 {
		t.Fatal("unlimited guard must be rejected")
	}
	update["trafficQuotaGb"] = 5
	if err := r.UpdateNodeOnline(id, 1, "v3.12.2 (linux/amd64)", 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if res := postNodeChange(t, h.nodeUpdate, update); res.Code == 0 || !strings.Contains(res.Msg, "3.12.3") {
		t.Fatal("old agent accepted")
	}
	if err := r.UpdateNodeOnline(id, 1, "3.12.3 (linux/amd64)", 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if res := postNodeChange(t, h.nodeUpdate, update); res.Code != 0 {
		t.Fatal(res.Msg)
	}
	now := time.Date(2027, 2, 27, 12, 0, 0, 0, time.Local)
	if err := h.correctNodeTraffic(id, map[string]any{"upGb": 3, "downGb": 5}, now); err != nil {
		t.Fatal(err)
	}
	nodes, err := r.ListTrafficGuardNodes()
	if err != nil || len(nodes) != 1 {
		t.Fatalf("plans: %v %v", nodes, err)
	}
	n := nodes[0]
	current, err := h.periodTraffic(nodes, now)
	if err != nil {
		t.Fatal(err)
	}
	if !shouldPauseTraffic(n, current[id]) {
		t.Fatal("limit reached")
	}
	for calc, want := range map[string]bool{"up": false, "down": true, "max": true, "": true} {
		n.TrafficCalc = calc
		if shouldPauseTraffic(n, current[id]) != want {
			t.Errorf("wrong policy for %q", calc)
		}
	}
	reset, err := h.periodTraffic(nodes, now.AddDate(0, 0, 1))
	if err != nil || shouldPauseTraffic(n, reset[id]) {
		t.Fatalf("short month reset: %v", err)
	}
	failed := func() error { return errors.New("offline") }
	ok := func() error { return nil }
	if err := h.applyTrafficGuard(n, true, failed); err == nil {
		t.Fatal("lost send failure")
	}
	stored, _ := r.GetNodeByID(id)
	if stored.TrafficPaused || stored.TrafficGuardError != "offline" {
		t.Fatal("unconfirmed pause")
	}
	if err := h.applyTrafficGuard(*stored, true, ok); err != nil {
		t.Fatal(err)
	}
	stored, _ = r.GetNodeByID(id)
	if !stored.TrafficPaused || stored.TrafficGuardError != "" {
		t.Fatal("expected acknowledged pause")
	}
	if err := h.applyTrafficGuard(*stored, false, failed); err == nil {
		t.Fatal("lost release failure")
	}
	stored, _ = r.GetNodeByID(id)
	if !stored.TrafficPaused {
		t.Fatal("released without acknowledgment")
	}
	if err := h.applyTrafficGuard(*stored, false, ok); err != nil {
		t.Fatal(err)
	}
	stored, _ = r.GetNodeByID(id)
	if stored.TrafficPaused || stored.TrafficGuardError != "" {
		t.Fatal("expected acknowledged release")
	}
}

func TestTrafficGuardAndOutboundBindingBackup(t *testing.T) {
	h, r := newNodeChangeHandler(t)
	id := seedRelayTargetNode(t, r, "edge", "192.0.2.1")
	if err := r.UpdateNodeColumns(id, map[string]any{"traffic_guard": true, "traffic_quota_gb": 20, "traffic_paused": true}); err != nil {
		t.Fatal(err)
	}
	k := seedChainKernel(t, r, id, kernel.TypeXray)
	row := seedChainInbound(t, r, k, "vless", kernel.Inbound{Protocol: kernel.ProtocolVLESS, Port: 443, Security: kernel.Security{Type: kernel.SecurityNone}}, 0)
	req := map[string]any{"id": row.ID, "outboundBindIp": "192.0.2.3"}
	if res := postNodeChange(t, h.inboundSplitSave, req); res.Code != 0 {
		t.Fatal(res.Msg)
	}
	delete(req, "outboundBindIp")
	if res := postNodeChange(t, h.inboundSplitSave, req); res.Code != 0 {
		t.Fatal(res.Msg)
	}
	types := []string{"nodes", "inbounds"}
	backup, err := r.ExportPartial(types)
	if err != nil {
		t.Fatal(err)
	}
	_, restored := newNodeChangeHandler(t)
	if _, err := restored.Import(backup, types); err != nil {
		t.Fatal(err)
	}
	n, err := restored.GetNodeByID(id)
	if err != nil || n == nil || !n.TrafficGuard || n.TrafficPaused {
		t.Fatalf("expected policy without old runtime state: %v", err)
	}
	in, err := restored.GetNodeInbound(row.ID)
	if err != nil || in == nil || in.OutboundBindIP != "192.0.2.3" {
		t.Fatalf("missing binding: %+v %v", in, err)
	}
	req["outboundBindIp"] = "::"
	if res := postNodeChange(t, h.inboundSplitSave, req); res.Code == 0 || !strings.Contains(res.Msg, "IP") {
		t.Fatal("invalid address accepted")
	}
	req["outboundBindIp"] = ""
	if res := postNodeChange(t, h.inboundSplitSave, req); res.Code != 0 {
		t.Fatal(res.Msg)
	}
	in, err = r.GetNodeInbound(row.ID)
	if err != nil || in == nil || in.OutboundBindIP != "" {
		t.Fatal("binding not cleared")
	}
}

func TestTrafficGuardReplaysAcrossReconnect(t *testing.T) {
	agent := newCleanupAgent(t)
	h := agent.h
	set := func(up int64) {
		t.Helper()
		if err := h.repo.UpdateNodeColumns(1, map[string]any{"traffic_guard": true, "traffic_quota_gb": 2}); err != nil {
			t.Fatal(err)
		}
		if err := h.correctNodeTraffic(1, map[string]any{"upGb": float64(up)}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	set(2)
	for i := 0; i < 2; i++ {
		if err := h.checkTrafficGuards(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.syncTrafficGuard(1, true); err != nil {
		t.Fatal(err)
	}
	set(0)
	if err := h.syncTrafficGuard(1, true); err != nil {
		t.Fatal(err)
	}
	cmds := agent.commandsOfType("SetTrafficPause")
	if len(cmds) != 3 {
		t.Fatalf("expected pause, replay and release, got %v", cmds)
	}
	for i, want := range []string{`{"paused":true}`, `{"paused":true}`, `{"paused":false}`} {
		if string(cmds[i].Data) != want {
			t.Errorf("command %d: %s", i, cmds[i].Data)
		}
	}
}

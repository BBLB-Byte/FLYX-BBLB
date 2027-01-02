package handler

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

// commandSnapshot returns every command the mock agent received, in order.
func (a *cleanupAgent) commandSnapshot() []cleanupAgentCommand {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]cleanupAgentCommand, len(a.commands))
	copy(out, a.commands)
	return out
}

func forwardCommandServiceNames(t *testing.T, command cleanupAgentCommand) []string {
	t.Helper()
	var services []map[string]interface{}
	if err := json.Unmarshal(command.Data, &services); err == nil {
		names := make([]string, 0, len(services))
		for _, service := range services {
			if name, _ := service["name"].(string); strings.TrimSpace(name) != "" {
				names = append(names, strings.TrimSpace(name))
			}
		}
		return names
	}
	var payload struct {
		Services []string `json:"services"`
	}
	if err := json.Unmarshal(command.Data, &payload); err != nil {
		t.Fatalf("decode %s payload %s: %v", command.Type, string(command.Data), err)
	}
	return payload.Services
}

// seedForwardConsistencyForward creates a single-entry forward on node 1 (the
// node newCleanupAgent connects) with the requested status.
func seedForwardConsistencyForward(t *testing.T, a *cleanupAgent, status int) int64 {
	t.Helper()
	now := time.Now().UnixMilli()
	tunnel := model.Tunnel{
		Name:         "consistency-tunnel",
		TrafficRatio: 1,
		Type:         1,
		Protocol:     "tls",
		Flow:         99999,
		CreatedTime:  now,
		UpdatedTime:  now,
		Status:       1,
	}
	if err := a.h.repo.DB().Create(&tunnel).Error; err != nil {
		t.Fatalf("create tunnel: %v", err)
	}
	if err := a.h.repo.DB().Create(&model.ChainTunnel{TunnelID: tunnel.ID, ChainType: "1", NodeID: 1}).Error; err != nil {
		t.Fatalf("create chain_tunnel: %v", err)
	}
	forward := model.Forward{
		Name:        "consistency-forward",
		TunnelID:    tunnel.ID,
		RemoteAddr:  "1.1.1.1:443",
		Strategy:    "fifo",
		CreatedTime: now,
		UpdatedTime: now,
		Status:      status,
	}
	if err := a.h.repo.DB().Create(&forward).Error; err != nil {
		t.Fatalf("create forward: %v", err)
	}
	if err := a.h.repo.DB().Create(&model.ForwardPort{ForwardID: forward.ID, NodeID: 1, Port: 24501}).Error; err != nil {
		t.Fatalf("create forward_port: %v", err)
	}
	return forward.ID
}

// TestForwardPausedReplayEndsPaused guards the reconnect/update path for a
// paused rule. Agent-side UpdateService restarts the service, so the control
// plane must re-apply PauseService; otherwise a paused rule silently starts
// listening again after a reconnect or an update.
func TestForwardPausedReplayEndsPaused(t *testing.T) {
	agent := newCleanupAgent(t)
	forwardID := seedForwardConsistencyForward(t, agent, 0)

	forward, err := agent.h.getForwardRecord(forwardID)
	if err != nil {
		t.Fatalf("load forward: %v", err)
	}
	if _, _, err := agent.h.syncForwardServicesDetailed(forward, "UpdateService", true); err != nil {
		t.Fatalf("sync paused forward: %v", err)
	}

	commands := agent.commandSnapshot()
	sawUpdate := false
	sawPause := false
	pausedNames := map[string]struct{}{}
	for _, command := range commands {
		switch command.Type {
		case "UpdateService":
			sawUpdate = true
		case "ResumeService":
			t.Fatalf("paused forward replay must not resume the service, got %+v", command)
		case "PauseService":
			sawPause = true
			for _, name := range forwardCommandServiceNames(t, command) {
				pausedNames[name] = struct{}{}
			}
		}
	}
	if !sawUpdate {
		t.Fatalf("expected reconnect replay to push the forward config, got %v", commandTypes(commands))
	}
	if !sawPause {
		t.Fatalf("expected paused forward replay to re-apply PauseService, got %v", commandTypes(commands))
	}
	for _, want := range []string{"1_0_0_tcp", "1_0_0_udp"} {
		if _, ok := pausedNames[want]; !ok {
			t.Fatalf("expected %s to be paused after replay, paused=%v", want, pausedNames)
		}
	}

	// The last service-affecting command must be PauseService, not UpdateService.
	lastService := ""
	for i := len(commands) - 1; i >= 0 && lastService == ""; i-- {
		switch commands[i].Type {
		case "UpdateService", "AddService", "PauseService", "ResumeService":
			lastService = commands[i].Type
		}
	}
	if lastService != "PauseService" {
		t.Fatalf("last service command = %s, want PauseService (%v)", lastService, commandTypes(commands))
	}

	if got := forwardStatusOf(t, agent, forwardID); got != 0 {
		t.Fatalf("forward status changed during replay: got %d, want 0", got)
	}
}

// TestForwardRepeatedReplayUsesUpdateNotAdd ensures repeated reconnects replay
// the same service definitions with UpdateService, so the agent replaces the
// existing listener instead of adding a second one with the same name.
func TestForwardRepeatedReplayUsesUpdateNotAdd(t *testing.T) {
	agent := newCleanupAgent(t)
	forwardID := seedForwardConsistencyForward(t, agent, 1)

	forward, err := agent.h.getForwardRecord(forwardID)
	if err != nil {
		t.Fatalf("load forward: %v", err)
	}
	for round := 0; round < 3; round++ {
		if _, _, err := agent.h.syncForwardServicesDetailed(forward, "UpdateService", true); err != nil {
			t.Fatalf("replay round %d: %v", round, err)
		}
	}

	commands := agent.commandSnapshot()
	updates := 0
	for _, command := range commands {
		switch command.Type {
		case "AddService":
			t.Fatalf("repeat replay must not AddService a duplicate: %s", string(command.Data))
		case "UpdateService":
			updates++
			names := forwardCommandServiceNames(t, command)
			seen := map[string]struct{}{}
			for _, name := range names {
				if _, dup := seen[name]; dup {
					t.Fatalf("UpdateService payload repeats service %q: %v", name, names)
				}
				seen[name] = struct{}{}
			}
			if len(names) != 2 {
				t.Fatalf("UpdateService payload = %v, want tcp+udp services", names)
			}
		}
	}
	if updates != 3 {
		t.Fatalf("expected 3 UpdateService replays, got %d (%v)", updates, commandTypes(commands))
	}
	if got := forwardStatusOf(t, agent, forwardID); got != 1 {
		t.Fatalf("forward status changed during replay: got %d, want 1", got)
	}
}

func commandTypes(commands []cleanupAgentCommand) []string {
	types := make([]string, 0, len(commands))
	for _, command := range commands {
		types = append(types, command.Type)
	}
	return types
}

func forwardStatusOf(t *testing.T, agent *cleanupAgent, forwardID int64) int {
	t.Helper()
	var status int
	if err := agent.h.repo.DB().Model(&model.Forward{}).Select("status").Where("id = ?", forwardID).Scan(&status).Error; err != nil {
		t.Fatalf("read forward status: %v", err)
	}
	return status
}

// TestForwardRedeployAfterAgentUpgradeUsesUpdateService covers the upgrade
// path: after an Agent upgrade the panel replays every forward on that node
// with UpdateService (never AddService, which would duplicate listeners) and
// refreshes the per-entry deploy status.
func TestForwardRedeployAfterAgentUpgradeUsesUpdateService(t *testing.T) {
	agent := newCleanupAgent(t)
	forwardID := seedForwardConsistencyForward(t, agent, 1)

	if ok := agent.h.redeployNodeRuntimeAfterUpgrade(1); !ok {
		t.Fatal("redeploy after agent upgrade failed")
	}

	commands := agent.commandSnapshot()
	types := commandTypes(commands)
	sawUpdate := false
	for _, command := range commands {
		switch command.Type {
		case "AddService":
			t.Fatalf("upgrade redeploy must not AddService a duplicate: %s", string(command.Data))
		case "UpdateService":
			sawUpdate = true
			if names := forwardCommandServiceNames(t, command); len(names) != 2 {
				t.Fatalf("UpdateService payload = %v, want tcp+udp services", names)
			}
		}
	}
	if !sawUpdate {
		t.Fatalf("expected UpdateService after agent upgrade, got %v", types)
	}

	rows, err := agent.h.repo.ListForwardDeployStatusViews([]int64{forwardID})
	if err != nil {
		t.Fatalf("list deploy status: %v", err)
	}
	if len(rows) != 1 || rows[0].State != "ok" || rows[0].LastSuccessTime == 0 {
		t.Fatalf("deploy status after upgrade redeploy = %+v, want ok", rows)
	}
}

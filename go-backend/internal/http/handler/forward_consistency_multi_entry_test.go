package handler

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"go-backend/internal/security"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/ws"
)

type recordedTestAgent struct {
	mu       sync.Mutex
	commands []cleanupAgentCommand
}

func (a *recordedTestAgent) types() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]string, 0, len(a.commands))
	for _, command := range a.commands {
		out = append(out, command.Type)
	}
	return out
}

func (a *recordedTestAgent) countOf(commandType string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	count := 0
	for _, command := range a.commands {
		if command.Type == commandType {
			count++
		}
	}
	return count
}

// dialRecordedTestAgent connects a fake agent for a node secret and answers
// every command with success.
func dialRecordedTestAgent(t *testing.T, ts *httptest.Server, secret string) *recordedTestAgent {
	t.Helper()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"?type=1&secret="+secret, nil)
	if err != nil {
		t.Fatalf("dial test agent: %v", err)
	}
	crypto, err := security.NewAESCrypto(secret)
	if err != nil {
		t.Fatalf("crypto: %v", err)
	}

	agent := &recordedTestAgent{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, payload, readErr := conn.ReadMessage()
			if readErr != nil {
				return
			}
			var envelope struct {
				Encrypted bool   `json:"encrypted"`
				Data      string `json:"data"`
			}
			if err := json.Unmarshal(payload, &envelope); err != nil {
				return
			}
			if envelope.Encrypted {
				decrypted, decryptErr := crypto.Decrypt(envelope.Data)
				if decryptErr != nil {
					return
				}
				payload = []byte(decrypted)
			}
			var command cleanupAgentCommand
			if err := json.Unmarshal(payload, &command); err != nil {
				return
			}
			agent.mu.Lock()
			agent.commands = append(agent.commands, command)
			agent.mu.Unlock()
			if err := conn.WriteJSON(map[string]interface{}{
				"type":      command.Type,
				"requestId": command.RequestID,
				"success":   true,
			}); err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		_ = conn.Close()
		<-done
	})
	return agent
}

func waitNodeConnected(t *testing.T, server *ws.Server, nodeID int64) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if server.IsNodeOnline(nodeID) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("node %d did not connect", nodeID)
}

// TestForwardMultiEntryOfflineWarningAndReconnectSync covers the multi-entry
// consistency checklist: a rule with one offline entry is saved with a
// warning and keeps the entry "pending"; once that entry reconnects the next
// sync succeeds on both entries and the deploy status flips to ok.
func TestForwardMultiEntryOfflineWarningAndReconnectSync(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "multi-entry.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	for _, node := range []model.Node{
		{ID: 1, Name: "entry-a", Secret: "multi-entry-secret-a", ServerIP: "10.60.0.1", Port: "30000", Status: 1},
		{ID: 2, Name: "entry-b", Secret: "multi-entry-secret-b", ServerIP: "10.60.0.2", Port: "30000", Status: 1},
	} {
		if err := r.DB().Create(&node).Error; err != nil {
			t.Fatalf("create node %d: %v", node.ID, err)
		}
	}

	server := ws.NewServer(r, "test-jwt-secret")
	ts := httptest.NewServer(server)
	t.Cleanup(ts.Close)

	agentA := dialRecordedTestAgent(t, ts, "multi-entry-secret-a")
	waitNodeConnected(t, server, 1)

	now := time.Now().UnixMilli()
	tunnel := model.Tunnel{
		Name:         "multi-entry-tunnel",
		TrafficRatio: 1,
		Type:         1,
		Protocol:     "tls",
		Flow:         99999,
		CreatedTime:  now,
		UpdatedTime:  now,
		Status:       1,
	}
	if err := r.DB().Create(&tunnel).Error; err != nil {
		t.Fatalf("create tunnel: %v", err)
	}
	for i, nodeID := range []int64{1, 2} {
		if err := r.DB().Create(&model.ChainTunnel{
			TunnelID:  tunnel.ID,
			ChainType: "1",
			NodeID:    nodeID,
			Inx:       sql.NullInt64{Int64: int64(i), Valid: true},
		}).Error; err != nil {
			t.Fatalf("create chain_tunnel %d: %v", nodeID, err)
		}
	}
	forward := model.Forward{
		Name:        "multi-entry-forward",
		TunnelID:    tunnel.ID,
		RemoteAddr:  "1.1.1.1:443",
		Strategy:    "fifo",
		CreatedTime: now,
		UpdatedTime: now,
		Status:      1,
	}
	if err := r.DB().Create(&forward).Error; err != nil {
		t.Fatalf("create forward: %v", err)
	}
	for _, nodeID := range []int64{1, 2} {
		if err := r.DB().Create(&model.ForwardPort{ForwardID: forward.ID, NodeID: nodeID, Port: 24601}).Error; err != nil {
			t.Fatalf("create forward_port %d: %v", nodeID, err)
		}
	}

	h := &Handler{repo: r, wsServer: server}
	record, err := h.getForwardRecord(forward.ID)
	if err != nil {
		t.Fatalf("load forward: %v", err)
	}

	_, warnings, err := h.syncForwardServicesDetailed(record, "UpdateService", true)
	if err != nil {
		t.Fatalf("sync with one offline entry: %v", err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "entry-b") {
		t.Fatalf("warnings = %v, want one for the offline entry-b", warnings)
	}
	if got := agentA.countOf("UpdateService"); got != 1 {
		t.Fatalf("online entry received %d UpdateService commands, want 1", got)
	}

	rows, err := r.ListForwardDeployStatusViews([]int64{forward.ID})
	if err != nil {
		t.Fatalf("list deploy status: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("deploy status rows = %+v, want 2", rows)
	}
	stateByNode := map[int64]string{}
	reasonByNode := map[int64]string{}
	for _, row := range rows {
		stateByNode[row.NodeID] = row.State
		reasonByNode[row.NodeID] = row.PendingReason
	}
	if stateByNode[1] != repo.ForwardDeployStateOK {
		t.Fatalf("entry-a state = %q, want ok", stateByNode[1])
	}
	if stateByNode[2] != repo.ForwardDeployStatePending {
		t.Fatalf("entry-b state = %q, want pending while offline", stateByNode[2])
	}
	if !strings.Contains(reasonByNode[2], "不在线") {
		t.Fatalf("entry-b pending reason = %q", reasonByNode[2])
	}

	// The offline entry reconnects: the next sync (what onNodeOnline triggers)
	// must push the config to it and clear the pending status.
	agentB := dialRecordedTestAgent(t, ts, "multi-entry-secret-b")
	waitNodeConnected(t, server, 2)

	_, warnings, err = h.syncForwardServicesDetailed(record, "UpdateService", true)
	if err != nil {
		t.Fatalf("sync after reconnect: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings after reconnect = %v, want none", warnings)
	}
	if got := agentB.countOf("UpdateService"); got != 1 {
		t.Fatalf("reconnected entry received %d UpdateService commands, want 1", got)
	}
	if got := agentA.countOf("UpdateService"); got != 2 {
		t.Fatalf("entry-a should be re-synced too, got %d UpdateService commands", got)
	}

	rows, err = r.ListForwardDeployStatusViews([]int64{forward.ID})
	if err != nil {
		t.Fatalf("list deploy status after reconnect: %v", err)
	}
	for _, row := range rows {
		if row.State != repo.ForwardDeployStateOK || row.LastSuccessTime == 0 || row.RetryCount != 0 {
			t.Fatalf("entry %d not ok after reconnect: %+v", row.NodeID, row)
		}
	}
}

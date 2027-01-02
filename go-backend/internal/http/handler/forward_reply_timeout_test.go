package handler

import (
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

type testAgentReply struct {
	reply   bool
	success bool
	message string
	delay   time.Duration
}

type replyAgent struct {
	mu       sync.Mutex
	commands []cleanupAgentCommand
}

func (a *replyAgent) record(command cleanupAgentCommand) {
	a.mu.Lock()
	a.commands = append(a.commands, command)
	a.mu.Unlock()
}

func (a *replyAgent) ofType(commandType string) []cleanupAgentCommand {
	a.mu.Lock()
	defer a.mu.Unlock()

	var out []cleanupAgentCommand

	for _, command := range a.commands {
		if command.Type == commandType {
			out = append(out, command)
		}
	}

	return out
}

type agentReplyPolicy struct {
	mu sync.Mutex
	fn func(cleanupAgentCommand) testAgentReply
}

func (p *agentReplyPolicy) set(fn func(cleanupAgentCommand) testAgentReply) {
	p.mu.Lock()
	p.fn = fn
	p.mu.Unlock()
}

func (p *agentReplyPolicy) reply(command cleanupAgentCommand) testAgentReply {
	p.mu.Lock()
	fn := p.fn
	p.mu.Unlock()

	if fn == nil {
		return testAgentReply{reply: true, success: true}
	}

	return fn(command)
}

// startReplyAgent connects a fake agent for `secret` to the ws server and
// answers each command through `decide`. A reply with reply=false is dropped,
// which is what a lost or delayed answer looks like to the panel.
func startReplyAgent(t *testing.T, baseURL, secret string, decide func(cleanupAgentCommand) testAgentReply) *replyAgent {
	t.Helper()

	url := "ws" + strings.TrimPrefix(baseURL, "http") + "?type=1&secret=" + secret

	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial test agent %s: %v", secret, err)
	}

	crypto, err := security.NewAESCrypto(secret)
	if err != nil {
		t.Fatalf("crypto for %s: %v", secret, err)
	}

	agent := &replyAgent{}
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

			if err := json.Unmarshal(payload, &envelope); err == nil && envelope.Encrypted && strings.TrimSpace(envelope.Data) != "" {
				decrypted, decryptErr := crypto.Decrypt(envelope.Data)

				if decryptErr != nil {
					t.Errorf("decrypt command: %v", decryptErr)

					return
				}

				payload = []byte(decrypted)
			}

			var command cleanupAgentCommand

			if err := json.Unmarshal(payload, &command); err != nil {
				t.Errorf("decode command: %v", err)

				return
			}

			agent.record(command)

			answer := decide(command)
			if !answer.reply {
				continue
			}

			if answer.delay > 0 {
				time.Sleep(answer.delay)
			}

			if err := conn.WriteJSON(map[string]interface{}{
				"type":      command.Type,
				"requestId": command.RequestID,
				"success":   answer.success,
				"message":   answer.message,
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

func serviceNamesOfCommand(command cleanupAgentCommand) []string {
	var payload struct {
		Services []string `json:"services"`
	}

	if err := json.Unmarshal(command.Data, &payload); err != nil {
		return nil
	}

	return payload.Services
}

func waitReplyAgentOnline(t *testing.T, online <-chan int64, want int64) {
	t.Helper()

	deadline := time.After(3 * time.Second)

	for {
		select {
		case id := <-online:
			if id == want {
				return
			}
		case <-deadline:
			t.Fatalf("mock node %d did not come online", want)
		}
	}
}

func countForwardCleanupTasks(t *testing.T, r *repo.Repository) int {
	t.Helper()

	var count int64

	if err := r.DB().Model(&model.ForwardCleanupTask{}).Count(&count).Error; err != nil {
		t.Fatalf("count cleanup tasks: %v", err)
	}

	return int(count)
}

// newReplyTimeoutFixture builds a tunnel with three entry nodes: node 1 (A)
// whose replies the test controls, node 2 (B) which fails every service
// command, and node 3 which is never connected.
func newReplyTimeoutFixture(
	t *testing.T,
	bReply func(cleanupAgentCommand) testAgentReply,
) (*Handler, *repo.Repository, *model.Tunnel, *model.Forward, *replyAgent, *agentReplyPolicy) {
	t.Helper()

	oldTimeout := defaultNodeCommandTimeout
	defaultNodeCommandTimeout = 150 * time.Millisecond

	t.Cleanup(func() { defaultNodeCommandTimeout = oldTimeout })

	r, err := repo.Open(filepath.Join(t.TempDir(), "reply-timeout.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}

	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()
	nodes := []model.Node{
		{ID: 1, Name: "entry-a", Secret: "reply-timeout-a", ServerIP: "10.70.0.1", Port: "30000", Status: 1},
		{ID: 2, Name: "entry-b", Secret: "reply-timeout-b", ServerIP: "10.70.0.2", Port: "30000", Status: 1},
		{ID: 3, Name: "entry-offline", Secret: "reply-timeout-offline", ServerIP: "10.70.0.3", Port: "30000", Status: 1},
	}

	for i := range nodes {
		if err := r.DB().Create(&nodes[i]).Error; err != nil {
			t.Fatalf("create node %s: %v", nodes[i].Name, err)
		}
	}

	tunnel := model.Tunnel{ID: 1, Name: "reply-timeout-tunnel", TrafficRatio: 1, Type: 1, Protocol: "tls", Flow: 99999, CreatedTime: now, UpdatedTime: now, Status: 1}
	if err := r.DB().Create(&tunnel).Error; err != nil {
		t.Fatalf("create tunnel: %v", err)
	}

	for _, nodeID := range []int64{1, 2, 3} {
		if err := r.DB().Create(&model.ChainTunnel{TunnelID: tunnel.ID, ChainType: "1", NodeID: nodeID}).Error; err != nil {
			t.Fatalf("create chain node %d: %v", nodeID, err)
		}
	}

	forward := model.Forward{ID: 1, Name: "reply-timeout-forward", TunnelID: tunnel.ID, RemoteAddr: "1.1.1.1:443", Strategy: "fifo", CreatedTime: now, UpdatedTime: now, Status: 1}
	if err := r.DB().Create(&forward).Error; err != nil {
		t.Fatalf("create forward: %v", err)
	}

	for _, nodeID := range []int64{1, 2, 3} {
		if err := r.DB().Create(&model.ForwardPort{ForwardID: forward.ID, NodeID: nodeID, Port: 24001}).Error; err != nil {
			t.Fatalf("create forward port %d: %v", nodeID, err)
		}
	}

	server := ws.NewServer(r, "test-jwt-secret")
	online := make(chan int64, 8)
	server.SetNodeOnlineHook(func(nodeID int64) { online <- nodeID })
	ts := httptest.NewServer(server)
	t.Cleanup(ts.Close)

	policyA := &agentReplyPolicy{}
	agentA := startReplyAgent(t, ts.URL, nodes[0].Secret, policyA.reply)

	if bReply == nil {
		bReply = func(command cleanupAgentCommand) testAgentReply {
			switch command.Type {
			case "UpdateService", "AddService":
				return testAgentReply{reply: true, success: false, message: "模拟服务下发失败"}
			default:
				return testAgentReply{reply: true, success: true}
			}
		}
	}

	startReplyAgent(t, ts.URL, nodes[1].Secret, bReply)
	waitReplyAgentOnline(t, online, 1)
	waitReplyAgentOnline(t, online, 2)

	h := &Handler{repo: r, wsServer: server}

	return h, r, &tunnel, &forward, agentA, policyA
}

// TestForwardCreateRollbackCleansEntryAfterReplyTimeout covers N02: the agent
// applied the service but the reply timed out. The entry must keep its exact
// service names so the failed create's rollback removes the listener again.
func TestForwardCreateRollbackCleansEntryAfterReplyTimeout(t *testing.T) {
	h, r, tunnel, forward, agentA, policyA := newReplyTimeoutFixture(t, nil)

	policyA.set(func(command cleanupAgentCommand) testAgentReply {
		switch command.Type {
		case "UpdateService", "AddService":
			// Applied by the agent, but the reply never arrives.
			return testAgentReply{reply: false}
		default:
			return testAgentReply{reply: true, success: true}
		}
	})

	record, err := h.getForwardRecord(forward.ID)
	if err != nil {
		t.Fatalf("load forward: %v", err)
	}
	tunnelRec, err := h.getTunnelRecord(tunnel.ID)
	if err != nil {
		t.Fatalf("load tunnel: %v", err)
	}

	syncResult, warnings, syncErr := h.syncForwardServicesDetailed(record, "UpdateService", true)
	if syncErr == nil {
		t.Fatal("expected the failing entry to fail the sync")
	}

	if !strings.Contains(strings.Join(warnings, " "), "entry-a") {
		t.Fatalf("expected a skip warning for the timed-out entry, got %v", warnings)
	}

	names := syncResult.ServiceNamesByNode[1]
	if len(names) != 2 || names[0] != "1_0_0_tcp" || names[1] != "1_0_0_udp" {
		t.Fatalf("timed-out entry must keep its service names for rollback, got %v", syncResult.ServiceNamesByNode)
	}

	if len(syncResult.ServiceNamesByNode[3]) != 0 {
		t.Fatalf("offline entry must not be queued for cleanup, got %v", syncResult.ServiceNamesByNode[3])
	}

	rollbackErr := h.rollbackFailedForwardCreate(record, tunnelRec, []int64{1, 2, 3}, false, syncResult, syncErr)
	if rollbackErr == nil || !strings.Contains(rollbackErr.Error(), "下发失败") {
		t.Fatalf("unexpected rollback error: %v", rollbackErr)
	}

	if strings.Contains(rollbackErr.Error(), "待重试") {
		t.Fatalf("cleanup should have succeeded, got %v", rollbackErr)
	}

	deletes := agentA.ofType("DeleteService")
	if len(deletes) != 1 {
		t.Fatalf("expected one DeleteService for entry-a, got %d", len(deletes))
	}

	if got := serviceNamesOfCommand(deletes[0]); len(got) != 2 || got[0] != "1_0_0_tcp" || got[1] != "1_0_0_udp" {
		t.Fatalf("unexpected DeleteService payload: %v", got)
	}

	if count := countForwardCleanupTasks(t, r); count != 0 {
		t.Fatalf("expected no pending cleanup task, got %d", count)
	}

	var forwardRows int64
	if err := r.DB().Model(&model.Forward{}).Where("id = ?", forward.ID).Count(&forwardRows).Error; err != nil {
		t.Fatalf("count forward rows: %v", err)
	}

	if forwardRows != 0 {
		t.Fatalf("expected the forward row to be removed, got %d", forwardRows)
	}
}

// TestForwardCreateRollbackQueuesCleanupWhenTimedOutEntryDeleteAlsoFails
// covers the second half of N02: cleanup that cannot be confirmed is persisted
// and drained once the agent answers again.
func TestForwardCreateRollbackQueuesCleanupWhenTimedOutEntryDeleteAlsoFails(t *testing.T) {
	h, r, tunnel, forward, agentA, policyA := newReplyTimeoutFixture(t, nil)

	policyA.set(func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: false}
	})

	record, err := h.getForwardRecord(forward.ID)
	if err != nil {
		t.Fatalf("load forward: %v", err)
	}
	tunnelRec, err := h.getTunnelRecord(tunnel.ID)
	if err != nil {
		t.Fatalf("load tunnel: %v", err)
	}

	syncResult, _, syncErr := h.syncForwardServicesDetailed(record, "UpdateService", true)
	if syncErr == nil {
		t.Fatal("expected the failing entry to fail the sync")
	}

	rollbackErr := h.rollbackFailedForwardCreate(record, tunnelRec, []int64{1, 2, 3}, false, syncResult, syncErr)
	if rollbackErr == nil || !strings.Contains(rollbackErr.Error(), "待重试") {
		t.Fatalf("expected a persisted retry notice, got %v", rollbackErr)
	}

	var task model.ForwardCleanupTask
	if err := r.DB().Where("node_id = ?", 1).First(&task).Error; err != nil {
		t.Fatalf("expected a cleanup task for entry-a: %v", err)
	}

	if task.Mode != repo.ForwardCleanupModeGOST || !strings.Contains(task.ServiceNames, "1_0_0_tcp") {
		t.Fatalf("unexpected cleanup task: %+v", task)
	}

	// The agent answers again: the persisted task must drain and stay gone.
	policyA.set(func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: true, success: true}
	})

	before := len(agentA.ofType("DeleteService"))
	h.retryPendingForwardCleanups()

	if count := countForwardCleanupTasks(t, r); count != 0 {
		t.Fatalf("expected the cleanup task to drain, got %d", count)
	}

	if len(agentA.ofType("DeleteService")) <= before {
		t.Fatal("expected the retry to issue DeleteService")
	}

	// A second pass is a no-op: completed tasks never come back.
	h.retryPendingForwardCleanups()

	if count := countForwardCleanupTasks(t, r); count != 0 {
		t.Fatalf("expected no cleanup task after a repeated retry, got %d", count)
	}
}

// TestForwardLateReplyAfterTimeoutDoesNotBreakNextCommand covers the delayed
// reply case: a reply that arrives after the panel timed out must be ignored
// and must not be mistaken for the answer to the follow-up AddService call.
func TestForwardLateReplyAfterTimeoutDoesNotBreakNextCommand(t *testing.T) {
	allowAll := func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: true, success: true}
	}

	h, _, _, forward, agentA, policyA := newReplyTimeoutFixture(t, allowAll)

	policyA.set(func(command cleanupAgentCommand) testAgentReply {
		switch command.Type {
		case "UpdateService":
			return testAgentReply{reply: true, success: true, delay: 250 * time.Millisecond}
		default:
			return testAgentReply{reply: true, success: true}
		}
	})

	record, err := h.getForwardRecord(forward.ID)
	if err != nil {
		t.Fatalf("load forward: %v", err)
	}
	syncResult, warnings, syncErr := h.syncForwardServicesDetailed(record, "UpdateService", true)
	if syncErr != nil {
		t.Fatalf("expected the fallback AddService to succeed after a late reply, got %v", syncErr)
	}

	for _, warning := range warnings {
		if strings.Contains(warning, "entry-a") {
			t.Fatalf("timed-out entry should recover via AddService, got warning %q", warning)
		}
	}

	if len(syncResult.ServiceNamesByNode[1]) != 2 {
		t.Fatalf("expected service names for entry-a, got %v", syncResult.ServiceNamesByNode)
	}

	if len(agentA.ofType("AddService")) == 0 {
		t.Fatal("expected an AddService fallback after the UpdateService timeout")
	}

	if got := len(agentA.ofType("DeleteService")); got != 0 {
		t.Fatalf("successful sync must not delete anything, got %d DeleteService", got)
	}
}

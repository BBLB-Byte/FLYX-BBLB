package handler

import (
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func seedDeployStatusForward(t *testing.T, r *repo.Repository, status int) int64 {
	t.Helper()

	now := time.Now().UnixMilli()
	tunnel := model.Tunnel{
		Name:         "deploy-status-tunnel",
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
	if err := r.DB().Create(&model.ChainTunnel{TunnelID: tunnel.ID, ChainType: "1", NodeID: 1}).Error; err != nil {
		t.Fatalf("create chain_tunnel: %v", err)
	}
	forward := model.Forward{
		Name:        "deploy-status-forward",
		TunnelID:    tunnel.ID,
		RemoteAddr:  "1.1.1.1:443",
		Strategy:    "fifo",
		CreatedTime: now,
		UpdatedTime: now,
		Status:      status,
	}
	if err := r.DB().Create(&forward).Error; err != nil {
		t.Fatalf("create forward: %v", err)
	}
	if err := r.DB().Create(&model.ForwardPort{ForwardID: forward.ID, NodeID: 1, Port: 24501}).Error; err != nil {
		t.Fatalf("create forward_port: %v", err)
	}
	return forward.ID
}

func deployStatusRowOf(t *testing.T, r *repo.Repository, forwardID int64) repo.ForwardDeployStatusView {
	t.Helper()

	rows, err := r.ListForwardDeployStatusViews([]int64{forwardID})
	if err != nil {
		t.Fatalf("list deploy status: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("deploy status rows = %+v, want 1", rows)
	}
	return rows[0]
}

// TestForwardDeployStatusTracksSuccessFailureAndPending covers the per-entry
// deploy state shown in the panel: a successful sync records the entry as ok,
// a rejected command records the failure, and an offline or slow entry stays
// pending with a reason instead of being reported as deployed.
func TestForwardDeployStatusTracksSuccessFailureAndPending(t *testing.T) {
	oldTimeout := defaultNodeCommandTimeout
	defaultNodeCommandTimeout = 150 * time.Millisecond
	t.Cleanup(func() { defaultNodeCommandTimeout = oldTimeout })

	h, r, _, policy := newForwardCleanupTestHandler(t)
	forwardID := seedDeployStatusForward(t, r, 1)
	forward, err := h.getForwardRecord(forwardID)
	if err != nil {
		t.Fatalf("load forward: %v", err)
	}

	// 1. Successful sync → ok with both timestamps and no retry count.
	policy.set(func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: true, success: true}
	})
	if _, _, err := h.syncForwardServicesDetailed(forward, "UpdateService", true); err != nil {
		t.Fatalf("sync forward: %v", err)
	}
	row := deployStatusRowOf(t, r, forwardID)
	if row.State != repo.ForwardDeployStateOK {
		t.Fatalf("state after success = %q, want ok", row.State)
	}
	if row.NodeID != 1 || row.NodeName != "cleanup-node" {
		t.Fatalf("deploy row identity = node %d (%q), want 1 (cleanup-node)", row.NodeID, row.NodeName)
	}
	if row.LastSuccessTime <= 0 || row.LastAttemptTime <= 0 {
		t.Fatalf("success timestamps missing: %+v", row)
	}
	if row.RetryCount != 0 {
		t.Fatalf("retry count after success = %d, want 0", row.RetryCount)
	}
	successAt := row.LastSuccessTime

	// 2. Rejected command → failed, keeps the previous success time and
	// counts the retry.
	policy.set(func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: true, success: false, message: "gost: boom"}
	})
	if _, _, err := h.syncForwardServicesDetailed(forward, "UpdateService", true); err == nil {
		t.Fatal("expected sync to fail when the agent rejects the command")
	}
	row = deployStatusRowOf(t, r, forwardID)
	if row.State != repo.ForwardDeployStateFailed {
		t.Fatalf("state after failure = %q, want failed", row.State)
	}
	if !strings.Contains(row.LastError, "gost: boom") {
		t.Fatalf("last error = %q, want gost: boom", row.LastError)
	}
	if row.RetryCount != 1 {
		t.Fatalf("retry count after failure = %d, want 1", row.RetryCount)
	}
	if row.LastSuccessTime != successAt {
		t.Fatalf("failure must keep the last success time: got %d, want %d", row.LastSuccessTime, successAt)
	}

	// 3. Offline node → pending with a reason and the retry count grows.
	policy.set(func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: true, success: false, message: "服务器不在线"}
	})
	_, warnings, err := h.syncForwardServicesDetailed(forward, "UpdateService", true)
	if err != nil {
		t.Fatalf("offline entry must be skipped with a warning, got error: %v", err)
	}
	offlineWarning := strings.Join(warnings, " ")
	if !strings.Contains(offlineWarning, "不在线，已跳过下发") {
		t.Fatalf("offline warning = %q, want skip notice", offlineWarning)
	}
	row = deployStatusRowOf(t, r, forwardID)
	if row.State != repo.ForwardDeployStatePending {
		t.Fatalf("state after offline = %q, want pending", row.State)
	}
	if !strings.Contains(row.PendingReason, "不在线") {
		t.Fatalf("pending reason = %q, want offline explanation", row.PendingReason)
	}
	offlineReason := row.PendingReason
	if row.RetryCount != 2 {
		t.Fatalf("retry count after offline = %d, want 2", row.RetryCount)
	}
	if row.LastSuccessTime != successAt {
		t.Fatalf("offline attempt must keep the last success time: got %d, want %d", row.LastSuccessTime, successAt)
	}

	// 4. Reply timeout → pending with the timeout explanation. The command was
	// already sent, so the warning must not claim it was skipped.
	policy.set(func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: false}
	})
	_, warnings, err = h.syncForwardServicesDetailed(forward, "UpdateService", true)
	if err != nil {
		t.Fatalf("timed-out entry must be skipped with a warning, got error: %v", err)
	}
	replyWarning := strings.Join(warnings, " ")
	if !strings.Contains(replyWarning, "命令已发出但响应超时") ||
		!strings.Contains(replyWarning, "实际状态待确认") ||
		strings.Contains(replyWarning, "已跳过下发") {
		t.Fatalf("reply-timeout warning = %q, want uncertain-state notice without skip wording", replyWarning)
	}
	row = deployStatusRowOf(t, r, forwardID)
	if row.State != repo.ForwardDeployStatePending {
		t.Fatalf("state after timeout = %q, want pending", row.State)
	}
	if !strings.Contains(row.PendingReason, "超时") {
		t.Fatalf("pending reason after timeout = %q, want timeout explanation", row.PendingReason)
	}
	replyReason := row.PendingReason

	// 5. Connect timeout before the command is delivered is a third, distinct
	// pending reason.
	connectionErr := errors.New("dial tcp 10.71.0.1:30000: i/o timeout")
	if !isCommandConnectionTimeoutError(connectionErr) {
		t.Fatal("dial timeout must be classified as a connection timeout")
	}
	if isCommandReplyLostError(connectionErr) {
		t.Fatal("a connect timeout must not be classified as a lost command reply")
	}
	h.recordForwardDeployOutcome(forwardID, 1, connectionErr)
	row = deployStatusRowOf(t, r, forwardID)
	if row.State != repo.ForwardDeployStatePending {
		t.Fatalf("state after connect timeout = %q, want pending", row.State)
	}
	connectionReason := row.PendingReason
	if !strings.Contains(connectionReason, "连接超时") || strings.Contains(connectionReason, "不在线") {
		t.Fatalf("connect-timeout pending reason = %q", connectionReason)
	}
	if offlineReason == replyReason || offlineReason == connectionReason || replyReason == connectionReason {
		t.Fatalf("three pending reasons must differ: offline=%q reply=%q connection=%q", offlineReason, replyReason, connectionReason)
	}

	// 6. A later success clears the error, the pending reason and the counter.
	policy.set(func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: true, success: true}
	})
	if _, _, err := h.syncForwardServicesDetailed(forward, "UpdateService", true); err != nil {
		t.Fatalf("recover sync: %v", err)
	}
	row = deployStatusRowOf(t, r, forwardID)
	if row.State != repo.ForwardDeployStateOK {
		t.Fatalf("state after recovery = %q, want ok", row.State)
	}
	if row.RetryCount != 0 || row.LastError != "" || row.PendingReason != "" {
		t.Fatalf("recovery must clear failure fields: %+v", row)
	}
	if row.LastSuccessTime <= successAt {
		t.Fatalf("recovery must advance the last success time: got %d, want > %d", row.LastSuccessTime, successAt)
	}
}

// TestForwardDeployStatusPrunedAndCascaded covers cleanup: entries removed
// from a forward disappear, and deleting a forward or a node drops its rows.
func TestForwardDeployStatusPrunedAndCascaded(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "deploy-cascade.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	for _, id := range []int64{1, 2} {
		if err := r.DB().Create(&model.Node{ID: id, Name: "node", Secret: "deploy-cascade-secret", ServerIP: "10.90.0.1", Port: "30000", Status: 1}).Error; err != nil {
			t.Fatalf("create node %d: %v", id, err)
		}
	}
	now := time.Now().UnixMilli()
	tunnel := model.Tunnel{Name: "cascade-tunnel", TrafficRatio: 1, Type: 1, Protocol: "tls", Flow: 99999, CreatedTime: now, UpdatedTime: now, Status: 1}
	if err := r.DB().Create(&tunnel).Error; err != nil {
		t.Fatalf("create tunnel: %v", err)
	}
	forward := model.Forward{Name: "cascade-forward", TunnelID: tunnel.ID, RemoteAddr: "1.1.1.1:443", Strategy: "fifo", CreatedTime: now, UpdatedTime: now, Status: 1}
	if err := r.DB().Create(&forward).Error; err != nil {
		t.Fatalf("create forward: %v", err)
	}

	if err := r.RecordForwardDeploySuccess(forward.ID, 1, now); err != nil {
		t.Fatalf("record node 1 success: %v", err)
	}
	if err := r.RecordForwardDeploySuccess(forward.ID, 2, now); err != nil {
		t.Fatalf("record node 2 success: %v", err)
	}

	if err := r.PruneForwardDeployStatuses(forward.ID, []int64{1}); err != nil {
		t.Fatalf("prune: %v", err)
	}
	rows, err := r.ListForwardDeployStatusViews([]int64{forward.ID})
	if err != nil {
		t.Fatalf("list after prune: %v", err)
	}
	if len(rows) != 1 || rows[0].NodeID != 1 {
		t.Fatalf("prune kept %+v, want only node 1", rows)
	}

	if err := r.DeleteForwardCascade(forward.ID); err != nil {
		t.Fatalf("delete forward: %v", err)
	}
	rows, err = r.ListForwardDeployStatusViews(nil)
	if err != nil {
		t.Fatalf("list after delete: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("deploy rows survived forward delete: %+v", rows)
	}

	// Deleting a node must drop the rows of that entry as well.
	if err := r.RecordForwardDeploySuccess(404, 1, now); err != nil {
		t.Fatalf("record node 1: %v", err)
	}
	if err := r.RecordForwardDeploySuccess(404, 2, now); err != nil {
		t.Fatalf("record node 2: %v", err)
	}
	if err := r.DeleteNodeCascade(1); err != nil {
		t.Fatalf("delete node: %v", err)
	}
	rows, err = r.ListForwardDeployStatusViews([]int64{404})
	if err != nil {
		t.Fatalf("list after node delete: %v", err)
	}
	if len(rows) != 1 || rows[0].NodeID != 2 {
		t.Fatalf("node delete must drop only node 1 rows, got %+v", rows)
	}
}

func TestForwardDeployWarningsDistinguishFailureModes(t *testing.T) {
	offline := errors.New("服务器不在线")
	connectionTimeout := errors.New("dial tcp 10.71.0.1:30000: i/o timeout")
	replyLost := errors.New("等待服务器响应超时")

	offlineWarning := forwardDeploySkipWarning("entry-a", offline)
	connectionWarning := forwardDeploySkipWarning("entry-a", connectionTimeout)
	replyWarning := forwardDeploySkipWarning("entry-a", replyLost)

	if !strings.Contains(offlineWarning, "不在线，已跳过下发") {
		t.Fatalf("offline warning = %q", offlineWarning)
	}
	if !strings.Contains(connectionWarning, "连接超时") ||
		!strings.Contains(connectionWarning, "命令未下发") ||
		strings.Contains(connectionWarning, "不在线") ||
		strings.Contains(connectionWarning, "实际状态待确认") {
		t.Fatalf("connection-timeout warning = %q", connectionWarning)
	}
	if !strings.Contains(replyWarning, "命令已发出但响应超时") ||
		!strings.Contains(replyWarning, "实际状态待确认") ||
		strings.Contains(replyWarning, "已跳过下发") ||
		strings.Contains(replyWarning, "不在线") {
		t.Fatalf("reply-timeout warning = %q", replyWarning)
	}
	if offlineWarning == connectionWarning || offlineWarning == replyWarning || connectionWarning == replyWarning {
		t.Fatalf("three warnings must differ: %q / %q / %q", offlineWarning, connectionWarning, replyWarning)
	}
}

type forwardDeleteStateCounts struct {
	forwards int64
	ports    int64
	deploy   int64
	counters int64
}

func seedForwardDeletionState(t *testing.T, r *repo.Repository, forwardID, at int64) {
	t.Helper()
	if err := r.RecordForwardDeploySuccess(forwardID, 1, at); err != nil {
		t.Fatalf("record deploy status for forward %d: %v", forwardID, err)
	}
	if err := r.UpsertNftCounterStates([]repo.NftCounterStateInput{{
		NodeID:        1,
		ForwardID:     forwardID,
		Protocol:      "tcp",
		Direction:     "to-target",
		RuleHash:      "delete-cascade",
		Bytes:         100,
		Packets:       1,
		CollectedTime: at,
	}}, at); err != nil {
		t.Fatalf("record nft counter for forward %d: %v", forwardID, err)
	}
}

func forwardDeleteStateOf(t *testing.T, r *repo.Repository, forwardID int64) forwardDeleteStateCounts {
	t.Helper()
	count := func(modelValue interface{}, where string) int64 {
		var n int64
		if err := r.DB().Model(modelValue).Where(where, forwardID).Count(&n).Error; err != nil {
			t.Fatalf("count forward %d state: %v", forwardID, err)
		}
		return n
	}
	return forwardDeleteStateCounts{
		forwards: count(&model.Forward{}, "id = ?"),
		ports:    count(&model.ForwardPort{}, "forward_id = ?"),
		deploy:   count(&model.ForwardDeployStatus{}, "forward_id = ?"),
		counters: count(&model.NftCounterState{}, "forward_id = ?"),
	}
}

func TestForwardDeletePathsCleanDeployStateAndPreserveOtherForward(t *testing.T) {
	for _, path := range []string{"normal", "batch", "force"} {
		t.Run(path, func(t *testing.T) {
			h, r, _, _ := newForwardCleanupTestHandler(t)
			now := time.Now().UnixMilli()
			firstID := seedDeployStatusForward(t, r, 1)
			secondID := seedDeployStatusForward(t, r, 1)
			seedForwardDeletionState(t, r, firstID, now+1)
			seedForwardDeletionState(t, r, secondID, now+2)

			res := httptest.NewRecorder()
			switch path {
			case "normal":
				h.forwardDelete(res, newAuthenticatedJSONRequest(t, map[string]int64{"id": firstID}))
			case "batch":
				h.forwardBatchDelete(res, newAuthenticatedJSONRequest(t, map[string][]int64{"ids": {firstID}}))
			case "force":
				h.forwardForceDelete(res, newAuthenticatedJSONRequest(t, map[string]int64{"id": firstID}))
			}
			code, msg := decodeForwardMutationResult(t, res)
			if code != 0 {
				t.Fatalf("%s delete failed: code=%d msg=%q", path, code, msg)
			}

			deleted := forwardDeleteStateOf(t, r, firstID)
			if deleted.forwards != 0 || deleted.ports != 0 || deleted.deploy != 0 || deleted.counters != 0 {
				t.Fatalf("%s delete left state behind: %+v", path, deleted)
			}
			kept := forwardDeleteStateOf(t, r, secondID)
			if kept.forwards != 1 || kept.ports != 1 || kept.deploy != 1 || kept.counters != 1 {
				t.Fatalf("%s delete affected another forward: %+v", path, kept)
			}
		})
	}
}

func TestForwardRollbackDeleteRemovesDeployStatusButPreservesCleanupTask(t *testing.T) {
	h, r, agent, policy := newForwardCleanupTestHandler(t)
	now := time.Now().UnixMilli()
	forwardID := seedDeployStatusForward(t, r, 1)
	seedForwardDeletionState(t, r, forwardID, now+1)

	forward, err := h.getForwardRecord(forwardID)
	if err != nil {
		t.Fatalf("load forward: %v", err)
	}
	tunnel, err := h.getTunnelRecord(forward.TunnelID)
	if err != nil {
		t.Fatalf("load tunnel: %v", err)
	}

	policy.set(func(command cleanupAgentCommand) testAgentReply {
		if command.Type == "DeleteService" {
			return testAgentReply{reply: true, success: false, message: "cleanup temporarily failed"}
		}
		return testAgentReply{reply: true, success: true}
	})
	rollbackErr := h.rollbackFailedForwardCreate(
		forward,
		tunnel,
		[]int64{1},
		false,
		forwardServiceSyncResult{ServiceNamesByNode: map[int64][]string{
			1: {"1_0_0_tcp", "1_0_0_udp"},
		}},
		errors.New("simulated apply failure"),
	)
	if rollbackErr == nil || !strings.Contains(rollbackErr.Error(), "待重试") {
		t.Fatalf("expected persisted cleanup retry notice, got %v", rollbackErr)
	}

	deleted := forwardDeleteStateOf(t, r, forwardID)
	if deleted.forwards != 0 || deleted.ports != 0 || deleted.deploy != 0 || deleted.counters != 0 {
		t.Fatalf("rollback delete left forward state behind: %+v", deleted)
	}
	tasks, err := r.ListForwardCleanupTasks()
	if err != nil {
		t.Fatalf("list cleanup tasks: %v", err)
	}
	if len(tasks) != 1 || tasks[0].ForwardID != forwardID || tasks[0].NodeID != 1 {
		t.Fatalf("rollback cleanup task was not preserved: %+v", tasks)
	}

	beforeRetry := len(agent.ofType("DeleteService"))
	policy.set(func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: true, success: true}
	})
	if err := h.retryPendingForwardCleanups(); err != nil {
		t.Fatalf("cleanup retry failed: %v", err)
	}
	if count := countForwardCleanupTasks(t, r); count != 0 {
		t.Fatalf("cleanup task did not drain after agent recovery, count=%d", count)
	}
	if len(agent.ofType("DeleteService")) <= beforeRetry {
		t.Fatalf("cleanup retry did not issue DeleteService (before=%d after=%d)", beforeRetry, len(agent.ofType("DeleteService")))
	}
}

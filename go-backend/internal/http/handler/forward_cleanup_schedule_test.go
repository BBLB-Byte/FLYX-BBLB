package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/ws"
)

func newForwardCleanupTestHandler(t *testing.T) (*Handler, *repo.Repository, *replyAgent, *agentReplyPolicy) {
	t.Helper()

	r, err := repo.Open(filepath.Join(t.TempDir(), "cleanup-schedule.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}

	t.Cleanup(func() { _ = r.Close() })

	if err := r.DB().Create(&model.Node{ID: 1, Name: "cleanup-node", Secret: "cleanup-schedule-secret", ServerIP: "10.71.0.1", Port: "30000", Status: 1}).Error; err != nil {
		t.Fatalf("create node: %v", err)
	}

	server := ws.NewServer(r, "test-jwt-secret")
	online := make(chan int64, 4)
	server.SetNodeOnlineHook(func(nodeID int64) { online <- nodeID })
	ts := httptest.NewServer(server)
	t.Cleanup(ts.Close)

	policy := &agentReplyPolicy{}
	agent := startReplyAgent(t, ts.URL, "cleanup-schedule-secret", policy.reply)
	waitReplyAgentOnline(t, online, 1)

	return &Handler{repo: r, wsServer: server}, r, agent, policy
}

func seedGostCleanupTask(t *testing.T, r *repo.Repository, forwardID int64, serviceNames string) model.ForwardCleanupTask {
	t.Helper()

	task := &model.ForwardCleanupTask{
		ForwardID:    forwardID,
		NodeID:       1,
		Mode:         repo.ForwardCleanupModeGOST,
		ServiceNames: serviceNames,
		LastError:    "queued",
		Attempts:     1,
	}

	if err := r.SaveForwardCleanupTask(task); err != nil {
		t.Fatalf("save cleanup task: %v", err)
	}

	return *task
}

// TestDeleteNodeCascadeDropsForwardCleanupTasks covers N03: deleting a node
// must drop its pending cleanup tasks in the same transaction.
func TestDeleteNodeCascadeDropsForwardCleanupTasks(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "cleanup-cascade.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}

	t.Cleanup(func() { _ = r.Close() })

	if err := r.DB().Create(&model.Node{ID: 1, Name: "node-to-delete", Secret: "cleanup-cascade-secret", ServerIP: "10.72.0.1", Port: "30000", Status: 1}).Error; err != nil {
		t.Fatalf("create node: %v", err)
	}

	seedGostCleanupTask(t, r, 11, "11_0_0_tcp")

	if err := r.DeleteNodeCascade(1); err != nil {
		t.Fatalf("delete node cascade: %v", err)
	}

	if tasks, err := r.ListForwardCleanupTasks(); err != nil || len(tasks) != 0 {
		t.Fatalf("cleanup tasks of a deleted node must be dropped, got %+v err=%v", tasks, err)
	}
}

// TestRetryPendingCleanupsDropsTaskForMissingNode covers the "old orphan"
// half of N03: a task whose node no longer exists is dropped instead of
// failing forever.
func TestRetryPendingCleanupsDropsTaskForMissingNode(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "cleanup-orphan.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}

	t.Cleanup(func() { _ = r.Close() })

	seedGostCleanupTask(t, r, 12, "12_0_0_tcp")

	h := &Handler{repo: r}
	h.retryPendingForwardCleanups()

	if tasks, err := r.ListForwardCleanupTasks(); err != nil || len(tasks) != 0 {
		t.Fatalf("orphan cleanup task must be dropped, got %+v err=%v", tasks, err)
	}
}

func TestForwardCleanupBackoffGrowsAndCaps(t *testing.T) {
	want := []time.Duration{
		30 * time.Second,
		time.Minute,
		2 * time.Minute,
		4 * time.Minute,
		8 * time.Minute,
		16 * time.Minute,
		30 * time.Minute,
		30 * time.Minute,
	}

	for i, expected := range want {
		if got := forwardCleanupBackoff(i + 1); got != expected {
			t.Fatalf("attempt %d: backoff = %v, want %v", i+1, got, expected)
		}
	}

	if got := forwardCleanupBackoff(100); got != forwardCleanupMaxBackoff {
		t.Fatalf("backoff must cap at %v, got %v", forwardCleanupMaxBackoff, got)
	}

	if got := forwardCleanupBackoff(0); got != forwardCleanupRetryInterval {
		t.Fatalf("attempt 0: backoff = %v, want %v", got, forwardCleanupRetryInterval)
	}
}

// TestFailedCleanupTaskBacksOffUntilDueAgain covers N09: a failed task gets a
// growing NextRunTime, is skipped while not due, and a reconnect still runs it
// early.
func TestFailedCleanupTaskBacksOffUntilDueAgain(t *testing.T) {
	h, r, agent, policy := newForwardCleanupTestHandler(t)

	policy.set(func(command cleanupAgentCommand) testAgentReply {
		if command.Type == "DeleteService" {
			return testAgentReply{reply: true, success: false, message: "cleanup boom"}
		}

		return testAgentReply{reply: true, success: true}
	})

	task := seedGostCleanupTask(t, r, 21, "21_0_0_tcp")

	h.retryPendingForwardCleanups()

	var stored model.ForwardCleanupTask
	if err := r.DB().Where("task_key = ?", task.TaskKey).First(&stored).Error; err != nil {
		t.Fatalf("reload cleanup task: %v", err)
	}

	if stored.Attempts != 2 {
		t.Fatalf("attempts after one failure = %d, want 2", stored.Attempts)
	}

	if stored.LastError != "cleanup boom" {
		t.Fatalf("last error = %q, want %q", stored.LastError, "cleanup boom")
	}

	if stored.NextRunTime <= time.Now().UnixMilli() {
		t.Fatalf("failed task must be scheduled in the future, next_run_time=%d", stored.NextRunTime)
	}

	// Not due yet: a second tick must not send anything again.
	h.retryPendingForwardCleanups()

	if got := len(agent.ofType("DeleteService")); got != 1 {
		t.Fatalf("a task in backoff must not be retried again, got %d DeleteService", got)
	}

	// A reconnect runs the node's tasks early, regardless of the backoff.
	policy.set(func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: true, success: true}
	})

	h.retryPendingForwardCleanupForNode(1)

	if tasks, err := r.ListForwardCleanupTasks(); err != nil || len(tasks) != 0 {
		t.Fatalf("reconnect retry must drain the task, got %+v err=%v", tasks, err)
	}

	if got := len(agent.ofType("DeleteService")); got != 2 {
		t.Fatalf("expected a second DeleteService from the reconnect retry, got %d", got)
	}
}

// TestRetryPendingForwardCleanupsProcessesDueTasksInBatches covers N09's
// batching: one tick processes at most forwardCleanupBatchSize tasks.
func TestRetryPendingForwardCleanupsProcessesDueTasksInBatches(t *testing.T) {
	h, r, agent, policy := newForwardCleanupTestHandler(t)

	policy.set(func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: true, success: true}
	})

	total := forwardCleanupBatchSize + 5
	for i := 0; i < total; i++ {
		id := int64(100 + i)
		seedGostCleanupTask(t, r, id, fmt.Sprintf("%d_0_0_tcp", id))
	}

	h.retryPendingForwardCleanups()

	left, err := r.ListForwardCleanupTasks()
	if err != nil {
		t.Fatalf("list cleanup tasks: %v", err)
	}

	if len(left) != total-forwardCleanupBatchSize {
		t.Fatalf("first tick left %d tasks, want %d", len(left), total-forwardCleanupBatchSize)
	}

	if got := len(agent.ofType("DeleteService")); got != forwardCleanupBatchSize {
		t.Fatalf("first tick sent %d DeleteService, want %d", got, forwardCleanupBatchSize)
	}

	h.retryPendingForwardCleanups()

	if left, err = r.ListForwardCleanupTasks(); err != nil || len(left) != 0 {
		t.Fatalf("second tick must drain the rest, got %+v err=%v", left, err)
	}
}

// TestConcurrentCleanupRetryRunsTaskOnce covers N04: a timer tick and a
// reconnect that list the same task must not both execute it.
func TestConcurrentCleanupRetryRunsTaskOnce(t *testing.T) {
	h, r, agent, policy := newForwardCleanupTestHandler(t)

	received := make(chan struct{}, 4)
	release := make(chan struct{})

	policy.set(func(command cleanupAgentCommand) testAgentReply {
		if command.Type == "DeleteService" {
			received <- struct{}{}
			<-release
		}

		return testAgentReply{reply: true, success: true}
	})

	task := seedGostCleanupTask(t, r, 31, "31_0_0_tcp")
	done := make(chan error, 1)

	go func() { done <- h.runForwardCleanupTask(task) }()
	<-received

	// A reconnect callback lists the same task while the first run is still in
	// flight: it must skip instead of issuing a second cleanup.
	h.retryPendingForwardCleanupForNode(1)

	close(release)

	if err := <-done; err != nil {
		t.Fatalf("cleanup run: %v", err)
	}

	if got := len(agent.ofType("DeleteService")); got != 1 {
		t.Fatalf("concurrent retries must run the task once, got %d DeleteService", got)
	}

	if tasks, err := r.ListForwardCleanupTasks(); err != nil || len(tasks) != 0 {
		t.Fatalf("task must be gone after the successful run, got %+v err=%v", tasks, err)
	}
}

// TestCleanupFailureCannotResurrectCompletedTask covers the other N04 order:
// the task is completed elsewhere while a run is in flight, then that run
// fails. The stale failure must not re-insert the task.
func TestCleanupFailureCannotResurrectCompletedTask(t *testing.T) {
	h, r, _, policy := newForwardCleanupTestHandler(t)

	received := make(chan struct{}, 1)
	release := make(chan struct{})

	policy.set(func(command cleanupAgentCommand) testAgentReply {
		if command.Type == "DeleteService" {
			received <- struct{}{}
			<-release

			return testAgentReply{reply: true, success: false, message: "cleanup failed"}
		}

		return testAgentReply{reply: true, success: true}
	})

	task := seedGostCleanupTask(t, r, 41, "41_0_0_tcp")
	done := make(chan error, 1)

	go func() { done <- h.runForwardCleanupTask(task) }()
	<-received

	// Another path (a successful retry, a node delete) completes the task
	// while this attempt is still waiting for its reply.
	if err := r.DeleteForwardCleanupTask(task.TaskKey); err != nil {
		t.Fatalf("delete task: %v", err)
	}

	close(release)

	if err := <-done; err == nil {
		t.Fatal("expected the failed attempt to report its error")
	}

	if tasks, err := r.ListForwardCleanupTasks(); err != nil || len(tasks) != 0 {
		t.Fatalf("a stale failure must not resurrect the task, got %+v err=%v", tasks, err)
	}
}

func TestForwardCleanupTaskAdminEndpoints(t *testing.T) {
	h, r, _, policy := newForwardCleanupTestHandler(t)

	policy.set(func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: true, success: false, message: "cleanup boom"}
	})

	task := seedGostCleanupTask(t, r, 51, "51_0_0_tcp")

	// First failure backs the task off into the future.
	h.retryPendingForwardCleanups()

	adminCtx := context.WithValue(context.Background(), middleware.ClaimsContextKey, auth.Claims{Sub: "1", RoleID: 0})

	listReq := httptest.NewRequest(http.MethodPost, "/", nil).WithContext(adminCtx)
	listRes := httptest.NewRecorder()
	h.forwardCleanupTaskList(listRes, listReq)

	var listed struct {
		Code int `json:"code"`
		Data struct {
			Total int `json:"total"`
			Tasks []struct {
				TaskKey   string `json:"taskKey"`
				Attempts  int    `json:"attempts"`
				LastError string `json:"lastError"`
			} `json:"tasks"`
		} `json:"data"`
	}

	if err := json.Unmarshal(listRes.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode list response %q: %v", listRes.Body.String(), err)
	}

	if listed.Code != 0 || listed.Data.Total != 1 || len(listed.Data.Tasks) != 1 {
		t.Fatalf("unexpected list response: %s", listRes.Body.String())
	}

	if listed.Data.Tasks[0].TaskKey != task.TaskKey || listed.Data.Tasks[0].Attempts != 2 || listed.Data.Tasks[0].LastError != "cleanup boom" {
		t.Fatalf("unexpected listed task: %+v", listed.Data.Tasks[0])
	}

	// Manual retry clears the backoff and runs the task again right away.
	policy.set(func(cleanupAgentCommand) testAgentReply {
		return testAgentReply{reply: true, success: true}
	})

	retryReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"taskKey":"`+task.TaskKey+`"}`)).WithContext(adminCtx)
	retryRes := httptest.NewRecorder()
	h.forwardCleanupTaskRetry(retryRes, retryReq)

	var retried struct {
		Code int `json:"code"`
		Data struct {
			Reset int `json:"reset"`
			Total int `json:"total"`
		} `json:"data"`
	}

	if err := json.Unmarshal(retryRes.Body.Bytes(), &retried); err != nil {
		t.Fatalf("decode retry response %q: %v", retryRes.Body.String(), err)
	}

	if retried.Code != 0 || retried.Data.Reset != 1 || retried.Data.Total != 0 {
		t.Fatalf("unexpected retry response: %s", retryRes.Body.String())
	}

	if tasks, err := r.ListForwardCleanupTasks(); err != nil || len(tasks) != 0 {
		t.Fatalf("manual retry must drain the task, got %+v err=%v", tasks, err)
	}

	// Non-admin callers are rejected.
	userCtx := context.WithValue(context.Background(), middleware.ClaimsContextKey, auth.Claims{Sub: "2", RoleID: 1})
	deniedReq := httptest.NewRequest(http.MethodPost, "/", nil).WithContext(userCtx)
	deniedRes := httptest.NewRecorder()
	h.forwardCleanupTaskList(deniedRes, deniedReq)

	if !strings.Contains(deniedRes.Body.String(), `"code":-1`) && !strings.Contains(deniedRes.Body.String(), `"code": -1`) {
		t.Fatalf("expected non-admin rejection, got %s", deniedRes.Body.String())
	}
}

func TestForwardCleanupTaskRetryAllEndpoint(t *testing.T) {
	h, r, agent, _ := newForwardCleanupTestHandler(t)

	taskA := seedGostCleanupTask(t, r, 61, "61_0_0_tcp")
	taskB := seedGostCleanupTask(t, r, 62, "62_0_0_tcp")
	future := time.Now().Add(time.Hour).UnixMilli()
	if err := r.DB().Model(&model.ForwardCleanupTask{}).
		Where("task_key IN ?", []string{taskA.TaskKey, taskB.TaskKey}).
		Update("next_run_time", future).Error; err != nil {
		t.Fatalf("backdate cleanup tasks: %v", err)
	}

	adminCtx := context.WithValue(context.Background(), middleware.ClaimsContextKey, auth.Claims{Sub: "1", RoleID: 0})
	retryReq := httptest.NewRequest(http.MethodPost, "/", nil).WithContext(adminCtx)
	retryRes := httptest.NewRecorder()
	h.forwardCleanupTaskRetry(retryRes, retryReq)

	var retried struct {
		Code int `json:"code"`
		Data struct {
			Reset int `json:"reset"`
			Total int `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(retryRes.Body.Bytes(), &retried); err != nil {
		t.Fatalf("decode retry-all response %q: %v", retryRes.Body.String(), err)
	}
	if retried.Code != 0 || retried.Data.Reset != 2 || retried.Data.Total != 0 {
		t.Fatalf("unexpected retry-all response: %s", retryRes.Body.String())
	}
	if got := len(agent.ofType("DeleteService")); got < 2 {
		t.Fatalf("retry-all did not process both cleanup tasks, got %d DeleteService commands", got)
	}

	// The same no-key API call must succeed when there are no tasks.
	emptyRes := httptest.NewRecorder()
	h.forwardCleanupTaskRetry(emptyRes, httptest.NewRequest(http.MethodPost, "/", nil).WithContext(adminCtx))
	var empty struct {
		Code int `json:"code"`
		Data struct {
			Reset int `json:"reset"`
			Total int `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(emptyRes.Body.Bytes(), &empty); err != nil {
		t.Fatalf("decode empty retry-all response %q: %v", emptyRes.Body.String(), err)
	}
	if empty.Code != 0 || empty.Data.Reset != 0 || empty.Data.Total != 0 {
		t.Fatalf("unexpected empty retry-all response: %s", emptyRes.Body.String())
	}
}

package handler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

const (
	// forwardCleanupRetryInterval is the base delay for a failed cleanup task;
	// each further failure doubles it (see forwardCleanupBackoff).
	forwardCleanupRetryInterval = 30 * time.Second
	forwardCleanupMaxBackoff    = 30 * time.Minute
	// forwardCleanupBatchSize caps how many due tasks one tick processes, so
	// a long failing list cannot starve the rest.
	forwardCleanupBatchSize = 20
)

// forwardCleanupBackoff returns the delay before a failed task is retried:
// 30s, 1m, 2m, 4m … capped at 30m.
func forwardCleanupBackoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	delay := forwardCleanupRetryInterval
	for i := 2; i <= attempts; i++ {
		delay *= 2
		if delay >= forwardCleanupMaxBackoff {
			return forwardCleanupMaxBackoff
		}
	}
	if delay > forwardCleanupMaxBackoff {
		return forwardCleanupMaxBackoff
	}
	return delay
}

// rollbackFailedForwardCreate removes the just-created database row and the
// runtime state already pushed by the failed creation. Cleanup failures are
// persisted per node so they can be retried after reconnects or by the
// background cleanup loop.
func (h *Handler) rollbackFailedForwardCreate(
	forward *forwardRecord,
	tunnel *tunnelRecord,
	entryNodeIDs []int64,
	nftMode bool,
	syncResult forwardServiceSyncResult,
	cause error,
) error {
	if h == nil || h.repo == nil || forward == nil {
		return cause
	}
	if deleteErr := h.deleteForwardByID(forward.ID); deleteErr != nil {
		return fmt.Errorf("%v；删除已创建的转发记录失败: %w", cause, deleteErr)
	}

	cleanupIssues := make([]string, 0)
	recordIssue := func(nodeID int64, mode string, names []string, cleanupErr error) {
		saveErr := h.queueForwardCleanupTask(forward.ID, nodeID, mode, names, cleanupErr)
		if saveErr != nil {
			cleanupIssues = append(cleanupIssues, fmt.Sprintf("服务器 %d 回滚失败: %v；保存待重试任务失败: %v", nodeID, cleanupErr, saveErr))
			return
		}
		cleanupIssues = append(cleanupIssues, fmt.Sprintf("服务器 %d 回滚失败: %v；已记录待重试任务", nodeID, cleanupErr))
	}

	switch {
	case nftMode:
		nodes := uniqueInt64s(entryNodeIDs)
		if len(nodes) > 0 {
			if err := h.syncNftablesNode(nodes[0]); err != nil {
				recordIssue(nodes[0], repo.ForwardCleanupModeNftables, nil, err)
			}
		}
	case tunnelIsRealm(tunnel):
		for _, nodeID := range uniqueInt64s(entryNodeIDs) {
			if nodeID <= 0 {
				continue
			}
			warnings, err := h.syncRealmNodes([]int64{nodeID}, nil)
			if err != nil {
				recordIssue(nodeID, repo.ForwardCleanupModeRealm, nil, err)
				continue
			}
			if len(warnings) > 0 {
				// The node is offline. Its kernel config is rendered from the
				// database on reconnect, so no pending task is required.
				log.Printf("forward create rollback deferred realm cleanup forward_id=%d node_id=%d: %s", forward.ID, nodeID, strings.Join(warnings, "；"))
			}
		}
	default:
		for _, nodeID := range uniqueInt64s(entryNodeIDs) {
			names := syncResult.ServiceNamesByNode[nodeID]
			if len(names) == 0 {
				continue
			}
			if err := h.deleteForwardServiceNamesOnNode(nodeID, names); err != nil {
				recordIssue(nodeID, repo.ForwardCleanupModeGOST, names, err)
			}
		}
	}

	if len(cleanupIssues) > 0 {
		return fmt.Errorf("%v；%s", cause, strings.Join(cleanupIssues, "；"))
	}
	return cause
}

func (h *Handler) queueForwardCleanupTask(forwardID, nodeID int64, mode string, names []string, cleanupErr error) error {
	if h == nil || h.repo == nil {
		return errors.New("handler not initialized")
	}
	if cleanupErr == nil {
		cleanupErr = errors.New("unknown cleanup error")
	}
	task := &model.ForwardCleanupTask{
		ForwardID:    forwardID,
		NodeID:       nodeID,
		Mode:         strings.TrimSpace(mode),
		ServiceNames: strings.Join(names, "\n"),
		LastError:    cleanupErr.Error(),
		Attempts:     1,
	}
	if err := h.repo.SaveForwardCleanupTask(task); err != nil {
		return err
	}
	log.Printf("forward cleanup queued forward_id=%d node_id=%d mode=%s error=%v", forwardID, nodeID, mode, cleanupErr)
	return nil
}

// retryPendingForwardCleanups runs the due cleanup tasks. It reports the
// first failure so the background job status can show consecutive failures.
func (h *Handler) retryPendingForwardCleanups() error {
	if h == nil || h.repo == nil {
		return nil
	}
	tasks, err := h.repo.ListDueForwardCleanupTasks(time.Now().UnixMilli(), forwardCleanupBatchSize)
	if err != nil {
		log.Printf("forward cleanup task lookup failed: %v", err)
		return err
	}
	failed := 0
	var firstErr error
	for _, task := range tasks {
		if err := h.runForwardCleanupTask(task); err != nil {
			log.Printf("forward cleanup retry failed task=%s node=%d mode=%s: %v", task.TaskKey, task.NodeID, task.Mode, err)
			failed++
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d 个待清理任务失败：%w", failed, firstErr)
	}
	return nil
}

func (h *Handler) retryPendingForwardCleanupForNode(nodeID int64) {
	if h == nil || h.repo == nil || nodeID <= 0 {
		return
	}
	tasks, err := h.repo.ListForwardCleanupTasksByNode(nodeID)
	if err != nil {
		log.Printf("forward cleanup task lookup failed node=%d: %v", nodeID, err)
		return
	}
	// A reconnect runs the node's tasks right away, even when the failure
	// backoff has not expired yet.
	for _, task := range tasks {
		if err := h.runForwardCleanupTask(task); err != nil {
			log.Printf("forward cleanup reconnect retry failed task=%s node=%d mode=%s: %v", task.TaskKey, nodeID, task.Mode, err)
		}
	}
}

type forwardCleanupTaskRunOutcome int

const (
	forwardCleanupTaskRunSkipped forwardCleanupTaskRunOutcome = iota
	forwardCleanupTaskRunCompleted
	forwardCleanupTaskRunFailed
)

// runForwardCleanupTask executes one listed task, allowing only a single
// in-flight execution per task key. A second caller that listed the same task
// (timer tick vs reconnect, say) is skipped instead of racing with the first.
func (h *Handler) runForwardCleanupTask(task model.ForwardCleanupTask) error {
	_, err := h.runForwardCleanupTaskObserved(task)
	return err
}

// runForwardCleanupTaskObserved is the shared single-task runner. Besides the
// error, it tells the admin retry path whether this call actually completed the
// task or skipped it because another worker owns it / it changed meanwhile.
func (h *Handler) runForwardCleanupTaskObserved(task model.ForwardCleanupTask) (forwardCleanupTaskRunOutcome, error) {
	if h == nil || h.repo == nil {
		return forwardCleanupTaskRunFailed, errors.New("handler not initialized")
	}
	if !h.claimForwardCleanupTask(task.TaskKey) {
		return forwardCleanupTaskRunSkipped, nil
	}
	defer h.releaseForwardCleanupTask(task.TaskKey)

	// The list snapshot may be stale by now: the task could have been
	// completed, dropped with its node, or updated by an earlier retry.
	current, err := h.repo.GetForwardCleanupTask(task.TaskKey)
	if err != nil {
		return forwardCleanupTaskRunFailed, err
	}
	if current == nil {
		return forwardCleanupTaskRunSkipped, nil
	}
	if current.Attempts != task.Attempts || current.UpdatedTime != task.UpdatedTime {
		return forwardCleanupTaskRunSkipped, nil
	}
	if err := h.executeForwardCleanupTask(*current); err != nil {
		return forwardCleanupTaskRunFailed, err
	}
	return forwardCleanupTaskRunCompleted, nil
}

func (h *Handler) claimForwardCleanupTask(taskKey string) bool {
	h.forwardCleanupMu.Lock()
	defer h.forwardCleanupMu.Unlock()
	if h.forwardCleanupRun == nil {
		h.forwardCleanupRun = make(map[string]struct{})
	}
	if _, busy := h.forwardCleanupRun[taskKey]; busy {
		return false
	}
	h.forwardCleanupRun[taskKey] = struct{}{}
	return true
}

func (h *Handler) releaseForwardCleanupTask(taskKey string) {
	h.forwardCleanupMu.Lock()
	delete(h.forwardCleanupRun, taskKey)
	h.forwardCleanupMu.Unlock()
}

func (h *Handler) executeForwardCleanupTask(task model.ForwardCleanupTask) error {
	if h == nil || h.repo == nil {
		return errors.New("handler not initialized")
	}
	node, err := h.repo.GetNodeRecord(task.NodeID)
	if err != nil {
		// Database failure: keep the task so a later attempt can retry.
		return err
	}
	if node == nil {
		// The node was permanently deleted, so there is nothing left to clean
		// up. Drop the task instead of retrying it forever.
		if delErr := h.repo.DeleteForwardCleanupTask(task.TaskKey); delErr != nil {
			return delErr
		}
		log.Printf("forward cleanup task dropped: node=%d task=%s no longer exists", task.NodeID, task.TaskKey)
		return nil
	}
	if node.Status != 1 {
		// Offline: keep the task, but push out the next background attempt.
		// A reconnect runs it early via retryPendingForwardCleanupForNode.
		return h.deferForwardCleanupTask(&task, errors.New("服务器不在线，等待重连后重试"))
	}

	var cleanupErr error
	switch strings.TrimSpace(task.Mode) {
	case repo.ForwardCleanupModeGOST:
		cleanupErr = h.deleteForwardServiceNamesOnNode(task.NodeID, splitCleanupServiceNames(task.ServiceNames))
	case repo.ForwardCleanupModeRealm:
		var warnings []string
		warnings, cleanupErr = h.syncRealmNodes([]int64{task.NodeID}, nil)
		if cleanupErr == nil && len(warnings) > 0 {
			cleanupErr = errors.New(strings.Join(warnings, "；"))
		}
	case repo.ForwardCleanupModeNftables:
		cleanupErr = h.syncNftablesNode(task.NodeID)
	default:
		cleanupErr = fmt.Errorf("unknown forward cleanup mode %q", task.Mode)
	}
	if cleanupErr == nil {
		return h.repo.DeleteForwardCleanupTask(task.TaskKey)
	}
	return h.deferForwardCleanupTask(&task, cleanupErr)
}

// deferForwardCleanupTask records a failed attempt with exponential backoff.
// The write is an update only, so a task that was completed or dropped while
// this attempt was running can never be re-inserted.
func (h *Handler) deferForwardCleanupTask(task *model.ForwardCleanupTask, cause error) error {
	task.Attempts++
	task.LastError = cause.Error()
	task.UpdatedTime = time.Now().UnixMilli()
	task.NextRunTime = task.UpdatedTime + forwardCleanupBackoff(task.Attempts).Milliseconds()
	if _, saveErr := h.repo.UpdateForwardCleanupTaskFailure(task.TaskKey, task.Attempts, task.LastError, task.NextRunTime, task.UpdatedTime); saveErr != nil {
		return errors.Join(cause, saveErr)
	}
	return cause
}

func splitCleanupServiceNames(raw string) []string {
	parts := strings.Split(raw, "\n")
	names := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names
}

func (h *Handler) runForwardCleanupLoop(ctx context.Context) {
	defer h.jobsWG.Done()
	_ = h.runRecordedJob(jobForwardCleanup, h.retryPendingForwardCleanups)

	ticker := time.NewTicker(forwardCleanupRetryInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = h.runRecordedJob(jobForwardCleanup, h.retryPendingForwardCleanups)
		}
	}
}

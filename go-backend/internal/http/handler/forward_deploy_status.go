package handler

import (
	"fmt"
	"log"
	"time"
)

// recordForwardDeployOutcome stores the result of one entry deployment attempt
// for the forward detail view. Recording must never break the deployment
// flow itself, so failures are only logged.
func (h *Handler) recordForwardDeployOutcome(forwardID, nodeID int64, err error) {
	if h == nil || h.repo == nil || forwardID <= 0 || nodeID <= 0 {
		return
	}
	now := time.Now().UnixMilli()

	var saveErr error
	switch {
	case err == nil:
		saveErr = h.repo.RecordForwardDeploySuccess(forwardID, nodeID, now)
	case isCommandReplyLostError(err), isNodeOfflineOrTimeoutError(err):
		saveErr = h.repo.RecordForwardDeployPending(forwardID, nodeID, forwardDeployPendingReason(err), now)
	default:
		saveErr = h.repo.RecordForwardDeployFailure(forwardID, nodeID, err.Error(), now)
	}
	if saveErr != nil {
		log.Printf("forward deploy status save failed forward=%d node=%d: %v", forwardID, nodeID, saveErr)
	}
}

// forwardDeployPendingReason explains why an entry is pending without
// conflating an offline node, a connect timeout and a delivered command whose
// reply was lost.
func forwardDeployPendingReason(err error) string {
	switch {
	case isCommandReplyLostError(err):
		return "命令已发出但响应超时，等待重连后确认补发"
	case isCommandConnectionTimeoutError(err):
		return "服务器连接超时，命令未下发，等待重连后补发"
	case isCommandNotSentError(err):
		return "服务器不在线，等待重连后补发"
	default:
		return "服务器暂不可达，等待重连后补发"
	}
}

// forwardDeploySkipWarning is the user-facing warning for a per-entry deploy
// that was deferred. Reply-loss must never claim the command was skipped: the
// agent may already be listening.
func forwardDeploySkipWarning(nodeName string, err error) string {
	switch {
	case isCommandReplyLostError(err):
		return fmt.Sprintf("服务器 %s 命令已发出但响应超时，实际状态待确认", nodeName)
	case isCommandConnectionTimeoutError(err):
		return fmt.Sprintf("服务器 %s 连接超时，命令未下发", nodeName)
	case isCommandNotSentError(err):
		return fmt.Sprintf("服务器 %s 不在线，已跳过下发", nodeName)
	default:
		return fmt.Sprintf("服务器 %s 不在线，已跳过下发", nodeName)
	}
}

// pruneForwardDeployStatuses drops deploy rows of entries that are no longer
// part of the forward (for example after switching tunnels).
func (h *Handler) pruneForwardDeployStatuses(forwardID int64, keepNodeIDs []int64) {
	if h == nil || h.repo == nil || forwardID <= 0 {
		return
	}
	if err := h.repo.PruneForwardDeployStatuses(forwardID, keepNodeIDs); err != nil {
		log.Printf("forward deploy status prune failed forward=%d: %v", forwardID, err)
	}
}

// attachForwardDeployStatuses adds a "deployStatus" array to each forward list
// item: one object per entry node with its last deploy outcome.
func (h *Handler) attachForwardDeployStatuses(items []map[string]interface{}) {
	if h == nil || h.repo == nil || len(items) == 0 {
		return
	}
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		if id := asInt64(item["id"], 0); id > 0 {
			ids = append(ids, id)
		}
	}
	rows, err := h.repo.ListForwardDeployStatusViews(ids)
	if err != nil {
		log.Printf("forward deploy status list failed: %v", err)
		return
	}

	grouped := make(map[int64][]map[string]interface{}, len(ids))
	for _, row := range rows {
		grouped[row.ForwardID] = append(grouped[row.ForwardID], map[string]interface{}{
			"nodeId":          row.NodeID,
			"nodeName":        row.NodeName,
			"state":           row.State,
			"lastAttemptTime": row.LastAttemptTime,
			"lastSuccessTime": row.LastSuccessTime,
			"lastError":       row.LastError,
			"pendingReason":   row.PendingReason,
			"retryCount":      row.RetryCount,
			"updatedTime":     row.UpdatedTime,
		})
	}
	for _, item := range items {
		id := asInt64(item["id"], 0)
		if statuses, ok := grouped[id]; ok {
			item["deployStatus"] = statuses
		} else {
			item["deployStatus"] = []map[string]interface{}{}
		}
	}
}

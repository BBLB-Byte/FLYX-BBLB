package repo

import (
	"errors"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-backend/internal/store/model"
)

// Deploy states stored in ForwardDeployStatus.State.
const (
	ForwardDeployStateOK      = "ok"
	ForwardDeployStateFailed  = "failed"
	ForwardDeployStatePending = "pending"
)

const forwardDeployStatusBatchSize = 500

// ForwardDeployStatusView is one deploy status row together with the entry
// node name, ready for the forward list API.
type ForwardDeployStatusView struct {
	ForwardID       int64
	NodeID          int64
	NodeName        string
	State           string
	LastAttemptTime int64
	LastSuccessTime int64
	LastError       string
	PendingReason   string
	RetryCount      int
	UpdatedTime     int64
}

func forwardDeployStatusOnConflict(updates map[string]interface{}) clause.OnConflict {
	return clause.OnConflict{
		Columns:   []clause.Column{{Name: "forward_id"}, {Name: "node_id"}},
		DoUpdates: clause.Assignments(updates),
	}
}

// RecordForwardDeploySuccess confirms an entry is in sync: it clears the
// error and the consecutive failure counter and refreshes both timestamps.
func (r *Repository) RecordForwardDeploySuccess(forwardID, nodeID int64, at int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if forwardID <= 0 || nodeID <= 0 {
		return nil
	}
	if at <= 0 {
		at = unixMilliNow()
	}
	row := model.ForwardDeployStatus{
		ForwardID:       forwardID,
		NodeID:          nodeID,
		State:           ForwardDeployStateOK,
		LastAttemptTime: at,
		LastSuccessTime: at,
		UpdatedTime:     at,
	}
	return r.db.Clauses(forwardDeployStatusOnConflict(map[string]interface{}{
		"state":             ForwardDeployStateOK,
		"last_attempt_time": at,
		"last_success_time": at,
		"last_error":        "",
		"pending_reason":    "",
		"retry_count":       0,
		"updated_time":      at,
	})).Create(&row).Error
}

// RecordForwardDeployFailure records a sync attempt that was sent but did not
// succeed. The last success time is preserved so the UI can show staleness.
func (r *Repository) RecordForwardDeployFailure(forwardID, nodeID int64, message string, at int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if forwardID <= 0 || nodeID <= 0 {
		return nil
	}
	if at <= 0 {
		at = unixMilliNow()
	}
	message = strings.TrimSpace(message)
	if message == "" {
		message = "部署失败"
	}
	row := model.ForwardDeployStatus{
		ForwardID:       forwardID,
		NodeID:          nodeID,
		State:           ForwardDeployStateFailed,
		LastAttemptTime: at,
		LastError:       message,
		RetryCount:      1,
		UpdatedTime:     at,
	}
	return r.db.Clauses(forwardDeployStatusOnConflict(map[string]interface{}{
		"state":             ForwardDeployStateFailed,
		"last_attempt_time": at,
		"last_error":        message,
		"pending_reason":    "",
		"retry_count":       gorm.Expr("retry_count + 1"),
		"updated_time":      at,
	})).Create(&row).Error
}

// RecordForwardDeployPending records that an entry could not be synced right
// now (usually because the agent is offline) and will catch up later. The
// pending reason is kept so the UI can explain what the entry is waiting for.
func (r *Repository) RecordForwardDeployPending(forwardID, nodeID int64, reason string, at int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if forwardID <= 0 || nodeID <= 0 {
		return nil
	}
	if at <= 0 {
		at = unixMilliNow()
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "等待服务器上线后补发"
	}
	row := model.ForwardDeployStatus{
		ForwardID:       forwardID,
		NodeID:          nodeID,
		State:           ForwardDeployStatePending,
		LastAttemptTime: at,
		PendingReason:   reason,
		RetryCount:      1,
		UpdatedTime:     at,
	}
	return r.db.Clauses(forwardDeployStatusOnConflict(map[string]interface{}{
		"state":             ForwardDeployStatePending,
		"last_attempt_time": at,
		"pending_reason":    reason,
		"retry_count":       gorm.Expr("retry_count + 1"),
		"updated_time":      at,
	})).Create(&row).Error
}

// ListForwardDeployStatusViews returns the deploy status of the given forwards
// (all forwards when ids is empty), joined with the entry node name.
func (r *Repository) ListForwardDeployStatusViews(forwardIDs []int64) ([]ForwardDeployStatusView, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	query := func() *gorm.DB {
		q := r.db.Table("forward_deploy_status AS d").
			Select("d.forward_id, d.node_id, COALESCE(node.name, '') AS node_name, d.state, d.last_attempt_time, d.last_success_time, d.last_error, d.pending_reason, d.retry_count, d.updated_time").
			Joins("LEFT JOIN node ON node.id = d.node_id")
		return q
	}
	if len(forwardIDs) == 0 {
		var rows []ForwardDeployStatusView
		err := query().Order("d.forward_id ASC, d.node_id ASC").Scan(&rows).Error
		return rows, err
	}

	seen := make(map[int64]struct{}, len(forwardIDs))
	ids := make([]int64, 0, len(forwardIDs))
	for _, id := range forwardIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	rows := make([]ForwardDeployStatusView, 0, len(ids))
	for start := 0; start < len(ids); start += forwardDeployStatusBatchSize {
		end := start + forwardDeployStatusBatchSize
		if end > len(ids) {
			end = len(ids)
		}
		var page []ForwardDeployStatusView
		if err := query().Where("d.forward_id IN ?", ids[start:end]).Order("d.forward_id ASC, d.node_id ASC").Scan(&page).Error; err != nil {
			return nil, err
		}
		rows = append(rows, page...)
	}
	return rows, nil
}

// PruneForwardDeployStatuses drops rows of entries that are no longer part of
// the forward (for example after switching to a tunnel with other entries).
func (r *Repository) PruneForwardDeployStatuses(forwardID int64, keepNodeIDs []int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if forwardID <= 0 {
		return nil
	}
	q := r.db.Where("forward_id = ?", forwardID)
	if len(keepNodeIDs) > 0 {
		q = q.Where("node_id NOT IN ?", keepNodeIDs)
	}
	return q.Delete(&model.ForwardDeployStatus{}).Error
}

// DeleteForwardDeployStatuses removes every status row of one forward.
func (r *Repository) DeleteForwardDeployStatuses(forwardID int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if forwardID <= 0 {
		return nil
	}
	return r.db.Where("forward_id = ?", forwardID).Delete(&model.ForwardDeployStatus{}).Error
}

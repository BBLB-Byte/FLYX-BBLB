package repo

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"go-backend/internal/store/model"

	"gorm.io/gorm/clause"
)

const (
	ForwardCleanupModeGOST     = "gost"
	ForwardCleanupModeRealm    = "realm"
	ForwardCleanupModeNftables = "nftables"
)

func forwardCleanupTaskKey(mode string, forwardID, nodeID int64, serviceNames []string) string {
	raw := fmt.Sprintf("%s:%d:%d:%s", strings.TrimSpace(mode), forwardID, nodeID, strings.Join(serviceNames, "\n"))
	sum := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("%x", sum)
}

// SaveForwardCleanupTask inserts a cleanup task or refreshes an existing one
// with the latest error and attempt count.
func (r *Repository) SaveForwardCleanupTask(task *model.ForwardCleanupTask) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if task == nil {
		return errors.New("cleanup task is required")
	}
	task.Mode = strings.TrimSpace(task.Mode)
	if task.Mode == "" {
		return errors.New("cleanup mode is required")
	}
	names := splitForwardCleanupServiceNames(task.ServiceNames)
	task.ServiceNames = strings.Join(names, "\n")
	task.TaskKey = forwardCleanupTaskKey(task.Mode, task.ForwardID, task.NodeID, names)
	now := unixMilliNow()
	if task.CreatedTime == 0 {
		task.CreatedTime = now
	}
	task.UpdatedTime = now
	return r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "task_key"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"last_error":   task.LastError,
			"attempts":     task.Attempts,
			"updated_time": task.UpdatedTime,
		}),
	}).Create(task).Error
}

func (r *Repository) ListForwardCleanupTasks() ([]model.ForwardCleanupTask, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var rows []model.ForwardCleanupTask
	err := r.db.Order("created_time ASC, task_key ASC").Find(&rows).Error
	return rows, err
}

func (r *Repository) ListForwardCleanupTasksByNode(nodeID int64) ([]model.ForwardCleanupTask, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	if nodeID <= 0 {
		return nil, nil
	}
	var rows []model.ForwardCleanupTask
	err := r.db.Where("node_id = ?", nodeID).Order("created_time ASC, task_key ASC").Find(&rows).Error
	return rows, err
}

func (r *Repository) DeleteForwardCleanupTask(taskKey string) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if strings.TrimSpace(taskKey) == "" {
		return nil
	}
	return r.db.Where("task_key = ?", taskKey).Delete(&model.ForwardCleanupTask{}).Error
}

func splitForwardCleanupServiceNames(raw string) []string {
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

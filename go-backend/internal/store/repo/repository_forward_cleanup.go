package repo

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"go-backend/internal/store/model"

	"gorm.io/gorm"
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
// with the latest error and attempt count. A newly queued task is due right
// away (NextRunTime defaults to now).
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
	if task.NextRunTime <= 0 {
		task.NextRunTime = now
	}
	return r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "task_key"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"last_error":    task.LastError,
			"attempts":      task.Attempts,
			"next_run_time": task.NextRunTime,
			"updated_time":  task.UpdatedTime,
		}),
	}).Create(task).Error
}

func (r *Repository) GetForwardCleanupTask(taskKey string) (*model.ForwardCleanupTask, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	if strings.TrimSpace(taskKey) == "" {
		return nil, nil
	}
	var task model.ForwardCleanupTask
	err := r.db.Where("task_key = ?", taskKey).First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

func (r *Repository) ListForwardCleanupTasks() ([]model.ForwardCleanupTask, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var rows []model.ForwardCleanupTask
	err := r.db.Order("created_time ASC, task_key ASC").Find(&rows).Error
	return rows, err
}

// ListDueForwardCleanupTasks returns the tasks whose NextRunTime has passed,
// oldest due first, capped at limit so a slow task cannot starve the rest.
func (r *Repository) ListDueForwardCleanupTasks(now int64, limit int) ([]model.ForwardCleanupTask, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	if limit <= 0 {
		limit = 20
	}
	var rows []model.ForwardCleanupTask
	err := r.db.
		Where("next_run_time <= ? OR next_run_time = 0", now).
		Order("next_run_time ASC, created_time ASC, task_key ASC").
		Limit(limit).
		Find(&rows).Error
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

// UpdateForwardCleanupTaskFailure records a failed attempt without ever
// re-inserting the task: a task that was completed (deleted) or dropped while
// this attempt was running must stay gone. It reports whether the row existed.
func (r *Repository) UpdateForwardCleanupTaskFailure(taskKey string, attempts int, lastError string, nextRunTime int64, updatedTime int64) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("repository not initialized")
	}
	if strings.TrimSpace(taskKey) == "" {
		return false, nil
	}
	res := r.db.Model(&model.ForwardCleanupTask{}).
		Where("task_key = ?", taskKey).
		Updates(map[string]interface{}{
			"attempts":      attempts,
			"last_error":    lastError,
			"next_run_time": nextRunTime,
			"updated_time":  updatedTime,
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// MakeForwardCleanupTasksDue clears the backoff so the next (or immediate)
// retry picks the tasks up again. An empty taskKey resets every task.
func (r *Repository) MakeForwardCleanupTasksDue(taskKey string, now int64) (int64, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("repository not initialized")
	}
	query := r.db.Model(&model.ForwardCleanupTask{})
	if key := strings.TrimSpace(taskKey); key != "" {
		query = query.Where("task_key = ?", key)
	} else {
		// Keep an explicit predicate instead of bypassing GORM's global-update
		// guard: task_key is the primary key, so this selects exactly every
		// real cleanup task while still allowing an intentional retry-all.
		query = query.Where("task_key <> ''")
	}
	res := query.Updates(map[string]interface{}{
		"next_run_time": now,
		"updated_time":  now,
	})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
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

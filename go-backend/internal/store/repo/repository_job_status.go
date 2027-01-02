package repo

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-backend/internal/store/model"
)

// RecordJobRun stores the outcome of one periodic background job iteration.
// A successful run resets the consecutive failure counter; a failed run keeps
// the last success time so staleness is visible.
func (r *Repository) RecordJobRun(name string, at int64, duration time.Duration, runErr error) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	if at <= 0 {
		at = unixMilliNow()
	}
	durationMs := duration.Milliseconds()
	if durationMs < 0 {
		durationMs = 0
	}

	if runErr == nil {
		row := model.JobStatus{
			Name:            name,
			LastRunTime:     at,
			LastSuccessTime: at,
			LastDurationMs:  durationMs,
			UpdatedTime:     at,
		}
		return r.db.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "name"}},
			DoUpdates: clause.Assignments(map[string]interface{}{
				"last_run_time":        at,
				"last_success_time":    at,
				"last_duration_ms":     durationMs,
				"consecutive_failures": 0,
				"last_error":           "",
				"updated_time":         at,
			}),
		}).Create(&row).Error
	}

	message := strings.TrimSpace(runErr.Error())
	if message == "" {
		message = "后台任务失败"
	}
	row := model.JobStatus{
		Name:                name,
		LastRunTime:         at,
		LastDurationMs:      durationMs,
		ConsecutiveFailures: 1,
		LastError:           message,
		UpdatedTime:         at,
	}
	return r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "name"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"last_run_time":        at,
			"last_duration_ms":     durationMs,
			"consecutive_failures": gorm.Expr("consecutive_failures + 1"),
			"last_error":           message,
			"updated_time":         at,
		}),
	}).Create(&row).Error
}

// ListJobStatuses returns every recorded background job, ordered by name.
func (r *Repository) ListJobStatuses() ([]model.JobStatus, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var rows []model.JobStatus
	err := r.db.Order("name ASC").Find(&rows).Error
	return rows, err
}

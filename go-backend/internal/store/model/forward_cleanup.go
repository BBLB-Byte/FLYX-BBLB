package model

// ForwardCleanupTask remembers runtime cleanup that must be retried after a
// failed forward creation rollback. The forward row is already gone, so the
// task stores the exact runtime identifiers that must be removed.
type ForwardCleanupTask struct {
	TaskKey      string `gorm:"column:task_key;primaryKey;size:64"`
	ForwardID    int64  `gorm:"column:forward_id;not null;index"`
	NodeID       int64  `gorm:"column:node_id;not null;index"`
	Mode         string `gorm:"column:mode;size:32;not null"`
	ServiceNames string `gorm:"column:service_names;type:text;not null"`
	LastError    string `gorm:"column:last_error;type:text;not null"`
	Attempts     int    `gorm:"column:attempts;not null;default:0"`
	// NextRunTime is when the background loop may try this task again. Failed
	// attempts push it out (exponential backoff); a reconnect or a manual
	// retry runs the task early regardless of the time.
	NextRunTime int64 `gorm:"column:next_run_time;not null;default:0"`
	CreatedTime int64 `gorm:"column:created_time;not null"`
	UpdatedTime int64 `gorm:"column:updated_time;not null"`
}

func (ForwardCleanupTask) TableName() string { return "forward_cleanup_task" }

package model

// JobStatus is the most recent outcome of one periodic background job
// (forward cleanup retries, traffic guards, reach probes, …). The admin
// settings page reads it to show whether background work is healthy.
type JobStatus struct {
	Name                string `gorm:"column:name;type:varchar(64);primaryKey"`
	LastRunTime         int64  `gorm:"column:last_run_time;not null;default:0"`
	LastSuccessTime     int64  `gorm:"column:last_success_time;not null;default:0"`
	LastDurationMs      int64  `gorm:"column:last_duration_ms;not null;default:0"`
	ConsecutiveFailures int    `gorm:"column:consecutive_failures;not null;default:0"`
	LastError           string `gorm:"column:last_error;type:text;not null"`
	UpdatedTime         int64  `gorm:"column:updated_time;not null;default:0"`
}

func (JobStatus) TableName() string { return "job_status" }

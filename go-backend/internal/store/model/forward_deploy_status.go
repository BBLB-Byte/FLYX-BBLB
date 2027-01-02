package model

// ForwardDeployStatus is the most recent deployment outcome of one forward
// rule on one entry node ("入口"). There is at most one row per
// (forward_id, node_id) pair; it is written by the control plane whenever a
// sync attempt finishes, fails or is deferred because the entry is offline.
type ForwardDeployStatus struct {
	ID        int64  `gorm:"column:id;primaryKey;autoIncrement"`
	ForwardID int64  `gorm:"column:forward_id;not null;uniqueIndex:idx_forward_deploy_status_forward_node;index"`
	NodeID    int64  `gorm:"column:node_id;not null;uniqueIndex:idx_forward_deploy_status_forward_node;index"`
	State     string `gorm:"column:state;type:varchar(16);not null"`
	// LastAttemptTime is when the control plane last talked to the entry.
	LastAttemptTime int64 `gorm:"column:last_attempt_time;not null;default:0"`
	// LastSuccessTime is when the entry was last confirmed in sync. It is kept
	// across failures so the UI can show how stale a pending entry is.
	LastSuccessTime int64  `gorm:"column:last_success_time;not null;default:0"`
	LastError       string `gorm:"column:last_error;type:text;not null"`
	// PendingReason explains why the entry has not been synced yet (offline,
	// reply lost, …). It is empty for confirmed and failed states.
	PendingReason string `gorm:"column:pending_reason;type:text;not null"`
	// RetryCount is how many consecutive attempts since the last success did
	// not confirm the entry. A success resets it to zero.
	RetryCount  int   `gorm:"column:retry_count;not null;default:0"`
	UpdatedTime int64 `gorm:"column:updated_time;not null;default:0"`
}

func (ForwardDeployStatus) TableName() string { return "forward_deploy_status" }

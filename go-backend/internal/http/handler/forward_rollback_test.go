package handler

import (
	"errors"
	"strings"
	"testing"

	"go-backend/internal/store/model"
)

func TestRollbackFailedForwardCreateReconcilesNftablesAfterDeletingRow(t *testing.T) {
	fixture := setupNftablesHandler(t)
	h := fixture.handler
	manager := &fakeNftablesManager{}
	h.nftablesManager = manager
	seedNftablesSSHConfig(t, h, fixture.nodeID)
	tunnelID := seedTunnelForNftables(t, h, "rollback-nft-tunnel", fixture.nodeID)
	forward := seedForwardForNftables(t, h, tunnelID, fixture.nodeID, "203.0.113.9:8080")
	tunnel, err := h.getTunnelRecord(tunnelID)
	if err != nil || tunnel == nil {
		t.Fatalf("load tunnel: %v", err)
	}

	cause := errors.New("simulated nft apply failure")
	rollbackErr := h.rollbackFailedForwardCreate(forward, tunnel, []int64{fixture.nodeID}, true, forwardServiceSyncResult{}, cause)
	if rollbackErr == nil || !strings.Contains(rollbackErr.Error(), cause.Error()) {
		t.Fatalf("rollback error = %v, want original cause", rollbackErr)
	}

	var count int64
	if err := h.repo.DB().Model(&model.Forward{}).Where("id = ?", forward.ID).Count(&count).Error; err != nil {
		t.Fatalf("count forward: %v", err)
	}
	if count != 0 {
		t.Fatalf("forward row still exists after rollback")
	}
	if manager.reconcileCount() != 1 {
		t.Fatalf("expected one nftables reconcile after delete, got %d", manager.reconcileCount())
	}
	if len(manager.lastPlan.Rules) != 0 {
		t.Fatalf("nftables cleanup used stale DB rows: %+v", manager.lastPlan.Rules)
	}
	tasks, err := h.repo.ListForwardCleanupTasks()
	if err != nil || len(tasks) != 0 {
		t.Fatalf("unexpected cleanup tasks: %+v err=%v", tasks, err)
	}
}

func TestRollbackFailedForwardCreatePersistsAndRetriesNftablesCleanup(t *testing.T) {
	fixture := setupNftablesHandler(t)
	h := fixture.handler
	manager := &fakeNftablesManager{reconcileErr: errors.New("nft cleanup failed")}
	h.nftablesManager = manager
	seedNftablesSSHConfig(t, h, fixture.nodeID)
	tunnelID := seedTunnelForNftables(t, h, "rollback-nft-retry-tunnel", fixture.nodeID)
	forward := seedForwardForNftables(t, h, tunnelID, fixture.nodeID, "203.0.113.9:8081")
	tunnel, err := h.getTunnelRecord(tunnelID)
	if err != nil || tunnel == nil {
		t.Fatalf("load tunnel: %v", err)
	}

	rollbackErr := h.rollbackFailedForwardCreate(forward, tunnel, []int64{fixture.nodeID}, true, forwardServiceSyncResult{}, errors.New("simulated apply failure"))
	if rollbackErr == nil || !strings.Contains(rollbackErr.Error(), "已记录待重试任务") {
		t.Fatalf("expected queued cleanup notice, got %v", rollbackErr)
	}
	tasks, err := h.repo.ListForwardCleanupTasks()
	if err != nil || len(tasks) != 1 {
		t.Fatalf("expected one pending cleanup task, got %+v err=%v", tasks, err)
	}
	if tasks[0].Mode != "nftables" || !strings.Contains(tasks[0].LastError, "nft cleanup failed") {
		t.Fatalf("unexpected cleanup task: %+v", tasks[0])
	}

	manager.reconcileErr = nil
	h.retryPendingForwardCleanups()
	tasks, err = h.repo.ListForwardCleanupTasks()
	if err != nil || len(tasks) != 0 {
		t.Fatalf("cleanup task was not drained: %+v err=%v", tasks, err)
	}
	if manager.reconcileCount() < 2 {
		t.Fatalf("expected cleanup retry to reconcile nftables, calls=%d", manager.reconcileCount())
	}
}

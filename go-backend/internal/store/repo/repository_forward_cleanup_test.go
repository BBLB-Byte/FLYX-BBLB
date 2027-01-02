package repo

import (
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func seedDueTestTask(t *testing.T, r *Repository, forwardID, nextRunTime int64, attempts int) *model.ForwardCleanupTask {
	t.Helper()
	task := &model.ForwardCleanupTask{
		ForwardID:    forwardID,
		NodeID:       1,
		Mode:         ForwardCleanupModeGOST,
		ServiceNames: "service",
		LastError:    "cleanup failed",
		Attempts:     attempts,
		NextRunTime:  nextRunTime,
	}
	if err := r.SaveForwardCleanupTask(task); err != nil {
		t.Fatalf("save cleanup task %d: %v", forwardID, err)
	}
	return task
}

func TestMakeForwardCleanupTasksDueEmptyKeyResetsAllTasks(t *testing.T) {
	r, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()
	future := now + int64(time.Hour/time.Millisecond)
	first := seedDueTestTask(t, r, 1, future, 2)
	second := seedDueTestTask(t, r, 2, future+1000, 3)

	reset, err := r.MakeForwardCleanupTasksDue("", now+42)
	if err != nil {
		t.Fatalf("MakeForwardCleanupTasksDue(empty): %v", err)
	}
	if reset != 2 {
		t.Fatalf("reset count = %d, want 2", reset)
	}

	tasks, err := r.ListForwardCleanupTasks()
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("task count = %d, want 2", len(tasks))
	}
	for _, task := range tasks {
		if task.NextRunTime != now+42 || task.UpdatedTime != now+42 {
			t.Fatalf("task %s was not reset: %+v", task.TaskKey, task)
		}
	}
	byKey := map[string]model.ForwardCleanupTask{}
	for _, task := range tasks {
		byKey[task.TaskKey] = task
	}
	if got := byKey[first.TaskKey]; got.Attempts != 2 || got.LastError != "cleanup failed" {
		t.Fatalf("reset must preserve retry metadata: %+v", got)
	}
	if got := byKey[second.TaskKey]; got.Attempts != 3 || got.LastError != "cleanup failed" {
		t.Fatalf("reset must preserve second task metadata: %+v", got)
	}
}

func TestMakeForwardCleanupTasksDueSingleKeyAndNoTasks(t *testing.T) {
	r, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()
	future := now + int64(time.Hour/time.Millisecond)
	first := seedDueTestTask(t, r, 1, future, 2)
	second := seedDueTestTask(t, r, 2, future, 2)

	reset, err := r.MakeForwardCleanupTasksDue(first.TaskKey, now+10)
	if err != nil {
		t.Fatalf("MakeForwardCleanupTasksDue(single): %v", err)
	}
	if reset != 1 {
		t.Fatalf("single reset count = %d, want 1", reset)
	}
	tasks, err := r.ListForwardCleanupTasks()
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	for _, task := range tasks {
		switch task.TaskKey {
		case first.TaskKey:
			if task.NextRunTime != now+10 {
				t.Fatalf("selected task was not reset: %+v", task)
			}
		case second.TaskKey:
			if task.NextRunTime != future {
				t.Fatalf("unselected task was changed: %+v", task)
			}
		}
	}

	if err := r.DeleteForwardCleanupTask(first.TaskKey); err != nil {
		t.Fatalf("delete first task: %v", err)
	}
	if err := r.DeleteForwardCleanupTask(second.TaskKey); err != nil {
		t.Fatalf("delete second task: %v", err)
	}
	reset, err = r.MakeForwardCleanupTasksDue("", now+20)
	if err != nil {
		t.Fatalf("MakeForwardCleanupTasksDue(no tasks): %v", err)
	}
	if reset != 0 {
		t.Fatalf("empty table reset count = %d, want 0", reset)
	}
}

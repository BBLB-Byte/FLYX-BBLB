package handler

import (
	"fmt"
	"net/http"
	"time"

	"go-backend/internal/http/response"
)

// forwardCleanupTaskList returns the pending runtime cleanup tasks. They are
// admin-only diagnostics: the background loop retries them on its own with
// exponential backoff, and a reconnect runs a node's tasks early.
func (h *Handler) forwardCleanupTaskList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	_, roleID, err := userRoleFromRequest(r)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}

	if roleID != 0 {
		response.WriteJSON(w, response.ErrDefault("无权限"))
		return
	}

	tasks, err := h.repo.ListForwardCleanupTasks()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	response.WriteJSON(w, response.OK(map[string]interface{}{
		"tasks": tasks,
		"total": len(tasks),
	}))
}

// forwardCleanupTaskRetry clears the backoff of one task (or all of them when
// taskKey is empty) and runs the requested work right away. A specific key
// executes that task directly so unrelated due tasks cannot occupy a batch;
// the retry-all path walks the tasks reset by this call without the background
// loop's 20-task batch cap. Background retries keep that cap unchanged.
func (h *Handler) forwardCleanupTaskRetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	_, roleID, err := userRoleFromRequest(r)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}

	if roleID != 0 {
		response.WriteJSON(w, response.ErrDefault("无权限"))
		return
	}

	var req map[string]interface{}
	if r.Body != nil {
		_ = decodeJSON(r.Body, &req)
	}

	taskKey := asString(req["taskKey"])
	now := time.Now().UnixMilli()
	reset, err := h.repo.MakeForwardCleanupTasksDue(taskKey, now)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	processed := 0
	failed := 0
	var retryErr error
	resetTaskKeys := make(map[string]struct{})

	if taskKey != "" {
		if reset > 0 {
			task, getErr := h.repo.GetForwardCleanupTask(taskKey)
			if getErr != nil {
				retryErr = getErr
			} else if task != nil {
				outcome, runErr := h.runForwardCleanupTaskObserved(*task)
				switch {
				case runErr != nil:
					failed++
					retryErr = runErr
				case outcome == forwardCleanupTaskRunCompleted:
					processed++
				}
			}
		}
	} else {
		tasks, listErr := h.repo.ListForwardCleanupTasks()
		if listErr != nil {
			response.WriteJSON(w, response.Err(-2, listErr.Error()))
			return
		}
		for _, task := range tasks {
			resetTaskKeys[task.TaskKey] = struct{}{}
		}
		for _, task := range tasks {
			outcome, runErr := h.runForwardCleanupTaskObserved(task)
			if runErr != nil {
				failed++
				if retryErr == nil {
					retryErr = runErr
				}
				continue
			}
			if outcome == forwardCleanupTaskRunCompleted {
				processed++
			}
		}
	}

	tasks, err := h.repo.ListForwardCleanupTasks()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	incomplete := 0
	if taskKey != "" {
		for _, task := range tasks {
			if task.TaskKey == taskKey {
				incomplete = 1
				break
			}
		}
		if incomplete > 0 && retryErr == nil {
			retryErr = fmt.Errorf("清理任务 %s 正在执行或未确认完成", taskKey)
		}
	} else {
		for _, task := range tasks {
			if _, ok := resetTaskKeys[task.TaskKey]; ok {
				incomplete++
			}
		}
		if incomplete > 0 && retryErr == nil {
			retryErr = fmt.Errorf("%d 个清理任务正在执行或未确认完成", incomplete)
		}
	}

	data := map[string]interface{}{
		"reset":     reset,
		"processed": processed,
		"failed":    failed,
		"partial":   retryErr != nil,
		"tasks":     tasks,
		"total":     len(tasks),
		"remaining": len(tasks),
	}
	if retryErr != nil {
		msg := fmt.Sprintf(
			"清理任务重试未完成（成功 %d，失败 %d，剩余 %d）：%v",
			processed,
			failed,
			len(tasks),
			retryErr,
		)
		response.WriteJSON(w, response.R{
			Code: -2,
			Msg:  msg,
			TS:   time.Now().UnixMilli(),
			Data: data,
		})
		return
	}
	response.WriteJSON(w, response.OK(data))
}

package handler

import (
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
// taskKey is empty) and runs the due tasks right away.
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

	h.retryPendingForwardCleanups()

	tasks, err := h.repo.ListForwardCleanupTasks()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	response.WriteJSON(w, response.OK(map[string]interface{}{
		"reset": reset,
		"tasks": tasks,
		"total": len(tasks),
	}))
}

package handler

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestValidateForwardTargetAddresses(t *testing.T) {
	valid := []string{
		"1.1.1.1:443",
		"example.com:443",
		"[2001:db8::1]:443",
		"1.1.1.1:443,example.com:8443,[2001:db8::1]:53",
		"1.1.1.1:443\nexample.com:8443",
	}
	for _, value := range valid {
		if err := validateForwardTargetAddresses(value); err != nil {
			t.Fatalf("expected %q to be valid: %v", value, err)
		}
	}

	invalid := []string{
		"",
		"1.1.1.1",
		"999.999.999.999:443",
		"256.1.1.1:443",
		"1.2.3:443",
		"1.1.1.1:0",
		"1.1.1.1:65536",
		"2001:db8::1:443",
		"[2001:db8::1]443",
		"[not-ipv6]:443",
		"example.com:443,999.999.999.999:443",
	}
	for _, value := range invalid {
		if err := validateForwardTargetAddresses(value); err == nil {
			t.Fatalf("expected %q to be rejected", value)
		}
	}
}

func decodeForwardMutationResult(t *testing.T, res *httptest.ResponseRecorder) (int, string) {
	t.Helper()
	var payload struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return payload.Code, payload.Msg
}

func TestForwardMutationsRejectInvalidNumericIPv4(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		h, r, _, _ := newForwardCleanupTestHandler(t)
		now := time.Now().UnixMilli()
		tunnel := model.Tunnel{
			Name:         "invalid-target-create-tunnel",
			TrafficRatio: 1,
			Type:         1,
			Protocol:     "tls",
			Flow:         99999,
			CreatedTime:  now,
			UpdatedTime:  now,
			Status:       1,
		}
		if err := r.DB().Create(&tunnel).Error; err != nil {
			t.Fatalf("create tunnel: %v", err)
		}

		req := newAuthenticatedJSONRequest(t, map[string]interface{}{
			"name":       "invalid-target",
			"tunnelId":   tunnel.ID,
			"remoteAddr": "999.999.999.999:443",
		})
		res := httptest.NewRecorder()
		h.forwardCreate(res, req)

		code, msg := decodeForwardMutationResult(t, res)
		if code == 0 || !strings.Contains(msg, "目标地址格式错误") {
			t.Fatalf("unexpected create response: code=%d msg=%q", code, msg)
		}
	})

	t.Run("update", func(t *testing.T) {
		h, r, _, _ := newForwardCleanupTestHandler(t)
		forwardID := seedDeployStatusForward(t, r, 1)

		req := newAuthenticatedJSONRequest(t, map[string]interface{}{
			"id":         forwardID,
			"remoteAddr": "256.1.1.1:443",
		})
		res := httptest.NewRecorder()
		h.forwardUpdate(res, req)

		code, msg := decodeForwardMutationResult(t, res)
		if code == 0 || !strings.Contains(msg, "目标地址格式错误") {
			t.Fatalf("unexpected update response: code=%d msg=%q", code, msg)
		}
		forward, err := h.getForwardRecord(forwardID)
		if err != nil {
			t.Fatalf("load forward: %v", err)
		}
		if forward.RemoteAddr != "1.1.1.1:443" {
			t.Fatalf("invalid update changed remoteAddr to %q", forward.RemoteAddr)
		}
	})
}

package contract_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/store/repo"
)

type notifySink struct {
	mu       sync.Mutex
	telegram []map[string]interface{}
	webhook  []map[string]interface{}
	paths    []string
}

func (s *notifySink) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]interface{}
		_ = json.Unmarshal(raw, &body)
		s.mu.Lock()
		s.paths = append(s.paths, r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/bot") {
			s.telegram = append(s.telegram, body)
		} else {
			s.webhook = append(s.webhook, body)
		}
		s.mu.Unlock()
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (s *notifySink) waitWebhook(t *testing.T, n int) []map[string]interface{} {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		if len(s.webhook) >= n {
			out := append([]map[string]interface{}(nil), s.webhook...)
			s.mu.Unlock()
			return out
		}
		s.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t.Fatalf("expected %d webhook calls, got %d", n, len(s.webhook))
	return nil
}

func setConfig(t *testing.T, r *repo.Repository, name, value string) {
	t.Helper()
	if err := r.DB().Exec(`
		INSERT INTO vite_config(name, value, time) VALUES(?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET value = excluded.value, time = excluded.time`,
		name, value, time.Now().UnixMilli()).Error; err != nil {
		t.Fatal(err)
	}
}

func TestNotifyTestEndpointContract(t *testing.T) {
	secret := "contract-jwt-secret"
	router, r := setupContractRouter(t, secret)
	setConfig(t, r, "fetch_allow_local", "true")
	admin, _ := auth.GenerateToken(1, "admin_user", 0, secret)
	user, _ := auth.GenerateToken(2, "normal_user", 1, secret)
	sink := &notifySink{}
	srv := sink.server(t)

	if out := kernelContractPost(t, router, user, "/api/v1/notify/test", `{}`); out.Code == 0 {
		t.Fatalf("non-admins must be refused: %+v", out)
	}
	if out := kernelContractPost(t, router, admin, "/api/v1/notify/test", `{}`); out.Code == 0 {
		t.Fatalf("nothing configured must be an error: %+v", out)
	}

	// Unsaved form values are used as given.
	out := kernelContractPost(t, router, admin, "/api/v1/notify/test",
		`{"telegramToken":"123:abc","telegramChatId":"42","telegramApiBase":"`+srv.URL+`","webhookUrl":"`+srv.URL+`/hook"}`)
	if out.Code != 0 {
		t.Fatalf("test send: %+v", out)
	}
	if len(sink.telegram) != 1 || sink.paths[0] != "/bot123:abc/sendMessage" || sink.telegram[0]["chat_id"] != "42" ||
		!strings.Contains(sink.telegram[0]["text"].(string), "测试通知") {
		t.Fatalf("telegram call: %v %v", sink.paths, sink.telegram)
	}
	if len(sink.webhook) != 1 || sink.webhook[0]["event"] != "test" || sink.webhook[0]["title"] != "测试通知" {
		t.Fatalf("webhook call: %v", sink.webhook)
	}

	// A failing endpoint reports why without leaking the bot token.
	out = kernelContractPost(t, router, admin, "/api/v1/notify/test",
		`{"telegramToken":"123:secret-token","telegramChatId":"42","telegramApiBase":"http://127.0.0.1:1"}`)
	if out.Code == 0 || !strings.Contains(out.Msg, "Telegram") || strings.Contains(out.Msg, "secret-token") {
		t.Fatalf("failure message: %+v", out)
	}

	// Credentials stay hidden from non-admins and out of backups.
	for _, key := range []string{"notify_telegram_bot_token", "notify_webhook_url"} {
		if !repo.IsSensitiveConfigKey(key) {
			t.Fatalf("%s must be sensitive", key)
		}
	}
}

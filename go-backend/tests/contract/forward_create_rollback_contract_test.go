package contract_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/response"
)

type rollbackCommandRecorder struct {
	mu          sync.Mutex
	updates     []string
	deletes     []string
	deleteCalls int
	failUpdate  bool
	failDelete  bool
	failKernel  bool
	kernelCalls []json.RawMessage
}

func (r *rollbackCommandRecorder) handler(cmdType string, data json.RawMessage) (bool, string) {
	cmd := strings.ToLower(strings.TrimSpace(cmdType))
	names := rollbackServiceNames(data)
	r.mu.Lock()
	defer r.mu.Unlock()
	switch cmd {
	case "updateservice", "addservice":
		r.updates = append(r.updates, names...)
		if r.failUpdate {
			return true, "模拟服务下发失败"
		}
	case "deleteservice":
		r.deleteCalls++
		r.deletes = append(r.deletes, names...)
		if r.failDelete {
			return true, "temporary cleanup failure"
		}
	case "kernelapply":
		r.kernelCalls = append(r.kernelCalls, append(json.RawMessage(nil), data...))
		if r.failKernel {
			return true, "模拟 realm 下发失败"
		}
	}
	return false, ""
}

func (r *rollbackCommandRecorder) setFailDelete(v bool) {
	r.mu.Lock()
	r.failDelete = v
	r.mu.Unlock()
}

func (r *rollbackCommandRecorder) updateNames() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.updates...)
}

func (r *rollbackCommandRecorder) deleteNames() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.deletes...)
}

func (r *rollbackCommandRecorder) deleteCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.deleteCalls
}

func (r *rollbackCommandRecorder) kernelSnapshots() []json.RawMessage {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]json.RawMessage, len(r.kernelCalls))
	for i := range r.kernelCalls {
		out[i] = append(json.RawMessage(nil), r.kernelCalls[i]...)
	}
	return out
}

func rollbackServiceNames(data json.RawMessage) []string {
	var list []map[string]interface{}
	if err := json.Unmarshal(data, &list); err == nil {
		names := make([]string, 0, len(list))
		for _, item := range list {
			if name, _ := item["name"].(string); strings.TrimSpace(name) != "" {
				names = append(names, strings.TrimSpace(name))
			}
		}
		return names
	}
	var payload struct {
		Services []string `json:"services"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil
	}
	return payload.Services
}

func sortedStringsUnique(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func waitRollbackCondition(t *testing.T, description string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		if fn() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func decodeForwardCreateResponse(t *testing.T, body []byte) response.R {
	t.Helper()
	var out response.R
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode forward create response %q: %v", string(body), err)
	}
	return out
}

func TestForwardCreateRollsBackAppliedEntryWhenAnotherEntryFailsContract(t *testing.T) {
	secret := "contract-jwt-secret"
	router, r := setupContractRouter(t, secret)
	server := httptest.NewServer(router)
	defer server.Close()

	adminToken, err := auth.GenerateToken(1, "admin_user", 0, secret)
	if err != nil {
		t.Fatalf("generate admin token: %v", err)
	}

	now := time.Now().UnixMilli()
	if err := r.DB().Exec(`
		INSERT INTO tunnel(name, traffic_ratio, type, protocol, flow, created_time, updated_time, status, in_ip, inx)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, "rollback-multi-entry-tunnel", 1.0, 2, "tls", 99999, now, now, 1, nil, 0).Error; err != nil {
		t.Fatalf("insert tunnel: %v", err)
	}
	tunnelID := mustLastInsertID(t, r, "rollback-multi-entry-tunnel")

	insertNode := func(name, nodeSecret, ip string, inx int) int64 {
		if err := r.DB().Exec(`
			INSERT INTO node(name, secret, server_ip, server_ip_v4, server_ip_v6, port, interface_name, version, http, tls, socks, created_time, updated_time, status, tcp_listen_addr, udp_listen_addr, inx)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, name, nodeSecret, ip, ip, "", "55000-55010", "", "v1", 1, 1, 1, now, now, 0, "[::]", "[::]", inx).Error; err != nil {
			t.Fatalf("insert node %s: %v", name, err)
		}
		return mustLastInsertID(t, r, name)
	}

	entryA := insertNode("rollback-entry-a", "rollback-entry-a-secret", "10.60.0.1", 0)
	entryB := insertNode("rollback-entry-b", "rollback-entry-b-secret", "10.60.0.2", 1)
	if err := r.DB().Exec(`
		INSERT INTO chain_tunnel(tunnel_id, chain_type, node_id, port, strategy, inx, protocol)
		VALUES(?, 1, ?, 55001, 'round', 0, 'tls'), (?, 1, ?, 55001, 'round', 1, 'tls')
	`, tunnelID, entryA, tunnelID, entryB).Error; err != nil {
		t.Fatalf("insert chain_tunnel: %v", err)
	}

	recA := &rollbackCommandRecorder{}
	recB := &rollbackCommandRecorder{failUpdate: true}
	stopA := startMockNodeSessionWithCommandRecorder(t, server.URL, "rollback-entry-a-secret", recA.handler)
	defer stopA()
	stopB := startMockNodeSessionWithCommandRecorder(t, server.URL, "rollback-entry-b-secret", recB.handler)
	defer stopB()
	waitNodeStatus(t, r, entryA, 1)
	waitNodeStatus(t, r, entryB, 1)

	payload := map[string]interface{}{
		"name":       "rollback-multi-entry-forward",
		"tunnelId":   tunnelID,
		"inPort":     55001,
		"remoteAddr": "1.1.1.1:443",
		"strategy":   "fifo",
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/forward/create", bytes.NewReader(body))
	req.Header.Set("Authorization", adminToken)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	out := decodeForwardCreateResponse(t, res.Body.Bytes())
	if out.Code == 0 {
		t.Fatalf("expected create failure, got code=0")
	}
	if !strings.Contains(out.Msg, "模拟服务下发失败") {
		t.Fatalf("expected node failure in message, got %q", out.Msg)
	}

	if count := mustQueryInt(t, r, `SELECT COUNT(1) FROM forward WHERE name = ?`, "rollback-multi-entry-forward"); count != 0 {
		t.Fatalf("expected forward row rolled back, got %d", count)
	}
	if count := mustQueryInt(t, r, `SELECT COUNT(1) FROM forward_cleanup_task`); count != 0 {
		t.Fatalf("expected no pending cleanup task after successful rollback, got %d", count)
	}

	updateNames := sortedStringsUnique(recA.updateNames())
	deleteNames := sortedStringsUnique(recA.deleteNames())
	if len(updateNames) == 0 {
		t.Fatalf("expected first entry to receive UpdateService")
	}
	if strings.Join(updateNames, ",") != strings.Join(deleteNames, ",") {
		t.Fatalf("cleanup names mismatch: updated=%v deleted=%v", updateNames, deleteNames)
	}
	if recB.deleteCount() != 0 {
		t.Fatalf("expected failed entry not to receive cleanup, got %d calls", recB.deleteCount())
	}
}

func TestForwardCreateCleanupFailureIsPersistedAndRetriedOnReconnectContract(t *testing.T) {
	secret := "contract-jwt-secret"
	router, r := setupContractRouter(t, secret)
	server := httptest.NewServer(router)
	defer server.Close()

	adminToken, err := auth.GenerateToken(1, "admin_user", 0, secret)
	if err != nil {
		t.Fatalf("generate admin token: %v", err)
	}
	now := time.Now().UnixMilli()
	if err := r.DB().Exec(`
		INSERT INTO tunnel(name, traffic_ratio, type, protocol, flow, created_time, updated_time, status, in_ip, inx)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, "rollback-retry-tunnel", 1.0, 2, "tls", 99999, now, now, 1, nil, 0).Error; err != nil {
		t.Fatalf("insert tunnel: %v", err)
	}
	tunnelID := mustLastInsertID(t, r, "rollback-retry-tunnel")
	insertNode := func(name, nodeSecret, ip string, inx int) int64 {
		if err := r.DB().Exec(`
			INSERT INTO node(name, secret, server_ip, server_ip_v4, server_ip_v6, port, interface_name, version, http, tls, socks, created_time, updated_time, status, tcp_listen_addr, udp_listen_addr, inx)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, name, nodeSecret, ip, ip, "", "55100-55110", "", "v1", 1, 1, 1, now, now, 0, "[::]", "[::]", inx).Error; err != nil {
			t.Fatalf("insert node %s: %v", name, err)
		}
		return mustLastInsertID(t, r, name)
	}
	entryA := insertNode("rollback-retry-a", "rollback-retry-a-secret", "10.61.0.1", 0)
	entryB := insertNode("rollback-retry-b", "rollback-retry-b-secret", "10.61.0.2", 1)
	if err := r.DB().Exec(`
		INSERT INTO chain_tunnel(tunnel_id, chain_type, node_id, port, strategy, inx, protocol)
		VALUES(?, 1, ?, 55101, 'round', 0, 'tls'), (?, 1, ?, 55101, 'round', 1, 'tls')
	`, tunnelID, entryA, tunnelID, entryB).Error; err != nil {
		t.Fatalf("insert chain_tunnel: %v", err)
	}

	recA := &rollbackCommandRecorder{failDelete: true}
	recB := &rollbackCommandRecorder{failUpdate: true}
	stopA := startMockNodeSessionWithCommandRecorder(t, server.URL, "rollback-retry-a-secret", recA.handler)
	defer stopA()
	stopB := startMockNodeSessionWithCommandRecorder(t, server.URL, "rollback-retry-b-secret", recB.handler)
	defer stopB()
	waitNodeStatus(t, r, entryA, 1)
	waitNodeStatus(t, r, entryB, 1)

	body, _ := json.Marshal(map[string]interface{}{
		"name":       "rollback-retry-forward",
		"tunnelId":   tunnelID,
		"inPort":     55101,
		"remoteAddr": "1.1.1.1:443",
		"strategy":   "fifo",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/forward/create", bytes.NewReader(body))
	req.Header.Set("Authorization", adminToken)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	out := decodeForwardCreateResponse(t, res.Body.Bytes())
	if out.Code == 0 {
		t.Fatalf("expected create failure, got code=0")
	}
	if !strings.Contains(out.Msg, "已记录待重试任务") {
		t.Fatalf("expected retry notice in response, got %q", out.Msg)
	}
	if count := mustQueryInt(t, r, `SELECT COUNT(1) FROM forward WHERE name = ?`, "rollback-retry-forward"); count != 0 {
		t.Fatalf("expected forward row removed, got %d", count)
	}
	var pending struct {
		NodeID       int64
		Mode         string
		ServiceNames string
	}
	if err := r.DB().Raw(`SELECT node_id, mode, service_names FROM forward_cleanup_task LIMIT 1`).Scan(&pending).Error; err != nil {
		t.Fatalf("expected pending cleanup task: %v", err)
	}
	if pending.NodeID != entryA || pending.Mode != "gost" || !strings.Contains(pending.ServiceNames, "_tcp") {
		t.Fatalf("unexpected pending cleanup task: %+v", pending)
	}

	// Reconnect the first entry with cleanup now succeeding. The reconnect
	// hook must drain the persisted task before the cooldown path returns.
	stopA()
	waitNodeStatus(t, r, entryA, 0)
	recA2 := &rollbackCommandRecorder{}
	stopA2 := startMockNodeSessionWithCommandRecorder(t, server.URL, "rollback-retry-a-secret", recA2.handler)
	defer stopA2()
	waitNodeStatus(t, r, entryA, 1)
	waitRollbackCondition(t, "forward cleanup task to drain", func() bool {
		return mustQueryInt(t, r, `SELECT COUNT(1) FROM forward_cleanup_task`) == 0
	})
	if len(recA2.deleteNames()) == 0 {
		t.Fatalf("expected reconnect cleanup to issue DeleteService")
	}
}

func TestForwardCreateRealmRollbackRerendersAppliedEntryAndQueuesFailedEntryContract(t *testing.T) {
	secret := "contract-jwt-secret"
	router, r := setupContractRouter(t, secret)
	server := httptest.NewServer(router)
	defer server.Close()

	adminToken, err := auth.GenerateToken(1, "admin_user", 0, secret)
	if err != nil {
		t.Fatalf("generate admin token: %v", err)
	}
	now := time.Now().UnixMilli()
	if err := r.DB().Exec(`
		INSERT INTO tunnel(name, traffic_ratio, type, protocol, flow, created_time, updated_time, status, in_ip, inx, engine)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, "rollback-realm-tunnel", 1.0, 1, "tls", 2, now, now, 1, nil, 0, "realm").Error; err != nil {
		t.Fatalf("insert realm tunnel: %v", err)
	}
	tunnelID := mustLastInsertID(t, r, "rollback-realm-tunnel")
	insertNode := func(name, nodeSecret, ip string, inx int) int64 {
		if err := r.DB().Exec(`
			INSERT INTO node(name, secret, server_ip, server_ip_v4, server_ip_v6, port, interface_name, version, http, tls, socks, created_time, updated_time, status, tcp_listen_addr, udp_listen_addr, inx)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, name, nodeSecret, ip, ip, "", "55200-55210", "", "v1", 1, 1, 1, now, now, 0, "[::]", "[::]", inx).Error; err != nil {
			t.Fatalf("insert node %s: %v", name, err)
		}
		return mustLastInsertID(t, r, name)
	}
	entryA := insertNode("rollback-realm-a", "rollback-realm-a-secret", "10.62.0.1", 0)
	entryB := insertNode("rollback-realm-b", "rollback-realm-b-secret", "10.62.0.2", 1)
	if err := r.DB().Exec(`
		INSERT INTO chain_tunnel(tunnel_id, chain_type, node_id, port, strategy, inx, protocol)
		VALUES(?, 1, ?, 55201, 'round', 0, 'tls'), (?, 1, ?, 55201, 'round', 1, 'tls')
	`, tunnelID, entryA, tunnelID, entryB).Error; err != nil {
		t.Fatalf("insert chain_tunnel: %v", err)
	}

	recA := &rollbackCommandRecorder{}
	recB := &rollbackCommandRecorder{failKernel: true}
	stopA := startMockNodeSessionWithCommandRecorder(t, server.URL, "rollback-realm-a-secret", recA.handler)
	defer stopA()
	stopB := startMockNodeSessionWithCommandRecorder(t, server.URL, "rollback-realm-b-secret", recB.handler)
	defer stopB()
	waitNodeStatus(t, r, entryA, 1)
	waitNodeStatus(t, r, entryB, 1)

	body, _ := json.Marshal(map[string]interface{}{
		"name":       "rollback-realm-forward",
		"tunnelId":   tunnelID,
		"inPort":     55201,
		"remoteAddr": "1.1.1.1:443",
		"strategy":   "fifo",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/forward/create", bytes.NewReader(body))
	req.Header.Set("Authorization", adminToken)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	out := decodeForwardCreateResponse(t, res.Body.Bytes())
	if out.Code == 0 {
		t.Fatalf("expected realm create failure, got code=0")
	}
	if !strings.Contains(out.Msg, "模拟 realm 下发失败") {
		t.Fatalf("expected realm failure in message, got %q", out.Msg)
	}
	if count := mustQueryInt(t, r, `SELECT COUNT(1) FROM forward WHERE name = ?`, "rollback-realm-forward"); count != 0 {
		t.Fatalf("expected realm forward row rolled back, got %d", count)
	}

	snapshots := recA.kernelSnapshots()
	if len(snapshots) < 2 {
		t.Fatalf("expected applied realm entry to be rerendered on rollback, got %d KernelApply calls", len(snapshots))
	}
	var finalPayload map[string]interface{}
	if err := json.Unmarshal(snapshots[len(snapshots)-1], &finalPayload); err != nil {
		t.Fatalf("decode final realm payload: %v", err)
	}
	ports, _ := finalPayload["ports"].([]interface{})
	if len(ports) != 0 {
		t.Fatalf("expected rollback rerender without forward rules, got ports=%v", ports)
	}
	if enabled, _ := finalPayload["enabled"].(bool); enabled {
		t.Fatalf("expected empty realm config to be disabled, got %v", finalPayload["enabled"])
	}
	var pending struct {
		NodeID int64
		Mode   string
	}
	if err := r.DB().Raw(`SELECT node_id, mode FROM forward_cleanup_task LIMIT 1`).Scan(&pending).Error; err != nil {
		t.Fatalf("expected realm cleanup task for failed entry: %v", err)
	}
	if pending.NodeID != entryB || pending.Mode != "realm" {
		t.Fatalf("unexpected realm cleanup task: %+v", pending)
	}
}

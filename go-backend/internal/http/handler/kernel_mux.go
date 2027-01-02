package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"math/rand"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-backend/internal/kernel"
	"go-backend/internal/store/model"
)

const (
	defaultPortMuxPort   = 443
	defaultPortMuxListen = "::"
	muxLoopbackMinPort   = 40000
	muxLoopbackMaxPort   = 59999
)

var nodeMuxApplyLocks sync.Map

func lockNodeMuxApply(nodeID int64) func() {
	v, _ := nodeMuxApplyLocks.LoadOrStore(nodeID, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

type muxExternalRule struct {
	SNI           string `json:"sni"`
	Target        string `json:"target"`
	ProxyProtocol bool   `json:"proxyProtocol,omitempty"`
	Remark        string `json:"remark,omitempty"`
}

type muxInboundBinding struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	KernelType string `json:"kernelType"`
	Protocol   string `json:"protocol"`
	SNI        string `json:"sni"`
	MuxPort    int    `json:"muxPort"`
	Enabled    bool   `json:"enabled"`
}

type nodePortMuxView struct {
	NodeID         int64               `json:"nodeId"`
	Enabled        bool                `json:"enabled"`
	Listen         string              `json:"listen"`
	Port           int                 `json:"port"`
	Rules          []muxExternalRule   `json:"rules"`
	FallbackTarget string              `json:"fallbackTarget"`
	FallbackProxy  bool                `json:"fallbackProxy"`
	Status         string              `json:"status"`
	LastError      string              `json:"lastError"`
	Synced         bool                `json:"synced"`
	UpdatedTime    int64               `json:"updatedTime"`
	Inbounds       []muxInboundBinding `json:"inbounds"`
}

type agentMuxState struct {
	Enabled    bool   `json:"enabled"`
	Running    bool   `json:"running"`
	Listen     string `json:"listen"`
	Port       int    `json:"port"`
	ConfigHash string `json:"configHash"`
	Error      string `json:"error,omitempty"`
	RouteCount int    `json:"routeCount"`
}

func normalizeMuxSNI(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.TrimSuffix(s, ".")
}

func parseMuxRulesJSON(raw string) []muxExternalRule {
	if strings.TrimSpace(raw) == "" {
		return []muxExternalRule{}
	}
	var rules []muxExternalRule
	if err := json.Unmarshal([]byte(raw), &rules); err != nil || rules == nil {
		return []muxExternalRule{}
	}
	return rules
}

func networkHasTCP(netSpec string) bool {
	return strings.Contains(netSpec, "tcp")
}

// inboundMuxSNI returns the normalized SNI used to route a TCP inbound behind
// NodePortMux, or "" if the inbound has no TLS-ClientHello SNI layer.
func inboundMuxSNI(in kernel.Inbound) string {
	switch in.Security.Type {
	case kernel.SecurityTLS, kernel.SecurityReality, kernel.SecurityShadowTLS:
		return normalizeMuxSNI(in.Security.SNI)
	default:
		return ""
	}
}

func inboundEligibleForMux(in kernel.Inbound, kernelType string, mux *model.NodePortMux) bool {
	return mux != nil && mux.Enabled == 1 && in.Port == mux.Port && networkHasTCP(in.NetworkOn(kernelType))
}

func effectiveSharePort(row *model.NodeInbound) int {
	if row == nil {
		return 0
	}
	if row.SharePort > 0 {
		return row.SharePort
	}
	return row.Port
}

func (h *Handler) pickFreeMuxPort(nodeID, excludeInboundID int64, extraForbidden ...int) (int, error) {
	used := make(map[int]bool)
	for _, p := range extraForbidden {
		if p > 0 {
			used[p] = true
		}
	}
	if mux, err := h.repo.GetNodePortMux(nodeID); err == nil && mux != nil && mux.Enabled == 1 && mux.Port > 0 {
		used[mux.Port] = true
	}
	if rows, err := h.repo.ListNodeInboundsByNode(nodeID); err == nil {
		for _, row := range rows {
			if row.ID == excludeInboundID {
				continue
			}
			if row.Port > 0 {
				used[row.Port] = true
			}
			if row.MuxPort > 0 {
				used[row.MuxPort] = true
			}
			if in, err := inboundFromModel(row); err == nil {
				if in.Settings.BackendPort > 0 {
					used[in.Settings.BackendPort] = true
				}
			}
		}
	}

	span := muxLoopbackMaxPort - muxLoopbackMinPort + 1
	for i := 0; i < 128; i++ {
		port := muxLoopbackMinPort + rand.Intn(span)
		if used[port] {
			continue
		}
		occ, err := h.repo.NodeForwardOrTunnelPortRangeOccupant(nodeID, port, port)
		if err != nil {
			return 0, err
		}
		if occ == "" {
			return port, nil
		}
	}
	return 0, errors.New("未找到可用的复用内部端口")
}

type agentMuxRoutePayload struct {
	SNI           string   `json:"sni"`
	Target        string   `json:"target"`
	ProxyProtocol bool     `json:"proxyProtocol,omitempty"`
	Allow         []string `json:"allow"`
}

// buildNodePortMuxPayload constructs the KernelMuxApply payload and hash for a node.
func (h *Handler) buildNodePortMuxPayload(nodeID int64) (map[string]interface{}, string, bool, error) {
	mux, err := h.repo.GetNodePortMux(nodeID)
	if err != nil {
		return nil, "", false, err
	}
	if mux == nil || mux.Enabled != 1 {
		payload := map[string]interface{}{
			"enabled": false,
			"listen":  defaultPortMuxListen,
			"port":    defaultPortMuxPort,
			"routes":  []agentMuxRoutePayload{},
		}
		hash := hashMuxPayload(payload)
		payload["hash"] = hash
		return payload, hash, false, nil
	}

	kernels, err := h.repo.ListNodeKernels(nodeID)
	if err != nil {
		return nil, "", true, err
	}
	kernelByID := make(map[int64]model.NodeKernel, len(kernels))
	for _, k := range kernels {
		kernelByID[k.ID] = k
	}

	inbounds, err := h.repo.ListNodeInboundsByNode(nodeID)
	if err != nil {
		return nil, "", true, err
	}

	routes := make([]agentMuxRoutePayload, 0)
	seenSNI := make(map[string]bool)
	for _, row := range inbounds {
		if row.Enabled != 1 || row.MuxPort <= 0 {
			continue
		}
		k, ok := kernelByID[row.KernelID]
		if !ok || k.Enabled != 1 {
			continue
		}
		in, err := inboundFromModel(row)
		if err != nil {
			continue
		}
		if !inboundEligibleForMux(in, k.KernelType, mux) {
			continue
		}
		sni := inboundMuxSNI(in)
		if sni == "" || seenSNI[sni] {
			continue
		}
		seenSNI[sni] = true
		r := agentMuxRoutePayload{
			SNI:    sni,
			Target: net.JoinHostPort("127.0.0.1", strconv.Itoa(row.MuxPort)),
		}
		if row.RelayWhitelist == 1 {
			r.Allow = h.inboundAllowList(row)
		}
		routes = append(routes, r)
	}

	for _, ext := range parseMuxRulesJSON(mux.Rules) {
		sni := normalizeMuxSNI(ext.SNI)
		if sni == "" || seenSNI[sni] {
			continue
		}
		seenSNI[sni] = true
		routes = append(routes, agentMuxRoutePayload{
			SNI:           sni,
			Target:        strings.TrimSpace(ext.Target),
			ProxyProtocol: ext.ProxyProtocol,
		})
	}

	sort.Slice(routes, func(i, j int) bool { return routes[i].SNI < routes[j].SNI })

	listen := firstNonEmpty(strings.TrimSpace(mux.Listen), defaultPortMuxListen)
	port := mux.Port
	if port <= 0 {
		port = defaultPortMuxPort
	}
	payload := map[string]interface{}{
		"enabled":        true,
		"listen":         listen,
		"port":           port,
		"routes":         routes,
		"fallbackTarget": strings.TrimSpace(mux.FallbackTarget),
		"fallbackProxy":  mux.FallbackProxy == 1,
	}
	hash := hashMuxPayload(payload)
	payload["hash"] = hash
	return payload, hash, true, nil
}

func hashMuxPayload(payload map[string]interface{}) string {
	b, _ := json.Marshal(payload)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func muxStateStatus(st agentMuxState, enabled bool) string {
	switch {
	case !enabled:
		return kernelStatusStopped
	case st.Running:
		return kernelStatusRunning
	case st.Error != "":
		return kernelStatusError
	default:
		return kernelStatusStopped
	}
}

func friendlyMuxCommandError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "未知命令类型") && strings.Contains(err.Error(), "KernelMuxApply") {
		return errors.New("节点 Agent 版本过旧，暂不支持 443 端口复用，请先在服务器管理页升级节点")
	}
	return err
}

func (h *Handler) applyNodePortMux(nodeID int64) error {
	unlock := lockNodeMuxApply(nodeID)
	defer unlock()

	payload, hash, enabled, err := h.buildNodePortMuxPayload(nodeID)
	now := time.Now().UnixMilli()
	if err != nil {
		_ = h.repo.UpdateNodePortMuxFields(nodeID, map[string]interface{}{
			"status": kernelStatusError, "last_error": err.Error(), "updated_time": now,
		})
		return err
	}
	_ = h.repo.UpdateNodePortMuxFields(nodeID, map[string]interface{}{
		"config_hash": hash, "updated_time": now,
	})

	res, err := h.sendNodeCommandWithTimeout(nodeID, "KernelMuxApply", payload, kernelCommandTimeout, false, false)
	now = time.Now().UnixMilli()
	if err != nil {
		err = friendlyMuxCommandError(err)
		status := kernelStatusError
		if !enabled {
			status = kernelStatusStopped
		} else if strings.Contains(err.Error(), "不在线") {
			status = kernelStatusPending
		}
		_ = h.repo.UpdateNodePortMuxFields(nodeID, map[string]interface{}{
			"status": status, "last_error": err.Error(), "updated_time": now,
		})
		return err
	}

	var st agentMuxState
	_ = remarshal(res.Data, &st)
	return h.repo.UpdateNodePortMuxFields(nodeID, map[string]interface{}{
		"applied_hash": hash,
		"status":       muxStateStatus(st, enabled),
		"last_error":   st.Error,
		"updated_time": now,
	})
}

func (h *Handler) syncNodePortMuxIfEnabled(nodeID int64) error {
	mux, err := h.repo.GetNodePortMux(nodeID)
	if err != nil || mux == nil || mux.Enabled != 1 {
		return nil
	}
	return h.applyNodePortMux(nodeID)
}

func (h *Handler) reconcilePolledNodePortMux(nodeID int64, mux *model.NodePortMux, reported *agentMuxState, now int64) {
	if mux != nil && mux.Enabled == 1 {
		if reported == nil {
			// Older agent without mux support.
			return
		}
		if reported.ConfigHash != mux.ConfigHash || !reported.Running {
			// The guard intentionally stopped this listener. Its release will
			// reapply the current mux configuration.
			if !reported.Running {
				if node, err := h.repo.GetNodeByID(nodeID); err == nil && node != nil && node.TrafficPaused {
					if mux.Status != kernelStatusStopped {
						_ = h.repo.UpdateNodePortMuxFields(nodeID, map[string]any{"status": kernelStatusStopped, "last_error": "", "updated_time": now})
					}
					return
				}
			}
			if mux.AppliedHash == mux.ConfigHash && mux.ConfigHash != "" {
				go func() {
					if err := h.applyNodePortMux(nodeID); err != nil {
						log.Printf("port mux drift re-apply failed node_id=%d err=%v", nodeID, err)
					}
				}()
			}
			return
		}
		_ = h.repo.UpdateNodePortMuxFields(nodeID, map[string]interface{}{
			"status":       muxStateStatus(*reported, true),
			"last_error":   reported.Error,
			"applied_hash": reported.ConfigHash,
			"updated_time": now,
		})
		return
	}
	// Disabled or removed on panel, but still running on agent -> stop orphan mux.
	if reported != nil && reported.Running {
		go func() {
			if _, err := h.sendNodeCommandWithTimeout(nodeID, "KernelMuxApply", map[string]interface{}{
				"enabled": false,
				"hash":    "stop-orphan",
			}, kernelCommandTimeout, false, false); err != nil {
				log.Printf("port mux orphan stop failed node_id=%d err=%v", nodeID, err)
			}
		}()
	}
}

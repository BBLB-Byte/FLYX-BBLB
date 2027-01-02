package socket

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/load"
	"github.com/shirou/gopsutil/v3/mem"
	psnet "github.com/shirou/gopsutil/v3/net"
)

var (
	lastNetMu               sync.Mutex
	lastNetBytesReceived    uint64
	lastNetBytesTransmitted uint64
	lastNetTime             int64
)

var connInfoCached ConnectionInfo
var connInfoCachedAt int64
var connInfoCachedMu sync.Mutex

// collectSystemInfo 收集系统信息
func (w *WebSocketReporter) collectSystemInfo() SystemInfo {
	networkStats := getNetworkStats()
	cpuInfo := getCPUInfo()
	memoryInfo := getMemoryInfo()
	diskInfo := getDiskInfo()
	loadInfo := getLoadInfo()
	connInfo := getConnectionInfo()
	swapUsed, swapTotal := getSwapInfo()

	now := time.Now().UnixMilli()
	var netInSpeed, netOutSpeed int64
	lastNetMu.Lock()
	if lastNetTime > 0 {
		deltaMs := now - lastNetTime
		if deltaMs > 0 {
			netInSpeed = int64(float64(networkStats.BytesRecvDelta) * 1000 / float64(deltaMs))
			netOutSpeed = int64(float64(networkStats.BytesSentDelta) * 1000 / float64(deltaMs))
		}
	}
	lastNetBytesReceived = networkStats.BytesReceived
	lastNetBytesTransmitted = networkStats.BytesTransmitted
	lastNetTime = now
	lastNetMu.Unlock()

	return SystemInfo{
		Uptime:           getUptime(),
		BytesReceived:    networkStats.BytesReceived,
		BytesTransmitted: networkStats.BytesTransmitted,
		CPUUsage:         cpuInfo.Usage,
		MemoryUsage:      memoryInfo.Usage,
		DiskUsage:        diskInfo.Usage,
		Load1:            loadInfo.Load1,
		Load5:            loadInfo.Load5,
		Load15:           loadInfo.Load15,
		TCPConns:         connInfo.TCPConns,
		UDPConns:         connInfo.UDPConns,
		NetInSpeed:       netInSpeed,
		NetOutSpeed:      netOutSpeed,
		CPUCores:         cpuInfo.Cores,
		MemUsed:          memoryInfo.Used,
		MemTotal:         memoryInfo.Total,
		DiskUsed:         diskInfo.Used,
		DiskTotal:        diskInfo.Total,
		SwapUsed:         swapUsed,
		SwapTotal:        swapTotal,
		ProcessCount:     getProcessCount(),
	}
}

// encryptPayload 加密 JSON 数据，返回加密后的消息字节（若加密失败则回退到原始数据）
func (w *WebSocketReporter) encryptPayload(jsonData []byte) []byte {
	if w.aesCrypto == nil {
		return jsonData
	}

	encryptedData, err := w.aesCrypto.Encrypt(jsonData)
	if err != nil {
		fmt.Printf("⚠️ 加密失败，发送原始数据: %v\n", err)
		return jsonData
	}

	encryptedMessage := map[string]interface{}{
		"encrypted": true,
		"data":      encryptedData,
		"timestamp": time.Now().Unix(),
	}
	messageData, err := json.Marshal(encryptedMessage)
	if err != nil {
		fmt.Printf("⚠️ 序列化加密消息失败，发送原始数据: %v\n", err)
		return jsonData
	}
	return messageData
}

// metricEnvelope wraps SystemInfo with a type field for fast identification on the panel side.
type metricEnvelope struct {
	Type string     `json:"type"`
	Data SystemInfo `json:"data"`
}

// sendSystemInfo 发送系统信息
func (w *WebSocketReporter) sendSystemInfo(sysInfo SystemInfo) error {
	w.connMutex.Lock()
	defer w.connMutex.Unlock()

	if w.conn == nil || !w.connected {
		return fmt.Errorf("连接未建立")
	}

	// 使用 type:"metric" 信封包装，Panel 可通过 type 字段直接识别指标消息
	envelope := metricEnvelope{Type: "metric", Data: sysInfo}
	jsonData, err := json.Marshal(envelope)
	if err != nil {
		return fmt.Errorf("序列化系统信息失败: %v", err)
	}

	messageData := w.encryptPayload(jsonData)

	w.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))

	if err := w.conn.WriteMessage(websocket.TextMessage, messageData); err != nil {
		w.connected = false
		return fmt.Errorf("写入消息失败: %v", err)
	}

	return nil
}

// getUptime 获取系统开机时间（秒）
func getUptime() uint64 {
	uptime, err := host.Uptime()
	if err != nil {
		return 0
	}
	return uptime
}

// virtualInterfacePrefixes name interfaces whose traffic also crosses a real
// one (containers, bridges, tunnels, VPNs) or never leaves the host. Counting
// them would count the same bytes two or three times, and when one goes away
// (a container restarts) the sum would drop.
var virtualInterfacePrefixes = []string{
	"lo", "docker", "veth", "br-", "virbr", "vnet", "cni", "flannel", "cali",
	"cilium", "vxlan", "kube", "podman", "lxcbr", "lxdbr", "tun", "tap", "wg",
	"warp", "tailscale", "zt", "ifb", "dummy", "teql", "sit", "ip6tnl", "gre",
	"erspan", "ipip", "nlmon",
}

// virtualInterface reports whether an interface is left out of the node's
// traffic: only real network cards count, as the provider bills them. Inside
// an LXC container the card is a veth named eth0, which still counts.
func virtualInterface(name string) bool {
	for _, p := range virtualInterfacePrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// getNetworkStats 获取网络统计信息
func getNetworkStats() NetworkStats {
	var stats NetworkStats

	ioCounters, err := psnet.IOCounters(true)
	if err != nil {
		fmt.Printf("获取网络统计失败: %v\n", err)
		stats.BytesReceived = lastNetBytesReceived
		stats.BytesTransmitted = lastNetBytesTransmitted
		return stats
	}

	matched := 0
	for _, io := range ioCounters {
		if virtualInterface(io.Name) {
			continue
		}
		matched++
		stats.BytesReceived += io.BytesRecv
		stats.BytesTransmitted += io.BytesSent
	}

	if matched == 0 && (lastNetBytesReceived > 0 || lastNetBytesTransmitted > 0) {
		stats.BytesReceived = lastNetBytesReceived
		stats.BytesTransmitted = lastNetBytesTransmitted
		return stats
	}

	if lastNetBytesReceived > 0 && stats.BytesReceived >= lastNetBytesReceived {
		stats.BytesRecvDelta = stats.BytesReceived - lastNetBytesReceived
	}
	if lastNetBytesTransmitted > 0 && stats.BytesTransmitted >= lastNetBytesTransmitted {
		stats.BytesSentDelta = stats.BytesTransmitted - lastNetBytesTransmitted
	}

	return stats
}

// getCPUInfo 获取CPU信息
func getCPUInfo() CPUInfo {
	var cpuInfo CPUInfo

	// 获取CPU使用率 (non-blocking)
	percentages, err := cpu.Percent(0, false)
	if err == nil && len(percentages) > 0 {
		cpuInfo.Usage = percentages[0]
	}
	cpuInfo.Cores = cpuCores()

	return cpuInfo
}

var (
	cpuCoresOnce  sync.Once
	cpuCoresValue int
)

// cpuCores is the number of logical CPUs, read once: it does not change
// while the agent runs, and reading /proc/cpuinfo every report is wasted work.
func cpuCores() int {
	cpuCoresOnce.Do(func() {
		if n, err := cpu.Counts(true); err == nil && n > 0 {
			cpuCoresValue = n
			return
		}
		cpuCoresValue = runtime.NumCPU()
	})
	return cpuCoresValue
}

// getMemoryInfo 获取内存信息
func getMemoryInfo() MemoryInfo {
	var memInfo MemoryInfo

	vmStat, err := mem.VirtualMemory()
	if err != nil {
		return memInfo
	}

	memInfo.Usage = vmStat.UsedPercent
	memInfo.Used = vmStat.Used
	memInfo.Total = vmStat.Total

	return memInfo
}

// getDiskInfo 获取磁盘信息
func getDiskInfo() DiskInfo {
	var diskInfo DiskInfo

	usage, err := disk.Usage("/")
	if err != nil {
		return diskInfo
	}

	diskInfo.Usage = usage.UsedPercent
	diskInfo.Used = usage.Used
	diskInfo.Total = usage.Total

	return diskInfo
}

// getLoadInfo 获取负载信息
func getLoadInfo() LoadInfo {
	var loadInfo LoadInfo

	avg, err := load.Avg()
	if err != nil {
		return loadInfo
	}

	loadInfo.Load1 = avg.Load1
	loadInfo.Load5 = avg.Load5
	loadInfo.Load15 = avg.Load15

	return loadInfo
}

// getConnectionInfo 获取连接信息
func getConnectionInfo() ConnectionInfo {
	now := time.Now().UnixMilli()
	const refreshEveryMs = int64((15 * time.Second) / time.Millisecond)

	connInfoCachedMu.Lock()
	if connInfoCachedAt > 0 && now-connInfoCachedAt < refreshEveryMs {
		v := connInfoCached
		connInfoCachedMu.Unlock()
		return v
	}
	connInfoCachedMu.Unlock()

	var connInfo ConnectionInfo

	connStats, err := psnet.Connections("tcp")
	if err == nil {
		connInfo.TCPConns = int64(len(connStats))
	}

	udpStats, err := psnet.Connections("udp")
	if err == nil {
		connInfo.UDPConns = int64(len(udpStats))
	}

	connInfoCachedMu.Lock()
	connInfoCached = connInfo
	connInfoCachedAt = now
	connInfoCachedMu.Unlock()

	return connInfo
}

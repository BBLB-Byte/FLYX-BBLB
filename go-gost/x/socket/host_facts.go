package socket

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/load"
	"github.com/shirou/gopsutil/v3/mem"
)

// HostFacts describes the machine rather than its load, after the "facts"
// monitor's agent sends (github.com/monitor-probe/agent): it is collected on
// connect and every hostFactsRecheck, and sent only on the first report of a
// connection and when it changes.
type HostFacts struct {
	OS             string `json:"os"`
	Kernel         string `json:"kernel"`
	Arch           string `json:"arch"`
	CPUName        string `json:"cpu_name"`
	Virtualization string `json:"virtualization"`
	Hostname       string `json:"hostname,omitempty"`
	Domain         string `json:"domain,omitempty"`
	IPv4           string `json:"ipv4,omitempty"`
	IPv6           string `json:"ipv6,omitempty"`
}

const hostFactsRecheck = 60 * time.Second

// hostFactsTracker decides which report carries the facts. It is used from
// the report loop only.
type hostFactsTracker struct {
	collect      func() HostFacts
	facts        HostFacts
	checkedAt    time.Time
	sent         bool
	revision     func() uint64
	revisionSeen uint64
}

func newHostFactsTracker() *hostFactsTracker {
	return &hostFactsTracker{
		collect:  collectHostFactsWithPublicIP,
		revision: publicIPRevision,
	}
}

// reset is called for each new connection: its first report carries the
// facts again.
func (t *hostFactsTracker) reset() {
	if t != nil {
		t.sent = false
	}
}

// next returns the facts to attach to the report made at now, or nil.
func (t *hostFactsTracker) next(now time.Time) *HostFacts {
	if t == nil {
		return nil
	}
	revision := uint64(0)
	if t.revision != nil {
		revision = t.revision()
	}
	if t.checkedAt.IsZero() || now.Sub(t.checkedAt) >= hostFactsRecheck || revision != t.revisionSeen {
		fresh := t.collect()
		t.checkedAt = now
		t.revisionSeen = revision
		if fresh != t.facts {
			t.facts = fresh
			t.sent = false
		}
	}
	if t.sent {
		return nil
	}
	t.sent = true
	f := t.facts
	return &f
}

func collectHostFacts() HostFacts {
	var f HostFacts
	if info, err := host.Info(); err == nil && info != nil {
		f.Kernel = info.KernelVersion
		f.Arch = info.KernelArch
		f.OS = strings.TrimSpace(info.Platform + " " + info.PlatformVersion)
	}
	if pretty := osPrettyName("/"); pretty != "" {
		f.OS = pretty
	}
	if infos, err := cpu.Info(); err == nil && len(infos) > 0 {
		f.CPUName = strings.Join(strings.Fields(infos[0].ModelName), " ")
	}
	f.Virtualization = virtualization()
	if hostname, err := os.Hostname(); err == nil {
		f.Hostname = strings.TrimSpace(hostname)
		f.Domain = normalizeDomain(f.Hostname)
	}
	f.IPv4, f.IPv6 = localInterfaceIPs()
	return f
}

// collectHostFactsWithPublicIP overlays the cached public address discovered
// by the Agent. The local interface address remains the fallback for LAN or
// air-gapped deployments, and the panel can also infer the address from the
// Agent's WebSocket connection.
func collectHostFactsWithPublicIP() HostFacts {
	f := collectHostFacts()
	v4, v6 := cachedPublicIPs()
	if v4 != "" {
		f.IPv4 = v4
	}
	if v6 != "" {
		f.IPv6 = v6
	}
	return f
}

func localInterfaceIPs() (string, string) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "", ""
	}

	var v4s, v6s []string
	for _, addr := range addrs {
		var ip net.IP
		switch value := addr.(type) {
		case *net.IPNet:
			ip = value.IP
		case *net.IPAddr:
			ip = value.IP
		}
		if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
			continue
		}
		if v4 := ip.To4(); v4 != nil {
			v4s = append(v4s, v4.String())
			continue
		}
		v6s = append(v6s, ip.String())
	}
	return pickLocalIP(v4s), pickLocalIP(v6s)
}

func pickLocalIP(values []string) string {
	if len(values) == 0 {
		return ""
	}
	seen := make(map[string]struct{}, len(values))
	unique := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		unique = append(unique, value)
	}
	sort.Slice(unique, func(i, j int) bool {
		ipI, ipJ := net.ParseIP(unique[i]), net.ParseIP(unique[j])
		privateI := ipI != nil && ipI.IsPrivate()
		privateJ := ipJ != nil && ipJ.IsPrivate()
		if privateI != privateJ {
			return !privateI
		}
		return unique[i] < unique[j]
	})
	return unique[0]
}

func normalizeDomain(raw string) string {
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
	if host == "" || len(host) > 253 || !strings.Contains(host, ".") || net.ParseIP(host) != nil {
		return ""
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return ""
		}
		for _, ch := range label {
			if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '-' {
				return ""
			}
		}
	}
	return host
}

type publicIPCache struct {
	mu         sync.Mutex
	ipv4       string
	ipv6       string
	expires    time.Time
	refreshing bool
	revision   uint64
}

var publicIPState publicIPCache

func publicIPRevision() uint64 {
	publicIPState.mu.Lock()
	defer publicIPState.mu.Unlock()
	return publicIPState.revision
}

func cachedPublicIPs() (string, string) {
	if !publicIPProbeEnabled() {
		return "", ""
	}
	now := time.Now()
	publicIPState.mu.Lock()
	defer publicIPState.mu.Unlock()
	if now.After(publicIPState.expires) && !publicIPState.refreshing {
		publicIPState.refreshing = true
		go refreshPublicIPs()
	}
	return publicIPState.ipv4, publicIPState.ipv6
}

func publicIPProbeEnabled() bool {
	raw := strings.TrimSpace(os.Getenv("FLYX_BBLB_AGENT_PUBLIC_IP_PROBE"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("FLVX_AGENT_PUBLIC_IP_PROBE"))
	}
	switch strings.ToLower(raw) {
	case "0", "false", "off", "no", "disabled":
		return false
	default:
		return true
	}
}

func refreshPublicIPs() {
	v4 := probePublicIP(false)
	v6 := probePublicIP(true)

	publicIPState.mu.Lock()
	defer publicIPState.mu.Unlock()
	changed := false
	if v4 != "" && v4 != publicIPState.ipv4 {
		publicIPState.ipv4 = v4
		changed = true
	}
	if v6 != "" && v6 != publicIPState.ipv6 {
		publicIPState.ipv6 = v6
		changed = true
	}
	if changed {
		publicIPState.revision++
	}
	if v4 != "" || v6 != "" || publicIPState.ipv4 != "" || publicIPState.ipv6 != "" {
		publicIPState.expires = time.Now().Add(10 * time.Minute)
	} else {
		publicIPState.expires = time.Now().Add(2 * time.Minute)
	}
	publicIPState.refreshing = false
}

func probePublicIP(ipv6 bool) string {
	urls := []string{
		"https://api.ipify.org",
		"https://ipv4.icanhazip.com",
	}
	if ipv6 {
		urls = []string{
			"https://api6.ipify.org",
			"https://ipv6.icanhazip.com",
		}
	}

	client := &http.Client{Timeout: 2500 * time.Millisecond}
	for _, endpoint := range urls {
		req, err := http.NewRequest(http.MethodGet, endpoint, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "flyx-bblb-agent")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 128))
		_ = resp.Body.Close()
		if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
			continue
		}
		ip := net.ParseIP(strings.TrimSpace(string(body)))
		if ip == nil {
			continue
		}
		if ipv6 {
			if ip.To4() == nil {
				return ip.String()
			}
			continue
		}
		if v4 := ip.To4(); v4 != nil {
			return v4.String()
		}
	}
	return ""
}

// osPrettyName reads PRETTY_NAME from os-release(5) under root.
func osPrettyName(root string) string {
	for _, p := range []string{"etc/os-release", "usr/lib/os-release"} {
		data, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "PRETTY_NAME="); ok {
				return strings.Trim(strings.TrimSpace(v), `"'`)
			}
		}
		return ""
	}
	return ""
}

// virtualization names the container or hypervisor this system runs in,
// "none" on bare metal. A container is named rather than the machine whose
// kernel it shares.
func virtualization() string {
	mounts, _ := os.ReadFile("/proc/self/mounts")
	if c := containerKind("/", string(mounts)); c != "" {
		return c
	}
	if system, role, err := host.Virtualization(); err == nil && role == "guest" && system != "" {
		return system
	}
	return "none"
}

// containerKind judges the container from files any process can read, as
// monitor's agent does:
//   - OpenVZ: /proc/vz without the /proc/bc only the host has.
//   - What systemd, as PID 1 in a container, records in /run/systemd/container.
//   - The marker files Docker and Podman place in each container.
//   - LXCFS mounted over /proc (Proxmox and LXD containers, including ones
//     booted by OpenRC, which record nothing).
func containerKind(root, mounts string) string {
	has := func(p string) bool {
		_, err := os.Stat(filepath.Join(root, p))
		return err == nil
	}
	if has("proc/vz") && !has("proc/bc") {
		return "openvz"
	}
	if data, err := os.ReadFile(filepath.Join(root, "run/systemd/container")); err == nil {
		if name := strings.TrimSpace(string(data)); name != "" {
			return name
		}
	}
	if has(".dockerenv") {
		return "docker"
	}
	if has("run/.containerenv") {
		return "podman"
	}
	for _, line := range strings.Split(mounts, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && fields[2] == "fuse.lxcfs" && strings.HasPrefix(fields[1], "/proc/") {
			return "lxc"
		}
	}
	return ""
}

// getSwapInfo returns used and total swap in bytes.
func getSwapInfo() (used, total uint64) {
	s, err := mem.SwapMemory()
	if err != nil || s == nil {
		return 0, 0
	}
	return s.Used, s.Total
}

// getProcessCount returns the number of processes, 0 when unknown.
func getProcessCount() int64 {
	m, err := load.Misc()
	if err != nil || m == nil || m.ProcsTotal <= 0 {
		return 0
	}
	return int64(m.ProcsTotal)
}

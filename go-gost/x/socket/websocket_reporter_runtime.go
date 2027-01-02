package socket

import (
	"fmt"

	"github.com/go-gost/x/config"
)

// StartWebSocketReporterWithConfig 使用配置字段启动WebSocket报告器
func StartWebSocketReporterWithConfig(addr string, secret string, http int, tls int, socks int, version string) *WebSocketReporter {

	// 构建初始 WebSocket URL
	candidates := buildWebSocketCandidates(addr, secret, version, http, tls, socks, "")
	fullURL := candidates[0]

	fmt.Printf("🔗 WebSocket连接URL: %s\n", sanitizeWebSocketURL(fullURL))

	reporter := NewWebSocketReporter(fullURL, secret)
	// 保存 addr, secret, version 和协议能力供重连时使用
	reporter.addr = addr
	reporter.secret = secret
	reporter.version = version
	reporter.http = http
	reporter.tls = tls
	reporter.socks = socks
	reporter.Start()
	return reporter
}

var configPersistPath string

// SetConfigPersistPath sets the path where runtime config changes will be
// persisted to disk (gost.json). Called by main during agent startup.
func SetConfigPersistPath(path string) {
	configPersistPath = path
	config.SetPersistPath(path)
}

// EnableConfigPersist turns on automatic disk persistence after the initial
// config has been loaded and applied.
func EnableConfigPersist() {
	config.EnablePersist()
	path := config.PersistPath()
	if path == "" {
		path = configPersistPath
	}
	fmt.Printf("🔒 节点配置持久化已启用，运行时变更将自动保存到 %s\n", path)
}

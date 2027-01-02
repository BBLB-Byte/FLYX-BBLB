package socket

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/go-gost/x/identity"
)

// sendUpgradeProgress 通过 WS 发送升级进度消息
func (w *WebSocketReporter) sendUpgradeProgress(stage string, percent int, message string) {
	response := CommandResponse{
		Type:    "UpgradeProgress",
		Success: true,
		Message: message,
		Data: map[string]interface{}{
			"stage":   stage,
			"percent": percent,
		},
	}
	w.sendResponse(response)
}

func (w *WebSocketReporter) handleUpgradeAgent(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	var req struct {
		DownloadURL string `json:"downloadUrl"`
		ChecksumURL string `json:"checksumUrl"`
	}
	if err := json.Unmarshal(jsonData, &req); err != nil {
		return fmt.Errorf("解析升级参数失败: %v", err)
	}
	if strings.TrimSpace(req.DownloadURL) == "" {
		return fmt.Errorf("下载地址不能为空")
	}

	// 替换架构占位符
	downloadURL := strings.ReplaceAll(req.DownloadURL, "{ARCH}", runtime.GOARCH)
	checksumURL := strings.ReplaceAll(req.ChecksumURL, "{ARCH}", runtime.GOARCH)

	w.sendUpgradeProgress("downloading", 0, "开始下载升级包...")
	fmt.Printf("📦 开始下载升级包: %s\n", downloadURL)

	// 下载新版本二进制
	binaryPath := identity.BinaryPath()
	tmpPath := binaryPath + ".new"
	backupPath := binaryPath + ".old"

	resp, err := http.Get(downloadURL)
	if err != nil {
		return fmt.Errorf("下载升级包失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载升级包失败, HTTP状态码: %d", resp.StatusCode)
	}

	outFile, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %v", err)
	}

	// 带进度的下载
	totalSize := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 32*1024)
	lastPercent := 0
	hasher := sha256.New()

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := outFile.Write(buf[:n]); wErr != nil {
				outFile.Close()
				os.Remove(tmpPath)
				return fmt.Errorf("写入升级包失败: %v", wErr)
			}
			hasher.Write(buf[:n])
			downloaded += int64(n)
			if totalSize > 0 {
				percent := int(downloaded * 100 / totalSize)
				if percent-lastPercent >= 10 {
					lastPercent = percent
					w.sendUpgradeProgress("downloading", percent, fmt.Sprintf("下载中... %d%%", percent))
				}
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			outFile.Close()
			os.Remove(tmpPath)
			return fmt.Errorf("读取升级包失败: %v", readErr)
		}
	}
	outFile.Close()

	if downloaded == 0 {
		os.Remove(tmpPath)
		return fmt.Errorf("下载的升级包为空")
	}

	w.sendUpgradeProgress("downloading", 100, fmt.Sprintf("下载完成 (%d bytes)", downloaded))

	// Checksum 校验
	if checksumURL != "" {
		w.sendUpgradeProgress("verifying", 0, "校验文件完整性...")
		checksumResp, err := http.Get(checksumURL)
		if err == nil {
			defer checksumResp.Body.Close()
			if checksumResp.StatusCode == http.StatusOK {
				checksumBody, err := io.ReadAll(checksumResp.Body)
				if err == nil {
					// 格式: "<hash>  <filename>" 或 "<hash>"
					expectedHash := strings.TrimSpace(strings.Split(string(checksumBody), " ")[0])
					actualHash := hex.EncodeToString(hasher.Sum(nil))
					if !strings.EqualFold(expectedHash, actualHash) {
						os.Remove(tmpPath)
						return fmt.Errorf("校验失败: 期望 %s, 实际 %s", expectedHash, actualHash)
					}
					fmt.Printf("✅ Checksum 校验通过: %s\n", actualHash)
				}
			}
		}
		w.sendUpgradeProgress("verifying", 100, "校验通过")
	}

	if err := os.Chmod(tmpPath, 0755); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("设置执行权限失败: %v", err)
	}

	// 备份旧版本
	w.sendUpgradeProgress("installing", 50, "备份旧版本...")
	if _, err := os.Stat(binaryPath); err == nil {
		// 复制旧文件作为备份（不用 rename，因为可能正在运行）
		oldData, err := os.ReadFile(binaryPath)
		if err == nil {
			_ = os.WriteFile(backupPath, oldData, 0755)
			fmt.Println("📦 旧版本已备份到", backupPath)
		}
	}

	w.sendUpgradeProgress("installing", 80, "准备重启...")
	fmt.Printf("✅ 升级包下载完成 (%d bytes), 准备重启...\n", downloaded)

	if InContainer() {
		if err := installAndRestartInContainer(tmpPath, binaryPath); err != nil {
			os.Remove(tmpPath)
			return err
		}
		w.sendUpgradeProgress("installing", 100, "重启中...")
		fmt.Println("🔄 新版本已就位, 容器将在 1 秒后重启...")
		return nil
	}

	// 执行重启脚本
	// 使用 systemd-run 在独立的 transient unit 中运行重启脚本，
	// 避免 systemctl stop 杀死 flux_agent cgroup 内所有进程（包括此脚本自身）导致 mv 未执行。
	script := buildAgentRestartScript(tmpPath, binaryPath)
	cmd := agentRestartCommand(script)
	if err := cmd.Start(); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("启动重启脚本失败: %v", err)
	}

	w.sendUpgradeProgress("installing", 100, "重启中...")
	fmt.Println("🔄 重启脚本已启动, Agent 将在 1 秒后重启...")
	return nil
}

func (w *WebSocketReporter) handleRollbackAgent(data interface{}) error {
	binaryPath := identity.BinaryPath()
	backupPath := binaryPath + ".old"

	// 检查备份文件是否存在
	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		return fmt.Errorf("没有可用的备份文件，无法回退")
	}

	fmt.Println("🔄 开始回退到旧版本...")

	if InContainer() {
		// The running binary can't be written in place; copy the backup
		// beside it and rename over it.
		data, err := os.ReadFile(backupPath)
		if err != nil {
			return fmt.Errorf("读取备份失败: %v", err)
		}
		tmpPath := binaryPath + ".new"
		if err := os.WriteFile(tmpPath, data, 0755); err != nil {
			return fmt.Errorf("写入备份失败: %v", err)
		}
		if err := installAndRestartInContainer(tmpPath, binaryPath); err != nil {
			os.Remove(tmpPath)
			return err
		}
		fmt.Println("🔄 已回退, 容器将在 1 秒后重启...")
		return nil
	}

	// 执行回退脚本（同升级逻辑，使用 systemd-run 避免 cgroup 问题）
	script := buildAgentServiceScript(binaryPath, "cp "+tuneShellQuote(backupPath)+" "+tuneShellQuote(binaryPath))
	cmd := agentRestartCommand(script)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动回退脚本失败: %v", err)
	}

	fmt.Println("🔄 回退脚本已启动, Agent 将在 1 秒后重启...")
	return nil
}

func buildAgentRestartScript(tmpPath, binaryPath string) string {
	return fmt.Sprintf(
		"sleep 1 && %s && legacy_service='' && for service_file in /etc/systemd/system/gost.service /lib/systemd/system/gost.service /usr/lib/systemd/system/gost.service; do if [ -f \"$service_file\" ] && grep -Fq \"WorkingDirectory=/etc/gost\" \"$service_file\" && (grep -Fq \"ExecStart=/etc/gost/gost\" \"$service_file\" || (grep -Fq \"ExecStart=/usr/local/bin/gost\" \"$service_file\" && [ -f /etc/gost/config.json ] && [ -f /etc/gost/gost.json ])); then legacy_service=\"$service_file\"; break; fi; done && if [ -n \"$legacy_service\" ]; then (systemctl stop gost 2>/dev/null || true) && (systemctl disable gost 2>/dev/null || true) && rm -f /usr/local/bin/gost /etc/gost/gost \"$legacy_service\" && (systemctl daemon-reload 2>/dev/null || true); fi && mv %s %s && %s",
		agentServiceCommand(binaryPath, "stop"),
		tuneShellQuote(tmpPath),
		tuneShellQuote(binaryPath),
		agentServiceCommand(binaryPath, "start"),
	)
}

// Both native service managers use the name of the installed executable.
func agentServiceCommand(binaryPath, action string) string {
	name := identity.AgentName
	if filepath.Base(binaryPath) == "flux_agent" {
		name = "flux_agent"
	}
	return "(if command -v rc-service >/dev/null 2>&1 && [ -f /etc/alpine-release ]; then rc-service " + name + " " + action + "; else systemctl " + action + " " + name + "; fi)"
}

func buildAgentServiceScript(binaryPath, replacement string) string {
	return "sleep 1 && " + agentServiceCommand(binaryPath, "stop") + " && " + replacement + " && " + agentServiceCommand(binaryPath, "start")
}

func agentRestartCommand(script string) *exec.Cmd {
	if _, err := os.Stat("/etc/alpine-release"); err == nil {
		// OpenRC stops the supervised process, while this detached child completes
		// the replacement and restart. It must not inherit the agent's log pipes.
		return exec.Command("sh", "-c", "nohup sh -c "+tuneShellQuote(script)+" </dev/null >/dev/null 2>&1 &")
	}
	return exec.Command("systemd-run", "--quiet", "/bin/sh", "-c", script)
}

// updateLocalConfigJSON 将 http/tls/socks 写入工作目录下的 config.json
func updateLocalConfigJSON(httpVal int, tlsVal int, socksVal int) error {
	path := "config.json"

	// 读取现有配置
	type LocalConfig struct {
		Addr   string `json:"addr"`
		Secret string `json:"secret"`
		Http   int    `json:"http"`
		Tls    int    `json:"tls"`
		Socks  int    `json:"socks"`
	}

	var cfg LocalConfig
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &cfg)
	}

	cfg.Http = httpVal
	cfg.Tls = tlsVal
	cfg.Socks = socksVal

	// 写回
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

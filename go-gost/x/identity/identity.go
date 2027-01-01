// Package identity holds the agent's installation names and legacy aliases.
package identity

import (
	"os"
	"path/filepath"
)

const AgentName = "flyx-bblb-agent"

func Env(name string, legacy ...string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	for _, key := range legacy {
		if value, ok := os.LookupEnv(key); ok {
			return value
		}
	}
	return ""
}

// Old agents install an upgrade at their existing binary path. Following the
// running executable preserves its service, kernels, spool and rollback file.
func installation(executable string) (dir, binary, service string) {
	switch filepath.Base(executable) {
	case AgentName:
		return filepath.Dir(executable), executable, filepath.Base(executable)
	default:
		return "/etc/flyx-bblb-agent", "/etc/flyx-bblb-agent/flyx-bblb-agent", AgentName
	}
}

func DataDir() string {
	executable, _ := os.Executable()
	dir, _, _ := installation(executable)
	return dir
}

func BinaryPath() string {
	executable, _ := os.Executable()
	_, binary, _ := installation(executable)
	return binary
}

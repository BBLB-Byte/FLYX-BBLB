package identity

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestEnvironmentCompatibility(t *testing.T) {
	t.Setenv("FLUX_AGENT_CONTAINER", "1")
	if got := Env("FLYX_BBLB_AGENT_CONTAINER", "FLUX_AGENT_CONTAINER"); got != "1" {
		t.Fatalf("legacy value = %q", got)
	}
	t.Setenv("FLYX_BBLB_AGENT_CONTAINER", "0")
	if got := Env("FLYX_BBLB_AGENT_CONTAINER", "FLUX_AGENT_CONTAINER"); got != "0" {
		t.Fatalf("new value = %q", got)
	}
	t.Setenv("FLYX_BBLB_AGENT_CONTAINER", "")
	if got := Env("FLYX_BBLB_AGENT_CONTAINER", "FLUX_AGENT_CONTAINER"); got != "" {
		t.Fatalf("empty new value = %q", got)
	}
}

func TestInstallationFollowsRunningBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX installation paths")
	}
	for _, tc := range []struct{ executable, dir, binary, service string }{
		{"/etc/flyx-bblb-agent/flyx-bblb-agent", "/etc/flyx-bblb-agent", "/etc/flyx-bblb-agent/flyx-bblb-agent", "flyx-bblb-agent"},
		{"/tmp/test-agent", "/etc/flyx-bblb-agent", "/etc/flyx-bblb-agent/flyx-bblb-agent", "flyx-bblb-agent"},
	} {
		t.Run(tc.executable, func(t *testing.T) {
			dir, binary, service := installation(tc.executable)
			if dir != filepath.FromSlash(tc.dir) || binary != filepath.FromSlash(tc.binary) || service != tc.service {
				t.Fatalf("installation = %q %q %q", dir, binary, service)
			}
		})
	}
}

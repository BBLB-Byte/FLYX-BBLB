package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"go-backend/internal/http/response"
	"go-backend/internal/store/repo"
)

func TestNodeInstallPanelAddress(t *testing.T) {
	var limited atomic.Bool
	var calls atomic.Int32
	fakeGitHub(t, &limited, &calls)
	r, err := repo.Open(filepath.Join(t.TempDir(), "node-install.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	h := New(r, "unit-test-secret")
	nodeID := mustCreateLatencyNode(t, r, "install-node", 0, 0)

	for _, tc := range []struct {
		name    string
		address string
		missing bool
		valid   bool
	}{
		{name: "missing", missing: true},
		{name: "empty"},
		{name: "whitespace", address: " \t\n "},
		{name: "path-only", address: "/api/v1"},
		{name: "backend-url", address: " https://panel.example.com:6365/api/v1/ ", valid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.missing {
				if err := r.UpsertConfig("ip", tc.address, 0); err != nil {
					t.Fatal(err)
				}
			}
			for _, mode := range []string{"script", "docker", "docker-compose", "all"} {
				req := httptest.NewRequest(http.MethodPost, "/api/v1/node/install",
					strings.NewReader(fmt.Sprintf(`{"id":%d,"mode":%q}`, nodeID, mode)))
				rec := httptest.NewRecorder()
				h.nodeInstall(rec, req)
				var out response.R
				if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
					t.Fatal(err)
				}
				if !tc.valid {
					if out.Code != -1 || !strings.Contains(out.Msg, "面板后端地址") || out.Data != nil {
						t.Fatalf("%s generated command with no address: %+v", mode, out)
					}
					if calls.Load() != 0 {
						t.Fatal("looked up releases before validating the panel address")
					}
					continue
				}
				if out.Code != 0 || !strings.Contains(rec.Body.String(), "panel.example.com:6365") {
					t.Fatalf("%s: %s", mode, rec.Body.String())
				}
				if (mode == "script" || mode == "all") && !strings.Contains(rec.Body.String(), "github.com/BBLB-Byte/FLYX-BBLB/releases/download/") {
					t.Errorf("%s: wrong installer source", mode)
				}
				if strings.Contains(rec.Body.String(), "https://panel.example.com:6365/api/v1/") {
					t.Fatalf("%s did not normalize backend URL: %s", mode, rec.Body.String())
				}
			}
		})
	}
}

// Execute the generated command with an isolated Docker stub: exercise shell
// quoting, existing data mounts and the order of destructive operations.
func TestDockerInstallCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX sh and python3")
	}
	for _, tc := range []struct {
		name, existing, mount, pullFailure, wantMount string
		fail                                          bool
	}{
		{name: "fresh", wantMount: "/etc/flyx-bblb-agent:/etc/flyx-bblb-agent"},
		{name: "repeat", existing: "flyx-bblb-agent", mount: "agent-volume", wantMount: "agent-volume:/etc/flyx-bblb-agent"},
		{name: "missing-mount", existing: "flyx-bblb-agent", fail: true},
		{name: "multiple-mounts", existing: "flyx-bblb-agent", mount: "one\ntwo", fail: true},
		{name: "pull-failure", existing: "flyx-bblb-agent", mount: "keep-me", pullFailure: "all", fail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			log := filepath.Join(dir, "calls.jsonl")
			fake := `#!/usr/bin/env python3
import json,os,sys
args=sys.argv[1:]
with open(os.environ["FLYX_BBLB_TEST_LOG"],"a") as f:f.write(json.dumps(args)+"\n")
existing=os.environ["FLYX_BBLB_TEST_EXISTING"]
if args[0]=="inspect":
  if args[2]=="{{.Name}}":
    if not existing: sys.exit(1)
    print("/"+existing)
  else:
    print(os.environ["FLYX_BBLB_TEST_MOUNT"])
elif args[0]=="pull":
  if os.environ["FLYX_BBLB_TEST_PULL_FAILURE"]=="all": sys.exit(1)
`
			if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(fake), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("FLYX_BBLB_TEST_LOG", log)
			t.Setenv("FLYX_BBLB_TEST_EXISTING", tc.existing)
			t.Setenv("FLYX_BBLB_TEST_MOUNT", tc.mount)
			t.Setenv("FLYX_BBLB_TEST_PULL_FAILURE", tc.pullFailure)
			secret := "secret with '$() and spaces"
			out, err := exec.Command("sh", "-c", dockerInstallCommand("1.0.0", "panel.example.com:6365", secret, false)).CombinedOutput()
			if (err != nil) != tc.fail {
				t.Fatalf("error=%v output=%s", err, out)
			}
			raw, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			var run []string
			pulled := false
			for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
				var args []string
				if err := json.Unmarshal([]byte(line), &args); err != nil {
					t.Fatal(err)
				}
				if args[0] == "pull" {
					if args[1] != "ghcr.io/bblb-byte/flyx-bblb-agent:1.0.0" {
						t.Fatalf("unexpected image source: %v", args)
					}
					pulled = true
				}
				if args[0] == "rm" || args[0] == "run" {
					if tc.fail {
						t.Fatalf("mutated Docker after failed preflight: %v", args)
					}
					if !pulled {
						t.Fatal("changed container before pulling the image")
					}
				}
				if args[0] == "run" {
					run = args
				}
			}
			if tc.fail {
				return
			}
			for _, want := range []string{"flyx-bblb-agent", tc.wantMount, "FLYX_BBLB_AGENT_ADDR=panel.example.com:6365", "FLYX_BBLB_AGENT_SECRET=" + secret, "ghcr.io/bblb-byte/flyx-bblb-agent:1.0.0"} {
				if !slices.Contains(run, want) {
					t.Fatalf("missing argument %q in %q", want, run)
				}
			}
			for _, unwanted := range []string{"FLUX_AGENT_ADDR", "FLUX_AGENT_SECRET"} {
				if slices.Contains(run, unwanted) || slices.ContainsFunc(run, func(v string) bool { return strings.HasPrefix(v, unwanted+"=") }) {
					t.Fatalf("legacy env %q leaked into %q", unwanted, run)
				}
			}
		})
	}
}

func TestDockerInstallCommandPrivileged(t *testing.T) {
	plain := dockerInstallCommand("3.4.0", "panel.example.com:6365", "s3cret", false)
	if strings.Contains(plain, "--privileged") {
		t.Errorf("unexpected --privileged in %s", plain)
	}

	privileged := dockerInstallCommand("3.4.0", "panel.example.com:6365", "s3cret", true)
	want := strings.Replace(plain, "--cap-add NET_ADMIN", "--cap-add NET_ADMIN --privileged", 1)
	if privileged != want {
		t.Fatalf("privileged command changed unexpected arguments:\n got: %s\nwant: %s", privileged, want)
	}
}

func TestDockerComposeInstallCommand(t *testing.T) {
	cmd := dockerComposeInstallCommand("3.4.0", "panel.example.com:6365", "s3cret", false)
	for _, want := range []string{
		"mkdir -p /opt/docker/flyx-bblb-agent",
		"(umask 077 && cat > /opt/docker/flyx-bblb-agent/docker-compose.yaml) <<'EOF'",
		"/opt/docker/flyx-bblb-agent/docker-compose.yaml",
		"image: ghcr.io/bblb-byte/flyx-bblb-agent:3.4.0",
		"container_name: flyx-bblb-agent",
		"restart: unless-stopped",
		"network_mode: host",
		"      - NET_ADMIN",
		"      - /etc/flyx-bblb-agent:/etc/flyx-bblb-agent",
		`FLYX_BBLB_AGENT_DATA_DIR: "/etc/flyx-bblb-agent"`,
		`FLYX_BBLB_AGENT_ADDR: "panel.example.com:6365"`,
		`FLYX_BBLB_AGENT_SECRET: "s3cret"`,
		"chmod 600 /opt/docker/flyx-bblb-agent/docker-compose.yaml",
		"if docker container inspect flyx-bblb-agent >/dev/null 2>&1; then",
		"docker rm -f flyx-bblb-agent >/dev/null",
		"docker compose -f /opt/docker/flyx-bblb-agent/docker-compose.yaml up -d",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("missing %q in %s", want, cmd)
		}
	}
	if strings.Contains(cmd, "privileged: true") {
		t.Errorf("unexpected privileged mode in %s", cmd)
	}
	for _, unwanted := range []string{
		"container_name: flux_agent",
		"/etc/flux_agent:/etc/flux_agent",
		"FLUX_AGENT_ADDR",
		"FLUX_AGENT_SECRET",
	} {
		if strings.Contains(cmd, unwanted) {
			t.Errorf("unexpected %q in %s", unwanted, cmd)
		}
	}

	privileged := dockerComposeInstallCommand("3.4.0", "panel.example.com:6365", "s3cret", true)
	if !strings.Contains(privileged, "    privileged: true") {
		t.Errorf("missing privileged mode in %s", privileged)
	}
}

func TestDockerComposeInstallCommandUsesOnlyBBLBNames(t *testing.T) {
	cmd := dockerComposeInstallCommand("1.0.0", "panel.example.com:6365", "s3cret", false)
	for _, unwanted := range []string{"flux_agent", "flux-agent", "FLUX_AGENT"} {
		if strings.Contains(cmd, unwanted) {
			t.Fatalf("legacy name %q leaked into compose command: %s", unwanted, cmd)
		}
	}
}

// The heredoc must be a Compose file that delivers the panel address and
// secret unchanged, even with characters Compose or YAML treat specially.
func TestDockerComposeInstallFileParses(t *testing.T) {
	if exec.Command("docker", "compose", "version").Run() != nil {
		t.Skip("docker compose is not installed")
	}
	const secret = `a$b${HOME}"c'\\d`
	const addr = "panel.example.com:6365"
	cmd := dockerComposeInstallCommand("3.4.0", addr, secret, true)
	start := strings.Index(cmd, "<<'EOF'\n")
	end := strings.Index(cmd, "\nEOF\n")
	if start < 0 || end < start {
		t.Fatalf("no compose heredoc in %s", cmd)
	}
	path := filepath.Join(t.TempDir(), "docker-compose.yaml")
	if err := os.WriteFile(path, []byte(cmd[start+len("<<'EOF'\n"):end+1]), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("docker", "compose", "-f", path, "config", "--format", "json").CombinedOutput()
	if err != nil {
		t.Fatalf("docker compose config: %v\n%s", err, out)
	}
	var cfg struct {
		Services map[string]struct {
			Privileged  bool              `json:"privileged"`
			Environment map[string]string `json:"environment"`
		} `json:"services"`
	}
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	svc := cfg.Services["flyx-bblb-agent"]
	if !svc.Privileged {
		t.Error("privileged switch lost")
	}
	for key, want := range map[string]string{
		"FLYX_BBLB_AGENT_SECRET": secret,
		"FLYX_BBLB_AGENT_ADDR":   addr,
	} {
		// `config` escapes "$" again so its output reads back the same; an
		// unescaped "$" would have been interpolated away instead.
		if got := strings.ReplaceAll(svc.Environment[key], "$$", "$"); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

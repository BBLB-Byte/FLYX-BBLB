#!/usr/bin/env bash
set -euo pipefail
ROOT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)

load_script() {
  source <(sed '/^# 执行主函数$/,$d' "$ROOT_DIR/$1")
}

test_agent_installation_identity() (
  load_script install.sh
  root=$(mktemp -d)
  trap 'rm -rf "$root"' EXIT
  AGENT_ETC_ROOT="$root"
  SERVER_ADDR="panel.example.com:6365"
  resolve_agent_installation
  [[ "$INSTALL_DIR" == "$root/flyx-bblb-agent" && "$AGENT_NAME" == flyx-bblb-agent ]]
  # flux-panel / FLVX use the same directory; another panel's agent is left alone.
  mkdir -p "$root/flux_agent"
  printf '{\n  "addr": "other.example.com:6365",\n  "secret": "theirs"\n}\n' > "$root/flux_agent/config.json"
  touch "$root/flux_agent/flux_agent"
  resolve_agent_installation
  [[ "$INSTALL_DIR" == "$root/flyx-bblb-agent" && "$AGENT_NAME" == flyx-bblb-agent ]]
  SERVER_ADDR=
  resolve_agent_installation
  [[ "$INSTALL_DIR" == "$root/flyx-bblb-agent" ]]
  # A pre-3.4.0 FLYX-BBLB agent of this panel keeps its path and config.
  SERVER_ADDR="panel.example.com:6365"
  printf '{"addr":"panel.example.com:6365","secret":"preserved"}\n' > "$root/flux_agent/config.json"
  resolve_agent_installation
  [[ "$INSTALL_DIR" == "$root/flux_agent" && "$AGENT_NAME" == flux_agent ]]
  [[ "$AGENT_SYSTEMD_SERVICE_FILE" == "$root/systemd/system/flux_agent.service" ]]
  [[ $(cat "$root/flux_agent/config.json") == '{"addr":"panel.example.com:6365","secret":"preserved"}' ]]
  # Once the new installation exists it is the one managed.
  mkdir -p "$root/flyx-bblb-agent"
  touch "$root/flyx-bblb-agent/config.json"
  resolve_agent_installation
  [[ "$INSTALL_DIR" == "$root/flyx-bblb-agent" ]]
  # The menu cannot compare addresses and asks before using the old path.
  rm -rf "$root/flyx-bblb-agent"
  SERVER_ADDR=
  resolve_agent_installation
  confirm_legacy_agent <<<'n' >/dev/null
  [[ "$INSTALL_DIR" == "$root/flyx-bblb-agent" ]]
  confirm_legacy_agent <<<'y' >/dev/null
  [[ "$INSTALL_DIR" == "$root/flux_agent" && "$AGENT_NAME" == flux_agent ]]
  # The original flux-panel gost service is not removed any more.
  ! declare -F cleanup_legacy_gost_installation >/dev/null
)

test_version_precedence() (
  for script in install.sh panel_install.sh; do
    load_script "$script"
    [[ "$REPO" == BBLB-Byte/FLYX-BBLB ]]
    VERSION= FLYX_BBLB_VERSION=new FLUX_VERSION=old
    [[ $(resolve_version) == new ]]
    unset FLYX_BBLB_VERSION
    [[ $(resolve_version) == old ]]
  done
)

test_panel_compose_output_summary() (
  load_script panel_install.sh
  sample=$(cat <<'EOF'
  b87f10215be3 Downloading 6.291MB
  7ddcaa28d87a Extracting 1B
  9865051860ed Download complete 0B
  9865051860ed Pull complete 0B
 Image ghcr.io/bblb-byte/flyx-bblb-panel-backend:1.0.0 Pulled
 Network flyx-bblb-network Creating
 Network flyx-bblb-network Creating
 Network flyx-bblb-network Created
 Container flyx-bblb-panel-backend Started
 Container flyx-bblb-panel-backend Healthy
 ERROR example failure
EOF
)
  out=$(print_panel_compose_summary "$sample")
  if printf '%s\n' "$out" | grep -Eq 'Downloading|Extracting|Download complete|Pull complete'; then
    echo "layer progress leaked: $out" >&2
    exit 1
  fi
  [[ $(printf '%s\n' "$out" | wc -l | tr -d ' ') == 6 ]]
  printf '%s\n' "$out" | grep -Fq 'Image ghcr.io/bblb-byte/flyx-bblb-panel-backend:1.0.0 Pulled'
  printf '%s\n' "$out" | grep -Fq 'Network flyx-bblb-network Created'
  printf '%s\n' "$out" | grep -Fq 'Container flyx-bblb-panel-backend Healthy'
  printf '%s\n' "$out" | grep -Fq 'ERROR example failure'
)

test_panel_new_install_defaults() (
  load_script panel_install.sh
  root=$(mktemp -d)
  trap 'rm -rf "$root"' EXIT
  cd "$root"
  printf 'JWT_SECRET=keep\n' > .env
  write_new_panel_identity
  [[ $(get_env_var PANEL_BACKEND_CONTAINER) == flyx-bblb-panel-backend ]]
  [[ $(get_env_var FLYX_BBLB_SQLITE_VOLUME) == flyx-bblb-sqlite-data ]]
  [[ $(get_env_var FLYX_BBLB_POSTGRES_VOLUME) == flyx-bblb-postgres-data ]]
  [[ $(get_env_var FLYX_BBLB_NETWORK) == flyx-bblb-network ]]
  [[ $(get_env_var JWT_SECRET) == keep ]]
)

test_panel_legacy_detection() (
  load_script panel_install.sh
  root=$(mktemp -d)
  trap 'rm -rf "$root"' EXIT
  cd "$root"
  unset PANEL_BACKEND_CONTAINER PANEL_DEPLOY_DIR
  fake_image=ghcr.io/kure29/flux-panel-backend:3.3.0
  docker() {
    [[ "$4" == flux-panel-backend ]] || return 1
    if [[ "$3" == '{{.Config.Image}}' ]]; then printf '%s\n' "$fake_image"; else printf '/flux-panel-backend\n'; fi
  }
  [[ $(detect_panel_backend) == flux-panel-backend ]]
  # flux-panel / FLVX run their own flux-panel-backend; it is not this panel.
  fake_image=ghcr.io/sagit-chu/flux-panel-backend:2.0
  [[ $(detect_panel_backend) == flyx-bblb-panel-backend ]]
  # Explicit configuration selects the requested installation when both exist.
  fake_image=ghcr.io/kure29/flux-panel-backend:3.3.0
  docker() {
    if [[ "$3" == '{{.Config.Image}}' ]]; then printf '%s\n' "$fake_image"; else printf '/%s\n' "$4"; fi
  }
  if detect_panel_backend >/dev/null; then exit 1; fi
  printf 'PANEL_BACKEND_CONTAINER=custom-backend\n' > .env
  [[ $(detect_panel_backend) == custom-backend ]]
  # Another panel's deployment files are never taken for ours.
  printf 'services:\n  backend:\n    image: ghcr.io/sagit-chu/flux-panel-backend:2.0\n' > docker-compose.yml
  ! is_flyx_bblb_deploy_dir .
  # Existing FLYX-derived owners remain detectable, but new installs always
  # write the FLYX-BBLB resource namespace.
  printf 'services:\n  backend:\n    image: ghcr.io/kure29/flux-panel-backend:3.3.0\n' > docker-compose.yml
  is_flyx_bblb_deploy_dir .
  is_flyx_bblb_image ghcr.io/bblb-byte/flyx-bblb-panel-backend:latest
  ! is_flyx_bblb_image ghcr.io/sagit-chu/flux-panel-backend:2.0
  write_new_panel_identity
  [[ $(get_env_var FLYX_BBLB_SQLITE_VOLUME) == flyx-bblb-sqlite-data ]]
  [[ $(get_env_var PANEL_BACKEND_CONTAINER) == flyx-bblb-panel-backend ]]
)

test_panel_install_dir_and_ports() (
  load_script panel_install.sh
  root=$(mktemp -d)
  trap 'rm -rf "$root"' EXIT
  # A new install never writes into another panel's directory.
  mkdir -p "$root/other"
  printf 'JWT_SECRET=theirs\n' > "$root/other/.env"
  printf 'services:\n  backend:\n    image: ghcr.io/sagit-chu/flux-panel-backend:2.0\n' > "$root/other/docker-compose.yml"
  if PANEL_DEPLOY_DIR="$root/other" prepare_panel_install_dir >/dev/null 2>&1; then exit 1; fi
  [[ $(cat "$root/other/.env") == JWT_SECRET=theirs ]]
  PANEL_DEPLOY_DIR="$root/new" prepare_panel_install_dir >/dev/null
  [[ "$(pwd -P)" == "$(cd "$root/new" && pwd -P)" ]]
  # Ports taken by another panel are skipped.
  port_in_use() { [[ "$1" == 6366 || "$1" == 6365 ]]; }
  [[ $(next_free_port 6366) == 6368 ]]
  [[ $(next_free_port 6365 6367) == 6369 ]]
  [[ $(read_panel_port 前端端口 6368 <<<$'6366\n' 2>/dev/null) == 6368 ]]
  # Port bindings with host IP (e.g. 127.0.0.1:6366 behind reverse proxy) are accepted.
  is_valid_port_binding 6366
  is_valid_port_binding 127.0.0.1:6366
  is_valid_port_binding 0.0.0.0:6365
  is_valid_port_binding '[::1]:6366'
  is_valid_port_binding '[2001:db8::1]:6365'
  ! is_valid_port_binding 0
  ! is_valid_port_binding 65536
  ! is_valid_port_binding 127.0.0.1:0
  ! is_valid_port_binding 127.0.0.1:65536
  ! is_valid_port_binding 256.0.0.1:6366
  ! is_valid_port_binding ::1:6366
  ! is_valid_port_binding '[1234]:6366'
  ! is_valid_port_binding 127.0.0.1:6366:80
  ! is_valid_port_binding invalid
  # validate_panel_update_environment accepts 127.0.0.1:6366 in .env.
  printf 'JWT_SECRET=test\nBACKEND_PORT=127.0.0.1:6365\nFRONTEND_PORT=127.0.0.1:6366\n' > "$root/new/.env"
  printf 'services: {}\n' > "$root/new/docker-compose.yml"
  run_panel_compose() { return 0; }
  validate_panel_update_environment
)

test_panel_https_setup() (
  load_script panel_install.sh
  root=$(mktemp -d)
  trap 'rm -rf "$root"' EXIT
  cd "$root"

  is_valid_https_domain panel.example.com
  is_valid_https_domain sub-1.panel.example.co.uk
  ! is_valid_https_domain ""
  ! is_valid_https_domain localhost
  ! is_valid_https_domain 1.2.3.4
  ! is_valid_https_domain https://panel.example.com
  ! is_valid_https_domain panel.example.com:443
  ! is_valid_https_domain panel.example.com/path

  [[ $(format_https_origin panel.example.com 443) == "https://panel.example.com" ]]
  [[ $(format_https_origin panel.example.com 8443) == "https://panel.example.com:8443" ]]
  [[ $(format_https_origin panel.example.com 127.0.0.1:8443) == "https://panel.example.com:8443" ]]
  [[ $(format_https_origin panel.example.com '[::1]:9443') == "https://panel.example.com:9443" ]]

  # Auto mode generates Caddyfile + docker-compose.override.yml and writes env vars.
  printf 'JWT_SECRET=test\nBACKEND_PORT=6365\nFRONTEND_PORT=6366\n' > .env
  write_panel_https_files auto panel.example.com admin@example.com 443 80 "" ""
  [[ $(get_env_var PANEL_HTTPS_ENABLED) == true ]]
  [[ $(get_env_var PANEL_HTTPS_MODE) == auto ]]
  [[ $(get_env_var PANEL_HTTPS_DOMAIN) == panel.example.com ]]
  [[ $(get_env_var PANEL_CADDY_CONTAINER) == flyx-bblb-panel-caddy ]]
  grep -Fq 'email admin@example.com' Caddyfile
  grep -Fq 'reverse_proxy frontend:80' Caddyfile
  grep -Fq '"80:80"' docker-compose.override.yml
  grep -Fq '"443:443"' docker-compose.override.yml
  if command -v docker >/dev/null && docker compose version >/dev/null 2>&1; then
    cp "$ROOT_DIR/docker-compose-v4.yml" docker-compose.yml
    docker compose --env-file .env -f docker-compose.yml -f docker-compose.override.yml config -q
  fi

  # Custom cert mode generates auto_https off, cert bind mounts, and custom port.
  write_panel_https_files custom panel.example.com "" 127.0.0.1:8443 "" /etc/ssl/cert.pem /etc/ssl/key.pem
  [[ $(get_env_var PANEL_HTTPS_MODE) == custom ]]
  [[ $(get_env_var PANEL_HTTPS_PORT) == 127.0.0.1:8443 ]]
  grep -Fq 'auto_https off' Caddyfile
  grep -Fq 'tls /etc/caddy/certs/fullchain.pem /etc/caddy/certs/privkey.pem' Caddyfile
  grep -Fq '"/etc/ssl/cert.pem:/etc/caddy/certs/fullchain.pem:ro"' docker-compose.override.yml
  grep -Fq '"127.0.0.1:8443:443"' docker-compose.override.yml
  if command -v docker >/dev/null && docker compose version >/dev/null 2>&1; then
    docker compose --env-file .env -f docker-compose.yml -f docker-compose.override.yml config -q
  fi

  remove_env_var .env PANEL_HTTPS_ENABLED
  [[ -z $(get_env_var PANEL_HTTPS_ENABLED) ]]
)

test_agent_installation_identity
test_version_precedence
test_panel_compose_output_summary
test_panel_new_install_defaults
test_panel_legacy_detection
test_panel_install_dir_and_ports
test_panel_https_setup
# Compose config renders locally; it does not contact Docker or start containers.
if command -v docker >/dev/null && python3 --version >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
  python3 - "$ROOT_DIR" <<'PYCOMPOSE'
import json, os, pathlib, subprocess, sys, tempfile
root=pathlib.Path(sys.argv[1])
env={k:v for k,v in os.environ.items() if not k.startswith(('FLYX_BBLB_','FLUX_','FLVX_','PANEL_','POSTGRES_','COMPOSE_'))}
base='JWT_SECRET=test-only\nBACKEND_PORT=6365\nFRONTEND_PORT=6366\n'
with tempfile.TemporaryDirectory(prefix='flyx-bblb-compose-') as tmp:
 tmp=pathlib.Path(tmp)
 def render(path, values):
  e=tmp/'fixture.env';e.write_text(values)
  return json.loads(subprocess.check_output(['docker','compose','--env-file',str(e),'-f',str(path),'config','--format','json'],env=env,text=True))
 for name in ['docker-compose-v4.yml','docker-compose-v6.yml']:
  out=render(root/name,base)
  assert out['services']['backend']['container_name']=='flyx-bblb-panel-backend'
  assert out['services']['frontend']['container_name']=='flyx-bblb-panel-frontend'
  assert out['services']['postgres']['container_name']=='flyx-bblb-panel-postgres'
  assert out['services']['backend']['image']=='ghcr.io/bblb-byte/flyx-bblb-panel-backend:latest'
  assert out['services']['frontend']['image']=='ghcr.io/bblb-byte/flyx-bblb-panel-frontend:latest'
  assert out['volumes']['flyx_bblb_sqlite']['name']=='flyx-bblb-sqlite-data'
  assert out['volumes']['flyx_bblb_postgres']['name']=='flyx-bblb-postgres-data'
  assert list(out['networks'])==['flyx-bblb-network']
  assert [x['name'] for x in out['networks'].values()]==['flyx-bblb-network']
  assert out['services']['backend']['environment']['FLYX_BBLB_VERSION']=='dev'
  new=render(root/name,base+'FLYX_BBLB_VERSION=1.0.0\nFLYX_BBLB_WEBAUTHN_ORIGIN=https://panel.example.com\n')
  assert new['services']['backend']['image']=='ghcr.io/bblb-byte/flyx-bblb-panel-backend:1.0.0'
  assert new['services']['frontend']['image']=='ghcr.io/bblb-byte/flyx-bblb-panel-frontend:1.0.0'
  assert new['services']['backend']['environment']['FLYX_BBLB_WEBAUTHN_ORIGIN']=='https://panel.example.com'
print('IPv4/IPv6 Compose: FLYX-BBLB namespace and environment passed')
PYCOMPOSE
fi
echo 'Project identity compatibility tests passed'

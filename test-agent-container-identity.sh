#!/usr/bin/env bash
set -euo pipefail
ROOT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
fixture=$(mktemp -d)
trap 'rm -rf "$fixture"' EXIT
mkdir -p "$fixture/current"
cat > "$fixture/agent" <<'EOF'
#!/bin/sh
echo image-binary
pwd
EOF
chmod +x "$fixture/agent"

run_agent() {
  docker run --rm \
    -v "$ROOT_DIR/go-gost/docker/entrypoint.sh:/entrypoint.sh:ro" \
    -v "$fixture/agent:/usr/local/bin/flyx-bblb-agent:ro" \
    -e FLYX_BBLB_AGENT_IMAGE_VERSION="${image_version:-next}" \
    "$@" alpine:3.22 sh /entrypoint.sh
}

out=$(run_agent -v "$fixture/current:/etc/flyx-bblb-agent")
[[ "$out" == $'image-binary\n/etc/flyx-bblb-agent' ]]
[[ -x "$fixture/current/flyx-bblb-agent" ]]

# Persistent state survives container restarts.
printf '{"secret":"keep"}\n' > "$fixture/current/config.json"
printf '{"epoch":"keep"}\n' > "$fixture/current/nft.json"
out=$(run_agent -v "$fixture/current:/etc/flyx-bblb-agent")
[[ "$out" == $'image-binary\n/etc/flyx-bblb-agent' ]]
[[ $(cat "$fixture/current/config.json") == '{"secret":"keep"}' ]]
[[ $(cat "$fixture/current/nft.json") == '{"epoch":"keep"}' ]]

# An in-panel upgrade survives a restart of the same image.
docker run --rm -v "$fixture/current:/etc/flyx-bblb-agent" alpine:3.22 \
  sh -c 'printf "#!/bin/sh\necho self-updated\n" > /etc/flyx-bblb-agent/flyx-bblb-agent'
out=$(run_agent -v "$fixture/current:/etc/flyx-bblb-agent")
[[ "$out" == self-updated ]]
# Changing or rolling back the image version restores that image's binary.
image_version=previous
out=$(run_agent -v "$fixture/current:/etc/flyx-bblb-agent")
[[ "$out" == $'image-binary\n/etc/flyx-bblb-agent' ]]

echo 'FLYX-BBLB agent container identity and persistent state tests passed'

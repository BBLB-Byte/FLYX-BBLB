#!/bin/sh
# Runs the agent from the data volume so the panel's one-click upgrade
# survives restarts. A newly pulled image (different version) puts its own
# binary back in place.
set -e

DATA_DIR=${FLYX_BBLB_AGENT_DATA_DIR:-/etc/flyx-bblb-agent}
AGENT_NAME=flyx-bblb-agent
BIN="$DATA_DIR/$AGENT_NAME"
IMAGE_VERSION=${FLYX_BBLB_AGENT_IMAGE_VERSION:-dev}
MARK="$DATA_DIR/.image_version"

mkdir -p "$DATA_DIR"
cd "$DATA_DIR"

if [ ! -x "$BIN" ] || [ "$(cat "$MARK" 2>/dev/null)" != "$IMAGE_VERSION" ]; then
  cp /usr/local/bin/flyx-bblb-agent "$BIN.new"
  chmod 755 "$BIN.new"
  mv "$BIN.new" "$BIN"
  echo "$IMAGE_VERSION" > "$MARK.new"
  mv "$MARK.new" "$MARK"
fi

[ -f gost.json ] || echo '{}' > gost.json
chmod 600 gost.json

# Crashing helpers (nft, kernels) would otherwise write core files into the
# data directory on hosts with a relative core_pattern.
ulimit -c 0

exec "$BIN" "$@"

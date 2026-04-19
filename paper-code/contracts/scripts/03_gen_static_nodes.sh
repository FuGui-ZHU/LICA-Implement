#!/bin/bash
# Build static-nodes.json from key.pub files.
set -e

PROJECT_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NETWORK="$PROJECT_ROOT/network"
NODE_COUNT=4
BASE_IP_PREFIX="172.20.0"
BASE_IP_OFFSET=11
BASE_P2P_PORT=30303

for i in $(seq 1 $NODE_COUNT); do
  if [ ! -f "$NETWORK/node${i}/data/key.pub" ]; then
    echo "Error: missing node${i}/data/key.pub. Run scripts/02_setup_network.sh first."
    exit 1
  fi
done

echo "==> Build static-nodes.json..."
echo ""

ENODES=()

for i in $(seq 1 $NODE_COUNT); do
  PUB_KEY=$(cat "$NETWORK/node${i}/data/key.pub")
  PUB_KEY="${PUB_KEY#0x}"
  IP="${BASE_IP_PREFIX}.$((BASE_IP_OFFSET + i - 1))"
  PORT=$((BASE_P2P_PORT + i - 1))
  ENODE="enode://${PUB_KEY}@${IP}:${PORT}"
  ENODES+=("$ENODE")
  echo "  node${i}: enode://...${PUB_KEY: -8}@${IP}:${PORT}"
done

echo ""

{
  echo "["
  for i in $(seq 0 $((NODE_COUNT - 1))); do
    if [ $i -lt $((NODE_COUNT - 1)) ]; then
      echo "  \"${ENODES[$i]}\","
    else
      echo "  \"${ENODES[$i]}\""
    fi
  done
  echo "]"
} > "$NETWORK/static-nodes.json"

echo "==> Wrote $NETWORK/static-nodes.json"

for i in $(seq 1 $NODE_COUNT); do
  cp "$NETWORK/static-nodes.json" "$NETWORK/node${i}/data/static-nodes.json"
  echo "    -> node${i}/data/static-nodes.json"
done

echo ""
echo "==> Done."
echo "Next: docker compose up -d"

#!/bin/bash
# Generate QBFT node keys and genesis.json.
set -e

PROJECT_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NETWORK_DIR="$PROJECT_ROOT/network"
CONFIG_FILE="$NETWORK_DIR/config/qbftConfigFile.json"
OUTPUT_DIR="$NETWORK_DIR/.generated"

echo "==> Clean old generated files..."
rm -rf "$OUTPUT_DIR"

echo "==> Start a temporary Besu container..."
CID=$(docker create hyperledger/besu:latest sleep 999)
docker start "$CID" > /dev/null

cleanup() {
  echo "==> Remove the temporary container..."
  docker rm -f "$CID" > /dev/null 2>&1 || true
}
trap cleanup EXIT

echo "==> Copy the config into the container..."
docker exec "$CID" mkdir -p /config
docker cp "$CONFIG_FILE" "$CID:/config/qbftConfigFile.json"

echo "==> Generate QBFT keys and genesis.json..."
docker exec "$CID" /opt/besu/bin/besu operator generate-blockchain-config \
  --config-file=/config/qbftConfigFile.json \
  --to=/output \
  --private-key-file-name=key \
  --public-key-file-name=key.pub

echo "==> Copy generated files back..."
mkdir -p "$OUTPUT_DIR"
docker cp "$CID:/output/." "$OUTPUT_DIR/"

echo ""
echo "==> Done. Output:"
ls -la "$OUTPUT_DIR/"
echo ""
echo "Key folders:"
ls "$OUTPUT_DIR/keys/"
echo ""
echo "Next: bash scripts/02_setup_network.sh"

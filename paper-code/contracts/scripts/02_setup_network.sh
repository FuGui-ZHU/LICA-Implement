#!/bin/bash
set -e

PROJECT_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
GENERATED="$PROJECT_ROOT/network/.generated"
NETWORK="$PROJECT_ROOT/network"

if [ ! -d "$GENERATED" ] || [ ! -f "$GENERATED/genesis.json" ]; then
  echo "Error: generated files not found. Run bash scripts/01_generate_keys.sh first."
  exit 1
fi

echo "==> Copy genesis.json..."
cp "$GENERATED/genesis.json" "$NETWORK/genesis.json"
echo "    -> $NETWORK/genesis.json"

echo ""
echo "==> Copy node keys into network folders..."

# Address folders are sorted by name.
ADDR_DIRS=($(ls "$GENERATED/keys/"))
COUNT=${#ADDR_DIRS[@]}

if [ "$COUNT" -ne 4 ]; then
  echo "Error: expected 4 key folders, found $COUNT."
  exit 1
fi

echo "Found $COUNT key folders:"
for i in "${!ADDR_DIRS[@]}"; do
  echo "  node$((i+1)): ${ADDR_DIRS[$i]}"
done
echo ""

for i in $(seq 1 4); do
  DIR="$NETWORK/node${i}/data"
  mkdir -p "$DIR"
  SRC="$GENERATED/keys/${ADDR_DIRS[$((i-1))]}"
  cp "$SRC/key"     "$DIR/key"
  cp "$SRC/key.pub" "$DIR/key.pub"
  chmod 600 "$DIR/key"
  chmod 644 "$DIR/key.pub"
  echo "  node${i}: copied key for ${ADDR_DIRS[$((i-1))]}"
done

echo ""
echo "==> Done."
echo "Next: bash scripts/03_gen_static_nodes.sh"

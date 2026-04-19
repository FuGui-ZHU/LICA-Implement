# Paper Code

This folder contains the cleaned paper artifact.

- `bft-experiment/`: QBFT experiment code in Go
- `contracts/`: Besu + Hardhat contract experiment
- `overhead-experiment/`: Python scripts for communication and computational overhead

## Quick Start

```bash
cd bft-experiment
go test ./...
go run ./cmd/qbftsim
go run ./cmd/qbftplotdata
```

```bash
cd ../contracts
bash scripts/01_generate_keys.sh
bash scripts/02_setup_network.sh
bash scripts/03_gen_static_nodes.sh
docker compose up -d

cd hardhat
npm install
cp .env.example .env
# fill local private keys in .env
npm run compile
npm run test
```

```bash
cd ../../overhead-experiment
uv sync
uv run python ABB10/ABB10.py
uv run python communication-cost/Comparison_of_communication_cost.py
uv run python computational-cost/LICADA/LICA_Simulation.py
```

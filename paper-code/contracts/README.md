# Contract Experiment

This module measures the on-chain cost of a lightweight lattice-signature verification design on a 4-node Besu QBFT network.

## Layout

- `docker-compose.yml`: 4-node Besu network
- `network/`: source config and generated network files
- `scripts/`: network setup scripts
- `hardhat/`: contract, tests, and benchmark scripts

## Run

```bash
bash scripts/01_generate_keys.sh
bash scripts/02_setup_network.sh
bash scripts/03_gen_static_nodes.sh
docker compose up -d
```

```bash
cd hardhat
npm install
cp .env.example .env
# fill local private keys in .env
npm run compile
npm run test
npm run deploy:smart
npm run gas:measure
npm run benchmark:smart
npm run analyze
```

## Notes

- Heavy crypto work is off-chain.
- The contract only keeps light checks and events.
- Old results and plots were removed.
- Do not commit generated keys or `.env`.

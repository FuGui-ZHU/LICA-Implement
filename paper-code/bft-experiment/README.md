# BFT Experiment

Go implementation of a QBFT-style BFT experiment for safety, liveness, throughput, and latency.

## Run

```bash
go test ./...
go run ./cmd/qbftsim
go run ./cmd/qbftplotdata
```

## Layout

- `cmd/`: CLI entry points
- `internal/qbft/`: protocol logic
- `internal/sim/`: simulation engine
- `internal/report/`: report writers
- `internal/export/`: export workflow
- `tests/`: integration tests

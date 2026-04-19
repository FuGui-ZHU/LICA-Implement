# Overhead Experiment

Scripts for communication and computational overhead experiments.

## Files

- `ABB10/ABB10.py`: ABB10 overhead model
- `computational-cost/`: computational overhead scripts kept from the original experiment set
- `communication-cost/Comparison_of_communication_cost.py`: communication cost comparison

## Run

```bash
uv sync
uv run python ABB10/ABB10.py
uv run python communication-cost/Comparison_of_communication_cost.py
```

Run any computational-cost script directly as needed, for example:

```bash
uv run python computational-cost/LICADA/LICA_Simulation.py
```

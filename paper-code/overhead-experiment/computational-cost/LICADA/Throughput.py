"""
LICADA End-to-End Throughput Analysis — Scenario 3
====================================================
Fixed N=16, bit=2000, varying concurrency Q ∈ {100, 200, 400, 600, 800}

Throughput definition: TPS = Q / (total_latency_ms / 1000)

Why Scenario 1 and Scenario 2 are excluded:
  - Scenario 1 (varying node count N, Q=1):
    Since Q is fixed at 1, the numerator is always 1, so TPS is entirely
    determined by the reciprocal of latency. The total latency difference
    across node scales only appears in the BFT term, with variation under 15%,
    resulting in TPS always fluctuating in a narrow range of 0.17~0.19 tx/s
    — unable to reflect the actual impact of node scale on system throughput.

  - Scenario 2 (varying plaintext size bit, Q=1):
    SE/SD symmetric encryption overhead accounts for less than 0.01% of BFT
    latency (531ms). Increasing plaintext from 2000bit to 16000bit contributes
    almost nothing to total latency, so the TPS curve is nearly flat with no
    analytical value.

  - Scenario 3 (varying concurrency Q):
    Q simultaneously affects the numerator and BFT dynamic latency, producing
    a clear rise-then-plateau pattern in TPS. At Q=800 it hits the SC ceiling
    (27 TPS). This is the only scenario that simultaneously demonstrates BFT
    batching benefits, sub-linear latency growth, and the SC ceiling constraint.
"""

import numpy as np

# ── Terminal styles ───────────────────────────────────────────────────────
RST    = "\033[0m"
BOLD   = "\033[1m"
CYAN   = "\033[96m"
GREEN  = "\033[92m"
YELLOW = "\033[93m"
RED    = "\033[91m"
GREY   = "\033[90m"

# ── Raw data ──────────────────────────────────────────────────────────────
SC_CEILING = 27.0

# Base computational overhead parameters (unit: ms)
AE     = (11.7274, 0.9592)
AD     = (0.3497,  0.0681)
S      = (1.4827,  0.0528)
H_mean, H_std = 0.3, 0.02
SE     = (0.009578, 0.004721)   # fixed at bit=2000
SD     = (0.009338, 0.001633)
BFT_16 = (531.004,  0.5254)     # fixed baseline at N=16

# Scenario 3: Q → BFT dynamic latency (measured)
BFT_Q = {
    100: 553.5,
    200: 1062.0,
    400: 1986.4,
    600: 3190.9,
    800: 3636.5,
}

def calc_latency(Q, bft_dyn_mean):
    """Compute total latency mean and standard deviation (ms) under Q concurrent requests"""
    scale    = bft_dyn_mean / BFT_16[0]
    bft_std  = BFT_16[1] * scale
    mean = (3*S[0] + 3*Q*H_mean + 7*bft_dyn_mean + 3*BFT_16[0]
            + 2*AE[0] + 2*SE[0] + 2*AD[0] + 2*SD[0])
    var  = (3*S[1]**2 + 3*Q*H_std**2 + 7*bft_std**2 + 3*BFT_16[1]**2
            + 2*AE[1]**2 + 2*SE[1]**2 + 2*AD[1]**2 + 2*SD[1]**2)
    return mean, np.sqrt(var)

def tps_bar(tps, ceiling, width=24):
    ratio  = min(tps / ceiling, 1.0)
    filled = round(ratio * width)
    empty  = width - filled
    if ratio < 0.6:   color = GREEN
    elif ratio < 0.9: color = YELLOW
    else:             color = RED
    return f"{color}{'█'*filled}{'░'*empty}{RST}"

def tps_color(tps, ceiling):
    ratio = tps / ceiling
    if ratio < 0.6:   return GREEN
    elif ratio < 0.9: return YELLOW
    else:             return RED

# ── Main output ───────────────────────────────────────────────────────────
def run():
    W = 78
    print(f"\n{BOLD}{CYAN}{'═'*W}{RST}")
    print(f"{BOLD}{CYAN}  LICADA  │  End-to-End Throughput  (Scenario 3){RST}")
    print(f"{BOLD}{CYAN}  Fixed: N=16, bit=2000  │  Varying: Q (parallel requests){RST}")
    print(f"{BOLD}{CYAN}  Formula: TPS = Q / (total_latency_ms / 1000){RST}")
    print(f"{BOLD}{CYAN}{'═'*W}{RST}\n")

    # ── Why Scenario 1 & 2 are excluded ─────────────────────────────────
    print(f"{BOLD}  Why Scenario 1 & 2 are excluded:{RST}")
    print(f"  {GREY}{'─'*W}{RST}")
    reasons = [
        ("Scenario 1 (vary N)",
         "Q=1 fixed, TPS ≈ 1/latency; latency differences across N values <15%,",
         "TPS stays in narrow band 0.17~0.19 tx/s; curve nearly flat, no analytical value."),
        ("Scenario 2 (vary bit)",
         "SE/SD overhead <0.01% of total latency; plaintext from 2000→16000 bit",
         "has negligible impact on TPS; curve shows no substantive change."),
    ]
    for title, line1, line2 in reasons:
        print(f"  {YELLOW}✗{RST} {BOLD}{title}{RST}")
        print(f"    {GREY}{line1}{RST}")
        print(f"    {GREY}{line2}{RST}")
    print()

    # ── Table header ──────────────────────────────────────────────────────
    print(f"  {BOLD}{'Q':<8} {'Latency(ms)':<16} {'±Std':<12} "
          f"{'Raw TPS':<12} {'Eff TPS':<10} "
          f"{'vs SC ceiling':<28} {'Note'}{RST}")
    print(f"  {GREY}{'─'*W}{RST}")

    results = []
    for Q, bft_dyn in BFT_Q.items():
        lat_m, lat_s = calc_latency(Q, bft_dyn)
        raw_tps  = Q / (lat_m / 1000)
        eff_tps  = min(raw_tps, SC_CEILING)
        sc_ratio = raw_tps / SC_CEILING

        bar   = tps_bar(raw_tps, SC_CEILING)
        color = tps_color(raw_tps, SC_CEILING)

        if raw_tps >= SC_CEILING:
            note = f"{RED}SC CEILING HIT{RST}"
        elif sc_ratio >= 0.9:
            note = f"{YELLOW}approaching limit{RST}"
        else:
            note = f"{GREEN}BFT bottleneck{RST}"

        print(f"  {BOLD}{Q:<8}{RST} {lat_m:<16.2f} ±{lat_s:<10.4f} "
              f"{color}{raw_tps:<12.3f}{RST} {color}{eff_tps:<10.3f}{RST} "
              f"{bar}  {note}")

        results.append((Q, lat_m, raw_tps, eff_tps, sc_ratio))

    print(f"  {GREY}{'─'*W}{RST}")
    print(f"  {GREY}SC ceiling = {SC_CEILING} TPS  │  "
          f"Eff TPS = min(Raw TPS, SC ceiling){RST}\n")

    # ── Increment analysis ────────────────────────────────────────────────
    print(f"{BOLD}  Throughput Increment Analysis  (ΔQ → ΔTPS){RST}")
    print(f"  {GREY}{'─'*W}{RST}")
    print(f"  {BOLD}{'Transition':<16} {'ΔTPS':<12} {'Latency growth':<18} {'TPS growth'}{RST}")
    print(f"  {GREY}{'─'*W}{RST}")

    for i in range(1, len(results)):
        q0, lat0, tps0, _, _ = results[i-1]
        q1, lat1, tps1, _, _ = results[i]
        delta_tps = tps1 - tps0
        lat_growth = (lat1 - lat0) / lat0 * 100
        tps_growth = delta_tps / tps0 * 100
        color = GREEN if delta_tps > 0 else RED
        print(f"  Q={q0}→Q={q1:<8}  "
              f"{color}{delta_tps:+.3f} tx/s{RST}    "
              f"latency +{lat_growth:.1f}%{'':<6}  "
              f"{color}TPS {tps_growth:+.1f}%{RST}")

  

if __name__ == "__main__":
    run()

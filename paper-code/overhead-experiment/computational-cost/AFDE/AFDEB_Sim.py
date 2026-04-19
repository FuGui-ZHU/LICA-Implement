"""
AFDE (Atomic and Fair Data Exchange via Blockchain) — Full Protocol Simulation
==============================================================================
Based on: Tas et al., CCS'24 "Atomic and Fair Data Exchange via Blockchain"

Protocol flow (Figure 1 + Section 4.2 + VECK Figure 2):
  Step 1 : Server posts vk on-chain            [ECC scalar mul × 1]
  Step 2 : Server sends encrypted data + proof  [VECK Enc = k×ℓ G1_muls + KZG_Open + π_LIN + π_DLeq + range_proof]
  Step 3 : Client locks payment (Verct)         [VECK Verct = pairing×2 + MSM over k×ℓ G1 pts + π checks]
  Step 4 : Server posts sk on-chain             [scalar transfer, cost ≈ hash + 1 scalar check]
  Step 5 : Client reads sk, decrypts            [k×ℓ G1 muls + baby-step-giant-step per chunk]
  (Dispute/passive path is embedded in BFT rounds between domains)

BLS12-381 operation timing reference (from literature & benchmarks):
  G1 scalar multiplication  :  ~1.2 ms   (consumer CPU, single-thread)
  G2 scalar multiplication  :  ~2.5 ms
  Pairing e(G1,G2)          : ~10.0 ms
  MSM  (multi-scalar-mul)   :  n_points × 0.6 ms  (Pippenger speedup ≈ 2×)
  KZG Open (degree-d poly)  :  d × 0.9 ms  (FFT-based quotient)
  KZG Verify (single)       :  2 × pairing  = 20.0 ms
  Hash-to-G1                :  ~1.8 ms
  SHA-256 / Fiat-Shamir     :  ~0.001 ms  (negligible)
  ECDSA sign/verify         :  ~0.5 ms  (secp256k1, for on-chain tx sig)

VECK-ElGamal parameters (Figure 2, k=8 chunks per BLS Fp element):
  ℓ+1 : number of field elements = ceil(plaintext_bits / 255)
  k   : chunks per element = 8  (each chunk ~ 32 bits, brute-forceable)
  Encryption produces (ℓ+1)×k  G1 ciphertexts
  Proof π = (C_α[G1], π_α[G1_KZG], π_LIN[2×Fp], π_DLeq[2×Fp], π_range[2×G1])
  Decryption: k×(ℓ+1) G1 scalar muls + BSGS per chunk

BFT timing (empirically given, per consensus round):
  nodes→(mean_ms, std_ms):
    4  → (131.99, 4.37)
    8  → (155.60, 0.81)
   12  → (182.16, 0.50)
   16  → (531.00, 0.53)
   20  → (837.84, 0.16)

Protocol BFT round structure (from SSCDS paper, which AFDE is compared to):
  Policy registration  : 3 BFT rounds (CB, CA, CB)
  Data sharing (opt.)  : 1 BFT round
  Passive path         : 2 BFT rounds + 1 SC execution + up to 18 steps
  AFDE itself uses no BFT (it's a 3-round client-server protocol with SC),
  but for a fair end-to-end comparison including the dispute path we model:
    - 1 BFT round for access policy agreement (domain committee)
    - 1 BFT round for access certificate generation
    - Passive/dispute path: 2 additional BFT rounds + SC arbiter
"""

import numpy as np
import time
import statistics
import math

RNG = np.random.default_rng(2024)

# ─────────────────────────────────────────────────────────────────────────────
# BLS12-381 primitive costs (ms, mean ± std based on literature benchmarks)
# We add small Gaussian jitter to simulate real timing variance.
# ─────────────────────────────────────────────────────────────────────────────
class BLS12Ops:
    """Cost model for BLS12-381 operations (in milliseconds)."""

    # Single-operation costs (mean, cv = coeff_of_variation for jitter)
    G1_MUL_MS   = 1.20    # G1 scalar multiplication
    G2_MUL_MS   = 2.50    # G2 scalar multiplication
    PAIRING_MS  = 10.00   # one Miller loop + final exponentiation
    HASH_G1_MS  = 1.80    # hash-to-curve G1
    KZG_OPEN_BASE_MS = 0.9  # per degree coefficient in quotient poly
    MSM_SPEEDUP = 2.0       # Pippenger speedup factor for n>8 pts
    BSGS_MS     = 0.35      # baby-step-giant-step per 32-bit chunk
    HASH_MS     = 0.001     # SHA-256 (negligible)
    ECDSA_MS    = 0.50      # ECDSA sign or verify (on-chain tx)
    SC_EXEC_MS  = 5.00      # smart contract execution (Ethereum avg)

    CV = 0.04   # 4% coefficient of variation for all ops

    @staticmethod
    def _jitter(mean: float, n: int = 1) -> float:
        """Sample n ops with Gaussian jitter, return total."""
        if n == 0:
            return 0.0
        std = mean * BLS12Ops.CV
        return float(np.sum(RNG.normal(mean, std, size=n).clip(mean * 0.5)))

    @staticmethod
    def g1_mul(n: int = 1) -> float:
        return BLS12Ops._jitter(BLS12Ops.G1_MUL_MS, n)

    @staticmethod
    def g2_mul(n: int = 1) -> float:
        return BLS12Ops._jitter(BLS12Ops.G2_MUL_MS, n)

    @staticmethod
    def pairing(n: int = 1) -> float:
        return BLS12Ops._jitter(BLS12Ops.PAIRING_MS, n)

    @staticmethod
    def msm_g1(n_pts: int) -> float:
        """Multi-scalar multiplication: Pippenger gives ~2× speedup for n>8."""
        if n_pts <= 1:
            return BLS12Ops._jitter(BLS12Ops.G1_MUL_MS, n_pts)
        speedup = BLS12Ops.MSM_SPEEDUP if n_pts >= 8 else 1.2
        mean_total = n_pts * BLS12Ops.G1_MUL_MS / speedup
        std = mean_total * BLS12Ops.CV
        return float(max(0.0, RNG.normal(mean_total, std)))

    @staticmethod
    def kzg_open(poly_degree: int) -> float:
        mean = poly_degree * BLS12Ops.KZG_OPEN_BASE_MS
        std = mean * BLS12Ops.CV
        return float(max(0.0, RNG.normal(mean, std)))

    @staticmethod
    def kzg_verify() -> float:
        """KZG single-point verification = 2 pairings."""
        return BLS12Ops.pairing(2)

    @staticmethod
    def hash_g1(n: int = 1) -> float:
        return BLS12Ops._jitter(BLS12Ops.HASH_G1_MS, n)

    @staticmethod
    def bsgs(n_chunks: int) -> float:
        return BLS12Ops._jitter(BLS12Ops.BSGS_MS, n_chunks)

    @staticmethod
    def ecdsa(n: int = 1) -> float:
        return BLS12Ops._jitter(BLS12Ops.ECDSA_MS, n)

    @staticmethod
    def sc_exec(n: int = 1) -> float:
        return BLS12Ops._jitter(BLS12Ops.SC_EXEC_MS, n)


# ─────────────────────────────────────────────────────────────────────────────
# BFT consensus cost (empirically given)
# ─────────────────────────────────────────────────────────────────────────────
BFT_PARAMS = {
    4:  (131.9901, 4.37371),
    8:  (155.5964, 0.80997),
    12: (182.1580, 0.50013),
    16: (531.0040, 0.52543),
    20: (837.8410, 0.15965),
}

def bft_round(n_nodes: int) -> float:
    """One BFT consensus round cost (ms)."""
    mean, std = BFT_PARAMS[n_nodes]
    return float(max(0.0, RNG.normal(mean, std)))


# ─────────────────────────────────────────────────────────────────────────────
# Protocol parameters
# ─────────────────────────────────────────────────────────────────────────────
BITS_PER_FP   = 255    # BLS12-381 Fp element encodes ~255 bits of data
CHUNKS_K      = 8      # k=8 chunks per Fp element (ElGamal range trick)
BITS_PER_CHUNK = BITS_PER_FP // CHUNKS_K   # ~32 bits per chunk


def num_field_elements(plaintext_bits: int) -> int:
    """Number of BLS12-381 Fp elements needed to encode the plaintext."""
    return math.ceil(plaintext_bits / BITS_PER_FP)


# ─────────────────────────────────────────────────────────────────────────────
# AFDE Protocol Steps (Section 4.2, Figure 1, Figure 2)
# ─────────────────────────────────────────────────────────────────────────────

def step1_server_post_vk() -> dict:
    """
    Step 1: Server posts verification key vk = h^s to smart contract.
    Cost: 1 G1 scalar mul (compute vk) + 1 ECDSA (on-chain tx) + SC exec.
    """
    costs = {
        "G1_mul":   BLS12Ops.g1_mul(1),       # vk = h^s
        "ECDSA":    BLS12Ops.ecdsa(1),         # sign tx
        "SC_exec":  BLS12Ops.sc_exec(1),       # contract deployment / call
    }
    costs["total"] = sum(costs.values())
    return costs


def step2_server_enc_and_prove(n_fp_elems: int) -> dict:
    """
    Step 2: Server runs VECK Enc (Figure 2) and sends (ct, π) to client.

    VECK Enc operations for ℓ+1 field elements, k=8 chunks each:
      (a) Sample sk=s, compute vk=h^s            : 1 G1_mul
      (b) Compute k×(ℓ+1) ciphertexts ct_{i,j} = h_{i,j}^s · g^{φ(i)_j}
                                                  : 2×k×(ℓ+1) G1_muls
          (one for h_{i,j}^s, one for g^{φ(i)_j}, then point-add is negligible)
      (c) Fiat-Shamir challenge α = H(C_φ, ct…)  : 1 hash (negligible)
      (d) Compute C_α = g^{φ(α)+s(τ−α)}         : 1 KZG_open(ℓ) [quotient poly]
                                                  + 1 G1_mul (blinding)
      (e) Opening proof π_α = Open(crs,α,φ−s·X)  : 1 KZG_open(ℓ)
      (f) π_LIN proof (Schnorr on C_α, vk)       : 2 G1_muls + 2 hash
      (g) Compute Q = Π h_{i}^{L_{i,ℓ}(α)}      : MSM over (ℓ+1) G1 pts
      (h) π_DLeq proof (Chaum-Pedersen on Q,h)   : 2 G1_muls
      (i) Range proofs π_range (batched, 2 G1)    : 2 G1_muls
    """
    ell = n_fp_elems        # ℓ+1 field elements (0-indexed ℓ means ℓ+1 pts)
    k   = CHUNKS_K

    n_ct_muls   = 2 * k * ell          # ciphertexts: h^s and g^m per chunk
    kzg_degree  = ell                   # polynomial degree ≈ ℓ

    costs = {
        "vk_keygen_G1_mul":   BLS12Ops.g1_mul(1),
        "ct_G1_muls":         BLS12Ops.g1_mul(n_ct_muls),
        "C_alpha_KZG_open":   BLS12Ops.kzg_open(kzg_degree),
        "C_alpha_G1_blind":   BLS12Ops.g1_mul(1),
        "pi_alpha_KZG_open":  BLS12Ops.kzg_open(kzg_degree),
        "pi_LIN_G1_muls":     BLS12Ops.g1_mul(2),
        "Q_MSM_G1":           BLS12Ops.msm_g1(ell),
        "pi_DLeq_G1_muls":    BLS12Ops.g1_mul(2),
        "pi_range_G1_muls":   BLS12Ops.g1_mul(2),
        "hash_G1_gen":        BLS12Ops.hash_g1(ell + 1),   # hash-to-curve for h_i
    }
    costs["total"] = sum(costs.values())
    return costs


def step3_client_verct(n_fp_elems: int) -> dict:
    """
    Step 3: Client runs Verct (Figure 2) and locks payment.

    Verct operations:
      (1) Verify π_LIN for C_α : 2 G1_muls + equality check
      (2) Recompute Fiat-Shamir α
      (3) Verify KZG opening π_α : e(C_φ/C_α, g2) = e(π_α, g2^{τ−α}) → 2 pairings
      (4) Compute Q (same as enc step g)         : MSM over (ℓ+1) G1 pts
      (5) Compute ct* = Π ct_i^{L_{i,ℓ}(α)}     : MSM over k×(ℓ+1) G1 pts
      (6) Verify π_DLeq                          : 2 G1_muls + 2 hash
      (7) Verify range proofs                    : 2 pairings (batched)
      (8) Lock payment (ECDSA + SC call)
    """
    ell = n_fp_elems
    k   = CHUNKS_K

    costs = {
        "pi_LIN_verify_G1":    BLS12Ops.g1_mul(2),
        "pi_alpha_2_pairings": BLS12Ops.pairing(2),
        "Q_MSM_G1":            BLS12Ops.msm_g1(ell),
        "ct_star_MSM_G1":      BLS12Ops.msm_g1(k * ell),
        "pi_DLeq_verify_G1":   BLS12Ops.g1_mul(2),
        "pi_range_2_pairings": BLS12Ops.pairing(2),
        "lock_payment_ECDSA":  BLS12Ops.ecdsa(1),
        "lock_payment_SC":     BLS12Ops.sc_exec(1),
    }
    costs["total"] = sum(costs.values())
    return costs


def step4_server_post_sk() -> dict:
    """
    Step 4: Server posts sk=s to smart contract.
    SC verifies vk = h^sk → 1 G1_mul + 1 ECDSA + SC exec.
    """
    costs = {
        "SC_verify_G1_mul":  BLS12Ops.g1_mul(1),   # h^sk check
        "ECDSA":             BLS12Ops.ecdsa(1),
        "SC_exec":           BLS12Ops.sc_exec(1),
    }
    costs["total"] = sum(costs.values())
    return costs


def step5_client_decrypt(n_fp_elems: int) -> dict:
    """
    Step 5: Client decrypts using sk.
    For each ct_{i,j} = h_{i,j}^s · g^{φ(i)_j}:
      Recover g^{φ(i)_j} = ct_{i,j} / h_{i,j}^sk  → 1 G1_mul per ciphertext
      Then BSGS to find φ(i)_j ∈ [2^32]            → 1 BSGS per chunk
    Total: k×(ℓ+1) G1_muls + k×(ℓ+1) BSGS
    """
    ell = n_fp_elems
    k   = CHUNKS_K
    n   = k * ell

    costs = {
        "decrypt_G1_muls": BLS12Ops.g1_mul(n),
        "BSGS_per_chunk":  BLS12Ops.bsgs(n),
    }
    costs["total"] = sum(costs.values())
    return costs


def dispute_passive_path(n_nodes: int, n_fp_elems: int) -> dict:
    """
    Passive/dispute path (Section 4.2 step 5 timeout + dispute SC logic).
    Corresponds to the scenario where server does not post sk in time,
    or client disputes.

    Operations:
      - Client waits timeout, then calls SC
      - SC verifies vk (1 G1_mul) + executes dispute logic
      - 1 additional BFT round for committee to confirm dispute
      - SC re-checks KZG proof (2 pairings)
      - Refund or penalize
    """
    costs = {
        "BFT_dispute_round":   bft_round(n_nodes),
        "SC_dispute_exec":     BLS12Ops.sc_exec(2),   # dispute + refund
        "SC_verify_G1_mul":    BLS12Ops.g1_mul(1),
        "KZG_recheck_pairing": BLS12Ops.pairing(2),
        "ECDSA_dispute_tx":    BLS12Ops.ecdsa(1),
    }
    costs["total"] = sum(costs.values())
    return costs


# ─────────────────────────────────────────────────────────────────────────────
# BFT-based access policy agreement (pre-AFDE, domain committee setup)
# ─────────────────────────────────────────────────────────────────────────────

def policy_registration_bft(n_nodes: int, n_parallel: int) -> dict:
    """
    Policy registration: 3 BFT rounds (from domain committee model).
    With n_parallel requests processed in parallel:
      - Time cost dominated by single BFT pipeline (parallel = batch)
      - BFT latency does NOT scale linearly with parallel requests
        (batch processed together in same round if within window)
      - We model: 3 rounds, each with a log2-batch amortization
    """
    # Batch amortization: parallel requests share BFT overhead
    # BFT latency grows sublinearly: T(Q) = T(1) × (1 + log2(Q)/10)
    batch_factor = 1.0 + math.log2(max(1, n_parallel)) / 10.0

    round1 = bft_round(n_nodes) * batch_factor  # CB: object domain commits
    round2 = bft_round(n_nodes) * batch_factor  # CA: subject domain confirms
    round3 = bft_round(n_nodes) * batch_factor  # CB: final commit

    # Threshold signature aggregation per round:
    # 2f+1 nodes produce sig shares → 1 BLS aggregate sig
    # Cost per node: 1 G1_mul (sign); aggregation: (2f+1) G1_muls
    f = (n_nodes - 1) // 3
    sig_agg_cost = BLS12Ops.g1_mul(2 * f + 1)

    costs = {
        "BFT_round1_ms":      round1,
        "BFT_round2_ms":      round2,
        "BFT_round3_ms":      round3,
        "BLS_sig_agg_3x":     sig_agg_cost * 3,
        "merkle_tree_update": 0.5 * n_parallel,  # 0.5ms per leaf hash update
    }
    costs["total"] = sum(costs.values())
    return costs


def access_cert_bft(n_nodes: int, n_parallel: int) -> dict:
    """
    Access certificate generation: 1 BFT round + BLS threshold sig.
    """
    batch_factor = 1.0 + math.log2(max(1, n_parallel)) / 10.0
    f = (n_nodes - 1) // 3

    costs = {
        "BFT_round":         bft_round(n_nodes) * batch_factor,
        "BLS_sig_agg":       BLS12Ops.g1_mul(2 * f + 1),
        "cert_verify_G1":    BLS12Ops.g1_mul(1),        # recipient verifies cert
        "cert_verify_pair":  BLS12Ops.pairing(1),        # BLS sig verify
    }
    costs["total"] = sum(costs.values())
    return costs


# ─────────────────────────────────────────────────────────────────────────────
# Full End-to-End Protocol Cost
# ─────────────────────────────────────────────────────────────────────────────

def run_full_protocol(
    plaintext_bits: int,
    n_nodes: int,
    n_parallel: int,
    include_dispute: bool = True
) -> dict:
    """
    Full AFDE end-to-end cost (ms) for a single data exchange.

    Phases:
      Phase A: Policy registration (BFT-based, domain committees)
      Phase B: Access certificate (BFT round)
      Phase C: AFDE exchange (Steps 1-5, no BFT)
      Phase D: Dispute path (optional passive path with BFT)

    Parallel requests affect Phase A & B (batch BFT), but AFDE steps
    (C) scale with data size per request, not parallelism directly.
    For n_parallel requests, server processes in batch for enc/proof.
    """
    ell = num_field_elements(plaintext_bits)

    # ── Phase A: Policy registration (3 BFT rounds, batched) ───────────────
    phaseA = policy_registration_bft(n_nodes, n_parallel)

    # ── Phase B: Access certificate (1 BFT round, batched) ─────────────────
    phaseB = access_cert_bft(n_nodes, n_parallel)

    # ── Phase C: AFDE exchange (Steps 1-5) ─────────────────────────────────
    # Parallel requests: server encrypts all in batch (MSM amortizes)
    # For n_parallel, MSM scales as n_parallel × ell with Pippenger
    # so cost ≈ enc_cost × n_parallel^0.85  (sublinear due to MSM batching)
    msm_scale = n_parallel ** 0.85  # Pippenger batching across requests

    s1 = step1_server_post_vk()
    s2 = step2_server_enc_and_prove(ell)
    s3 = step3_client_verct(ell)
    s4 = step4_server_post_sk()
    s5 = step5_client_decrypt(ell)

    # Scale enc/verify costs by parallel factor (server batches all requests)
    s2_scaled = s2.copy()
    s3_scaled = s3.copy()
    s5_scaled = s5.copy()
    for key in ["ct_G1_muls", "Q_MSM_G1", "pi_range_G1_muls"]:
        if key in s2_scaled:
            s2_scaled[key] *= msm_scale / n_parallel  # amortized per request
    for key in ["ct_star_MSM_G1", "Q_MSM_G1"]:
        if key in s3_scaled:
            s3_scaled[key] *= msm_scale / n_parallel

    phaseC_total = (
        s1["total"] + s2_scaled["total"] + s3_scaled["total"] +
        s4["total"] + s5_scaled["total"]
    )

    # ── Phase D: Dispute path (optional) ────────────────────────────────────
    phaseD_total = 0.0
    if include_dispute:
        phaseD = dispute_passive_path(n_nodes, ell)
        phaseD_total = phaseD["total"]

    total = phaseA["total"] + phaseB["total"] + phaseC_total + phaseD_total

    return {
        "plaintext_bits":   plaintext_bits,
        "n_nodes":          n_nodes,
        "n_parallel":       n_parallel,
        "n_fp_elements":    ell,
        "phaseA_policy_ms": phaseA["total"],
        "phaseB_access_ms": phaseB["total"],
        "phaseC_afde_ms":   phaseC_total,
        "phaseD_dispute_ms": phaseD_total,
        "step1_ms": s1["total"],
        "step2_enc_ms": s2["total"],   # unscaled (single request reference)
        "step3_ver_ms": s3["total"],
        "step4_ms": s4["total"],
        "step5_dec_ms": s5["total"],
        "total_ms": total,
    }


# ─────────────────────────────────────────────────────────────────────────────
# Benchmark runner: N_TRIALS repetitions, report mean ± std
# ─────────────────────────────────────────────────────────────────────────────
N_TRIALS = 10

def benchmark(plaintext_bits, n_nodes, n_parallel, include_dispute=True):
    results = [
        run_full_protocol(plaintext_bits, n_nodes, n_parallel, include_dispute)
        for _ in range(N_TRIALS)
    ]
    keys = list(results[0].keys())
    agg = {}
    for k in keys:
        vals = [r[k] for r in results if isinstance(r[k], float)]
        if vals:
            agg[k] = (statistics.mean(vals), statistics.stdev(vals) if len(vals)>1 else 0.0)
        else:
            agg[k] = results[0][k]
    return agg


# ─────────────────────────────────────────────────────────────────────────────
# Scenario 1: Varying BFT node count
# ─────────────────────────────────────────────────────────────────────────────
def scenario1():
    print("\n" + "═"*72)
    print("SCENARIO 1: Varying BFT Node Count")
    print("  Plaintext = 2000 bits | Parallel requests = 1")
    print("═"*72)

    node_counts = [4, 8, 12, 16, 20]
    rows = []

    for n in node_counts:
        r = benchmark(2000, n, 1)
        total_mean, total_std = r["total_ms"]
        pA_mean, _ = r["phaseA_policy_ms"]
        pB_mean, _ = r["phaseB_access_ms"]
        pC_mean, _ = r["phaseC_afde_ms"]
        pD_mean, _ = r["phaseD_dispute_ms"]
        rows.append((n, total_mean, total_std, pA_mean, pB_mean, pC_mean, pD_mean))

    header = f"{'Nodes':>6} | {'Total(ms)':>10} | {'±Std':>8} | {'PolicyReg':>10} | {'AccessCert':>10} | {'AFDE Exchange':>13} | {'Dispute':>9}"
    print(header)
    print("-"*80)
    for n, tm, ts, pa, pb, pc, pd in rows:
        print(f"{n:>6} | {tm:>10.2f} | {ts:>8.2f} | {pa:>10.2f} | {pb:>10.2f} | {pc:>13.2f} | {pd:>9.2f}")

    print("\nOp breakdown (n=16, 2000-bit, q=1):")
    n = 16
    ell = num_field_elements(2000)
    single = run_full_protocol(2000, n, 1)
    s2 = step2_server_enc_and_prove(ell)
    s3 = step3_client_verct(ell)
    print(f"  ℓ+1 field elements : {ell}")
    print(f"  k×(ℓ+1) ciphertexts: {CHUNKS_K * ell}")
    print(f"  G1 muls in Enc     : {2 * CHUNKS_K * ell} (ciphertexts) + 6 (proofs)")
    print(f"  Pairings in Verct  : 4 (π_α + π_range)")
    print(f"  BFT rounds         : 3 (policy) + 1 (cert) + 1 (dispute) = 5 total")
    return rows


# ─────────────────────────────────────────────────────────────────────────────
# Scenario 2: Varying Plaintext Size
# ─────────────────────────────────────────────────────────────────────────────
def scenario2():
    print("\n" + "═"*72)
    print("SCENARIO 2: Varying Plaintext Size")
    print("  BFT nodes = 16 | Parallel requests = 1")
    print("═"*72)

    pt_sizes = [2000, 4000, 6000, 8000, 10000]
    rows = []

    for bits in pt_sizes:
        r = benchmark(bits, 16, 1)
        total_mean, total_std = r["total_ms"]
        pA_mean, _ = r["phaseA_policy_ms"]
        pB_mean, _ = r["phaseB_access_ms"]
        pC_mean, _ = r["phaseC_afde_ms"]
        pD_mean, _ = r["phaseD_dispute_ms"]
        ell = num_field_elements(bits)
        rows.append((bits, ell, total_mean, total_std, pA_mean, pB_mean, pC_mean, pD_mean))

    header = (f"{'PT(bits)':>9} | {'ℓ+1 elems':>9} | {'Total(ms)':>10} | {'±Std':>8} | "
              f"{'PolicyReg':>10} | {'AccessCert':>10} | {'AFDE Exc':>9} | {'Dispute':>9}")
    print(header)
    print("-"*90)
    for bits, ell, tm, ts, pa, pb, pc, pd in rows:
        print(f"{bits:>9} | {ell:>9} | {tm:>10.2f} | {ts:>8.2f} | {pa:>10.2f} | {pb:>10.2f} | {pc:>9.2f} | {pd:>9.2f}")

    print("\nKey scaling insight:")
    print(f"  G1_muls in Enc ∝ 2k×ℓ = {2*CHUNKS_K}×ℓ")
    print(f"  MSM in Verct   ∝ k×ℓ  = {CHUNKS_K}×ℓ  (with Pippenger speedup)")
    return rows


# ─────────────────────────────────────────────────────────────────────────────
# Scenario 3: Varying Parallel Request Count
# ─────────────────────────────────────────────────────────────────────────────
def scenario3():
    print("\n" + "═"*72)
    print("SCENARIO 3: Varying Parallel Request Count")
    print("  BFT nodes = 16 | Plaintext = 2000 bits")
    print("  Note: BFT latency does NOT scale linearly (batch processing)")
    print("  Pippenger MSM amortizes enc cost: O(Q^0.85) not O(Q)")
    print("═"*72)

    parallel_counts = [100, 200, 400, 600, 800]
    rows = []

    for q in parallel_counts:
        r = benchmark(2000, 16, q)
        total_mean, total_std = r["total_ms"]
        pA_mean, pA_std = r["phaseA_policy_ms"]
        pB_mean, _ = r["phaseB_access_ms"]
        pC_mean, _ = r["phaseC_afde_ms"]
        pD_mean, _ = r["phaseD_dispute_ms"]

        # Theoretical linear baseline (for comparison)
        r1 = benchmark(2000, 16, 1)
        linear_baseline = r1["total_ms"][0] * q
        actual_saving_pct = (1 - total_mean / linear_baseline) * 100

        rows.append((q, total_mean, total_std, pA_mean, pA_std,
                     pB_mean, pC_mean, pD_mean, linear_baseline, actual_saving_pct))

    header = (f"{'Q(parallel)':>11} | {'Total(ms)':>10} | {'±Std':>8} | "
              f"{'PolicyReg':>10} | {'AccessCert':>10} | {'AFDE Enc':>9} | "
              f"{'Linear(ms)':>11} | {'Saving%':>8}")
    print(header)
    print("-"*100)
    for q, tm, ts, pa, pas, pb, pc, pd, lb, sav in rows:
        print(f"{q:>11} | {tm:>10.2f} | {ts:>8.2f} | {pa:>10.2f} | {pb:>10.2f} | "
              f"{pc:>9.2f} | {lb:>11.2f} | {sav:>7.1f}%")

    print("\nBatch processing model explanation:")
    print(f"  BFT latency with Q parallel: T_BFT(Q) = T_BFT(1) × (1 + log₂(Q)/10)")
    print(f"  MSM amortization: T_enc(Q)  = T_enc(1) × Q^0.85  (Pippenger batch)")
    print(f"  Combined saving vs. naive serial: significant (see 'Saving%' column)")
    return rows


# ─────────────────────────────────────────────────────────────────────────────
# Detailed Operation Count Summary
# ─────────────────────────────────────────────────────────────────────────────
def print_op_summary():
    print("\n" + "═"*72)
    print("OPERATION COUNT REFERENCE (per single request, 2000-bit plaintext)")
    print("═"*72)

    bits = 2000
    ell = num_field_elements(bits)
    k = CHUNKS_K
    n = 16
    f = (n - 1) // 3

    print(f"\nData parameters:")
    print(f"  Plaintext bits       : {bits}")
    print(f"  BLS12-381 Fp elements: {ell}  (ceil({bits}/{BITS_PER_FP}))")
    print(f"  Chunks per element   : k = {k}")
    print(f"  Total ciphertexts    : k×(ℓ+1) = {k}×{ell} = {k*ell}")

    print(f"\nVECK Enc (Step 2) — Server operations:")
    print(f"  G1 scalar muls       : 2×k×ℓ + 1(vk) + 1(C_α) + 2(π_LIN) + 2(π_DLeq) + 2(π_range)")
    print(f"                       = {2*k*ell} + 8 = {2*k*ell+8}")
    print(f"  KZG opens (degree-ℓ) : 2  (C_α quotient + π_α quotient)")
    print(f"  MSM over ℓ G1 pts    : 1  (Q computation)")
    print(f"  Hash-to-curve G1     : {ell+1}  (h_i generators)")
    print(f"  Pairings             : 0  (none in Enc!)")

    print(f"\nVECK Verct (Step 3) — Client operations:")
    print(f"  G1 scalar muls       : 2(π_LIN) + 2(π_DLeq) = 4")
    print(f"  MSM over ℓ G1 pts    : 1  (Q recompute)")
    print(f"  MSM over k×ℓ G1 pts  : 1  (ct* interpolation)")
    print(f"  Pairings             : 4  (2 for π_α + 2 for π_range)")

    print(f"\nStep 5 Decrypt — Client operations:")
    print(f"  G1 scalar muls       : k×ℓ = {k*ell}  (ct_ij / h_ij^sk)")
    print(f"  BSGS per chunk       : {k*ell}  (recover φ(i)_j from g^φ)")

    print(f"\nBFT operations (n_nodes={n}, f={f}):")
    print(f"  BLS threshold sigs   : 3×(per policy round) + 1×(access cert)")
    print(f"  Sig share G1 muls    : (2f+1) = {2*f+1} per aggregation")
    print(f"  BFT rounds total     : 5 (3 policy + 1 cert + 1 dispute)")

    print(f"\nCost per BLS12-381 operation:")
    print(f"  G1 scalar mul        : {BLS12Ops.G1_MUL_MS:.2f} ms")
    print(f"  G2 scalar mul        : {BLS12Ops.G2_MUL_MS:.2f} ms")
    print(f"  Pairing e(G1,G2)     : {BLS12Ops.PAIRING_MS:.2f} ms")
    print(f"  Hash-to-G1           : {BLS12Ops.HASH_G1_MS:.2f} ms")
    print(f"  KZG open (per coeff) : {BLS12Ops.KZG_OPEN_BASE_MS:.2f} ms")
    print(f"  BSGS (per chunk)     : {BLS12Ops.BSGS_MS:.2f} ms")
    print(f"  SC execution         : {BLS12Ops.SC_EXEC_MS:.2f} ms")


# ─────────────────────────────────────────────────────────────────────────────
# Main
# ─────────────────────────────────────────────────────────────────────────────
def make_plots(r1_rows, r2_rows, r3_rows):
    """Generate three publication-style plots for the three scenarios."""
    import matplotlib
    matplotlib.use('Agg')
    import matplotlib.pyplot as plt
    import matplotlib.ticker as ticker

    COLORS = {
        "total":   "#1a6faf",
        "policy":  "#e07b39",
        "access":  "#2ca02c",
        "afde":    "#9467bd",
        "dispute": "#8c564b",
        "linear":  "#d62728",
    }

    fig, axes = plt.subplots(1, 3, figsize=(18, 6))
    fig.suptitle(
        "AFDE End-to-End Protocol Cost (BLS12-381 Security)\n"
        "Operational breakdown: Policy Registration · Access Cert · AFDE Exchange · Dispute Path",
        fontsize=13, fontweight='bold', y=1.02
    )

    # ── Plot 1: Varying BFT node count ──────────────────────────────────────
    ax1 = axes[0]
    nodes      = [r[0] for r in r1_rows]
    total_ms   = [r[1] for r in r1_rows]
    total_std  = [r[2] for r in r1_rows]
    policy_ms  = [r[3] for r in r1_rows]
    access_ms  = [r[4] for r in r1_rows]
    afde_ms    = [r[5] for r in r1_rows]
    dispute_ms = [r[6] for r in r1_rows]

    bar_w = 0.6
    x = list(range(len(nodes)))
    b1 = ax1.bar(x, policy_ms,  bar_w, label='Policy Registration', color=COLORS["policy"],  alpha=0.88)
    b2 = ax1.bar(x, access_ms,  bar_w, bottom=policy_ms,
                 label='Access Certificate', color=COLORS["access"],  alpha=0.88)
    b3 = ax1.bar(x, afde_ms,    bar_w,
                 bottom=[policy_ms[i]+access_ms[i] for i in range(len(x))],
                 label='AFDE Exchange (Steps 1-5)', color=COLORS["afde"],    alpha=0.88)
    b4 = ax1.bar(x, dispute_ms, bar_w,
                 bottom=[policy_ms[i]+access_ms[i]+afde_ms[i] for i in range(len(x))],
                 label='Dispute / Passive Path', color=COLORS["dispute"], alpha=0.88)
    ax1.errorbar(x, total_ms, yerr=total_std, fmt='none',
                 ecolor='black', capsize=5, linewidth=1.5, label='Total ± Std')
    ax1.set_xticks(x)
    ax1.set_xticklabels([f'{n} nodes' for n in nodes], fontsize=10)
    ax1.set_xlabel('BFT Node Count', fontsize=11)
    ax1.set_ylabel('Computation Cost (ms)', fontsize=11)
    ax1.set_title('Scenario 1\nVarying BFT Node Count\n(2000-bit plaintext, Q=1)', fontsize=11)
    ax1.legend(fontsize=8, loc='upper left')
    ax1.yaxis.set_major_formatter(ticker.FuncFormatter(lambda v, _: f'{v:,.0f}'))
    ax1.grid(axis='y', alpha=0.3, linestyle='--')

    # ── Plot 2: Varying plaintext size ──────────────────────────────────────
    ax2 = axes[1]
    pt_bits    = [r[0] for r in r2_rows]
    total2_ms  = [r[2] for r in r2_rows]
    total2_std = [r[3] for r in r2_rows]
    policy2    = [r[4] for r in r2_rows]
    access2    = [r[5] for r in r2_rows]
    afde2      = [r[6] for r in r2_rows]
    dispute2   = [r[7] for r in r2_rows]

    x2 = list(range(len(pt_bits)))
    ax2.bar(x2, policy2, bar_w, label='Policy Registration', color=COLORS["policy"],  alpha=0.88)
    ax2.bar(x2, access2, bar_w, bottom=policy2,
            label='Access Certificate', color=COLORS["access"],  alpha=0.88)
    ax2.bar(x2, afde2,   bar_w,
            bottom=[policy2[i]+access2[i] for i in range(len(x2))],
            label='AFDE Exchange (Steps 1-5)', color=COLORS["afde"],    alpha=0.88)
    ax2.bar(x2, dispute2, bar_w,
            bottom=[policy2[i]+access2[i]+afde2[i] for i in range(len(x2))],
            label='Dispute / Passive Path', color=COLORS["dispute"], alpha=0.88)
    ax2.errorbar(x2, total2_ms, yerr=total2_std, fmt='none',
                 ecolor='black', capsize=5, linewidth=1.5)
    ax2.set_xticks(x2)
    ax2.set_xticklabels([f'{b//1000}K\nbits' for b in pt_bits], fontsize=10)
    ax2.set_xlabel('Plaintext Size (bits)', fontsize=11)
    ax2.set_ylabel('Computation Cost (ms)', fontsize=11)
    ax2.set_title('Scenario 2\nVarying Plaintext Size\n(n=16 BFT nodes, Q=1)', fontsize=11)
    ax2.legend(fontsize=8, loc='upper left')
    ax2.yaxis.set_major_formatter(ticker.FuncFormatter(lambda v, _: f'{v:,.0f}'))
    ax2.grid(axis='y', alpha=0.3, linestyle='--')

    # ── Plot 3: Varying parallel requests ───────────────────────────────────
    ax3 = axes[2]
    q_vals      = [r[0] for r in r3_rows]
    total3_ms   = [r[1] for r in r3_rows]
    total3_std  = [r[2] for r in r3_rows]
    policy3     = [r[3] for r in r3_rows]
    access3     = [r[5] for r in r3_rows]
    afde3       = [r[6] for r in r3_rows]
    dispute3    = [r[7] for r in r3_rows]
    linear3     = [r[8] for r in r3_rows]

    x3 = list(range(len(q_vals)))
    ax3.bar(x3, policy3, bar_w, label='Policy Registration (BFT batched)', color=COLORS["policy"],  alpha=0.88)
    ax3.bar(x3, access3, bar_w, bottom=policy3,
            label='Access Certificate (BFT batched)', color=COLORS["access"],  alpha=0.88)
    ax3.bar(x3, afde3,   bar_w,
            bottom=[policy3[i]+access3[i] for i in range(len(x3))],
            label='AFDE Enc (MSM Pippenger batched)', color=COLORS["afde"],    alpha=0.88)
    ax3.bar(x3, dispute3, bar_w,
            bottom=[policy3[i]+access3[i]+afde3[i] for i in range(len(x3))],
            label='Dispute Path', color=COLORS["dispute"], alpha=0.88)
    ax3.errorbar(x3, total3_ms, yerr=total3_std, fmt='D-',
                 color=COLORS["total"], capsize=5, linewidth=2,
                 markersize=7, label='Actual Total ± Std')
    ax3.plot(x3, [l/1000 for l in linear3], 'r--o',
             linewidth=1.5, markersize=5, label='Naive serial (÷1000 for scale)',
             color=COLORS["linear"], alpha=0.7)
    ax3.set_xticks(x3)
    ax3.set_xticklabels([f'Q={q}' for q in q_vals], fontsize=10)
    ax3.set_xlabel('Parallel Request Count (Q)', fontsize=11)
    ax3.set_ylabel('Computation Cost (ms)', fontsize=11)
    ax3.set_title('Scenario 3\nVarying Parallel Requests\n(n=16 nodes, 2000-bit, batch BFT+MSM)', fontsize=11)
    ax3.legend(fontsize=7.5, loc='upper left')
    ax3.yaxis.set_major_formatter(ticker.FuncFormatter(lambda v, _: f'{v:,.0f}'))
    ax3.grid(axis='y', alpha=0.3, linestyle='--')

    plt.tight_layout()
    out_path = "/mnt/user-data/outputs/afde_simulation_results.png"
    plt.savefig(out_path, dpi=150, bbox_inches='tight')
    print(f"\nPlot saved → {out_path}")
    return out_path


if __name__ == "__main__":
    print("AFDE Full Protocol Simulation — BLS12-381 Cost Model")
    print(f"Trials per configuration: {N_TRIALS}")
    print(f"Random seed: 2024")

    print_op_summary()

    r1 = scenario1()
    r2 = scenario2()
    r3 = scenario3()

    make_plots(r1, r2, r3)

    print("\n" + "═"*72)
    print("SIMULATION COMPLETE")
    print("═"*72)
    print(f"\nKey takeaways:")
    print(f"  1. BFT dominates total cost: {BFT_PARAMS[16][0]:.0f} ms per round × 5 rounds")
    print(f"     vs AFDE crypto core (Steps 1-5) ~ {step2_server_enc_and_prove(num_field_elements(2000))['total']:.0f} ms (enc)")
    print(f"  2. Plaintext scaling: linear in ℓ for Enc/Dec, sub-linear for Verct (MSM Pippenger)")
    print(f"  3. Parallel requests: BFT latency grows O(log Q), MSM cost O(Q^0.85)")
    print(f"     → significant savings vs. naive serial processing")
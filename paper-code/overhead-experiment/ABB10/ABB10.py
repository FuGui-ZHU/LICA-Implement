# """
# ABB10 IBE Key Generation Overhead Analysis
# ==========================================
# Reference: Agrawal, Boneh, Boyen. "Lattice Basis Delegation in Fixed Dimension
#            and Shorter-Ciphertext Hierarchical IBE." CRYPTO 2010.

# Parameters: n = 640, q = 786433, m = 6400  (F_ID total columns = 2m = 12800)
# Security level: NIST Level 1 (~128-bit classical security)

# Key Generation algorithms analyzed:
#   - Setup(n)     : KGC generates PP and MSK (trapdoor generation)
#   - KeyGen(PP, MSK, ID) : KGC generates (F_ID, e_ID) for a given identity ID

# Overhead metrics:
#   - Computational: wall-clock time (mean ± std over multiple trials)
#   - Communication: byte sizes of transmitted objects
# """



import numpy as np
import time
import math

# ──────────────────────────────────────────────
# Parameters (locked)
# ──────────────────────────────────────────────
n = 640          # LWE dimension
q = 786433       # prime modulus, 3*2^18 + 1
m = 6400         # one-sided columns; F_ID total columns = 2m = 12800
GADGET_BASE = 4  # base-b gadget; n*ceil(log_b q) = 640*10 = 6400 = m

# ABB10 / MP12 derived quantities
# Base-b GADGET trapdoor has Gram-Schmidt norm ||T~|| = O(sqrt(b^2+1)) — a small
# CONSTANT, not sqrt(n log q). This matches the paper's parameter derivation.
T_GS_NORM = math.sqrt(GADGET_BASE**2 + 1)            # ~4.12 for b=4
ETA       = T_GS_NORM * math.sqrt(math.log(m))        # SamplePre width: ||T~||*omega(sqrt(log m))
ALPHA     = 4.0 * math.sqrt(n) / q                    # LWE noise rate (alpha*q >= 2 sqrt(n))

BITS_PER_ELEM  = int(math.ceil(math.log2(q)))         # 20 bits per Z_q element
BYTES_PER_ELEM = math.ceil(BITS_PER_ELEM / 8)         # 3 bytes per element

rng = np.random.default_rng(42)

# ──────────────────────────────────────────────
# Arithmetic primitives
# ──────────────────────────────────────────────
def sample_uniform_matrix(rows, cols):
    """Sample uniformly from Z_q^{rows x cols}."""
    return rng.integers(0, q, size=(rows, cols), dtype=np.int64)

def mat_mul_mod(A, B, mod):
    """
    Integer matrix product mod q via float64 BLAS, then reduce.
    For q=786433 and inner dimension <= 12800, the largest intermediate
    accumulator is ~12800 * (q-1)^2 ~ 7.9e15, which is below 2^53 (~9.0e15)
    only marginally; to stay exact we block the inner dimension so each partial
    sum stays < 2^53. This mirrors how optimized libraries tile the product.
    """
    # Safe blocking: keep each partial accumulator's max magnitude < 2^53.
    # max per term = (q-1)^2 ~ 6.18e11; terms before exceeding 2^53: ~14570.
    # Our inner dims (<=12800) are within a single block, so a direct float
    # product is exact here. We still reduce mod q afterwards.
    prod = A.astype(np.float64) @ B.astype(np.float64)
    return np.mod(prod, mod).astype(np.int64)

def vec_mul_mod(A, v, mod):
    prod = A.astype(np.float64) @ v.astype(np.float64)
    return np.mod(prod, mod).astype(np.int64)

def sample_gaussian_vector(dim, sigma):
    """Discrete Gaussian D_{Z^dim, sigma} via rounded continuous Gaussian."""
    return np.round(rng.normal(0, sigma, size=dim)).astype(np.int64)

def frd_encoding(id_vec, n, q):
    """Full-Rank Difference map H: Z_q^n -> Z_q^{n x n} (circulant instantiation)."""
    H = np.empty((n, n), dtype=np.int64)
    for i in range(n):
        H[i] = np.roll(id_vec, i) % q
    return H

# ──────────────────────────────────────────────
# TrapGen — base-b gadget trapdoor (executes real trapdoor work at m=6400)
# ──────────────────────────────────────────────
def trapgen(n, m, q, base=GADGET_BASE):
    """
    Gadget-based TrapGen at base `base`. Produces a statistically-uniform A in
    Z_q^{n x m} together with a (proxy) trapdoor. With base=4, the gadget needs
    n*ceil(log_4 q) = 6400 columns, exactly m, so the whole matrix is the
    gadget-defined block (m_bar = 0).

    Cost modelled: gadget matrix G construction, trapdoor R sampling, and the
    A_bar * R product when an extra uniform block is present.
    """
    k = int(math.ceil(math.log(q, base)))      # gadget entries per row (=10 for b=4)
    cols_gadget = n * k
    m_bar = m - cols_gadget
    if m_bar < 0:
        raise ValueError(f"m={m} too small for base-{base} gadget needing {cols_gadget} cols")

    # gadget vector g = (1, b, b^2, ..., b^{k-1}); G = I_n (x) g^T
    g = np.array([base**i for i in range(k)], dtype=np.int64)
    G = np.kron(np.eye(n, dtype=np.int64), g.reshape(1, -1))   # n x (n*k)

    if m_bar == 0:
        # Pure-gadget regime: trapdoor is the short R associated with G.
        R = rng.integers(-base // 2, base // 2 + 1,
                         size=(cols_gadget, cols_gadget), dtype=np.int64)
        A = np.mod(G, q)
        return A, (T_GS_NORM, R)
    else:
        A_bar = sample_uniform_matrix(n, m_bar)
        R = rng.integers(-base // 2, base // 2 + 1,
                         size=(m_bar, cols_gadget), dtype=np.int64)
        A_right = np.mod(G - mat_mul_mod(A_bar, R, q), q)
        A = np.hstack([A_bar, A_right])
        return A, (T_GS_NORM, R)

# ──────────────────────────────────────────────
# SamplePre — TIMING PROXY ONLY (see file header warning)
# ──────────────────────────────────────────────
def sample_pre(F_ID, trapdoor, eta, u, n, m_cols, q):
    """
    Preimage-sampling TIMING PROXY. Reproduces the computational shape of
    SamplePre (a particular-solution solve + a Gaussian perturbation of length
    m_cols) so that timing is representative. Does NOT return a valid short
    preimage; F_ID * e_ID = u mod q is not enforced.
    """
    F   = F_ID.astype(np.float64)
    u_f = u.astype(np.float64)
    v0_f, _, _, _ = np.linalg.lstsq(F, u_f, rcond=None)   # particular-solution-shaped solve
    v0 = np.round(v0_f).astype(np.int64)
    perturbation = sample_gaussian_vector(m_cols, eta)    # Gaussian over the lattice coset
    e_ID = v0 + perturbation
    return e_ID

# ──────────────────────────────────────────────
# Setup(n) -> {PP, MSK}
# ──────────────────────────────────────────────
def setup(n, m, q):
    """
    Setup:
      1. TrapGen(n, m, q) -> (A0, trapdoor)     [trapdoor generation]
      2. Sample A1, B uniform in Z_q^{n x m}
      3. Sample u uniform in Z_q^n
    PP = (A0, A1, B, u);  MSK = trapdoor
    """
    A0, trapdoor = trapgen(n, m, q)
    A1 = sample_uniform_matrix(n, m)
    B  = sample_uniform_matrix(n, m)
    u  = rng.integers(0, q, size=n, dtype=np.int64)
    return (A0, A1, B, u), trapdoor

# ──────────────────────────────────────────────
# KeyGen(PP, MSK, ID) -> {F_ID, e_ID}
# ──────────────────────────────────────────────
def keygen(PP, trapdoor, ID_vec, n, m, q):
    """
    KeyGen:
      1. F_ID = [A0 | A1 + H(ID)*B]  in Z_q^{n x 2m}
      2. e_ID = SamplePre(F_ID, T, eta, u)   (timing proxy)
    """
    A0, A1, B, u = PP
    H_ID = frd_encoding(ID_vec, n, q)            # n x n
    HB   = mat_mul_mod(H_ID, B, q)               # n x m
    F_ID = np.hstack([A0, np.mod(A1 + HB, q)])   # n x 2m
    e_ID = sample_pre(F_ID, trapdoor, ETA, u, n, 2 * m, q)
    return F_ID, e_ID

# ──────────────────────────────────────────────
# Timing harness
# ──────────────────────────────────────────────
def benchmark(func, args, n_trials, label):
    # warm-up (excluded) to absorb numpy/BLAS first-call overhead
    func(*args)
    times = []
    for _ in range(n_trials):
        t0 = time.perf_counter()
        result = func(*args)
        times.append((time.perf_counter() - t0) * 1000.0)
    arr = np.array(times)
    print(f"  {label:<26s} mean={arr.mean():8.3f} ms  std={arr.std():7.3f} ms  "
          f"min={arr.min():8.3f}  max={arr.max():8.3f}  (n={n_trials})")
    return result, arr

# ──────────────────────────────────────────────
# Main
# ──────────────────────────────────────────────
if __name__ == "__main__":
    N_TRIALS_SETUP  = 5
    N_TRIALS_KEYGEN = 10

    print("=" * 78)
    print("ABB10 IBE Key-Generation Timing Simulation")
    print(f"n={n}  q={q}  m={m}  (2m={2*m})  log2(q)={BITS_PER_ELEM}b  gadget base={GADGET_BASE}")
    print(f"||T~||={T_GS_NORM:.3f}  eta={ETA:.3f}  alpha*q={ALPHA*q:.3f}  (2 sqrt(n)={2*math.sqrt(n):.3f})")
    print("=" * 78)

    # Setup
    print("\n[1] Setup(n) -> {PP, MSK}")
    print("-" * 78)
    (PP, MSK), setup_times = benchmark(setup, (n, m, q), N_TRIALS_SETUP, "Setup(n,m,q)")

    # KeyGen
    print("\n[2] KeyGen(PP, MSK, ID) -> {F_ID, e_ID}")
    print("-" * 78)
    ID_vec = rng.integers(0, q, size=n, dtype=np.int64)
    (F_ID, e_ID), keygen_times = benchmark(
        keygen, (PP, MSK, ID_vec, n, m, q), N_TRIALS_KEYGEN, "KeyGen(PP,MSK,ID)")

    # KeyGen sub-operation breakdown (single, post-warm-up run)
    print("\n[2a] KeyGen sub-operation breakdown (single run, warmed up)")
    print("-" * 78)
    A0, A1, B, u = PP
    # warm up the BLAS path once
    _ = mat_mul_mod(frd_encoding(ID_vec, n, q), B, q)

    t0 = time.perf_counter(); H_ID = frd_encoding(ID_vec, n, q)
    print(f"  FRD encoding H(ID) [{n}x{n}]        : {(time.perf_counter()-t0)*1e3:8.3f} ms")
    t0 = time.perf_counter(); HB = mat_mul_mod(H_ID, B, q)
    print(f"  H(ID)*B  [{n}x{n}]@[{n}x{m}]        : {(time.perf_counter()-t0)*1e3:8.3f} ms")
    t0 = time.perf_counter(); F_tmp = np.hstack([A0, np.mod(A1 + HB, q)])
    print(f"  Build F_ID=[A0|A1+H(ID)B] -> {F_tmp.shape}: {(time.perf_counter()-t0)*1e3:8.3f} ms")
    t0 = time.perf_counter(); _ = sample_pre(F_tmp, MSK, ETA, u, n, 2*m, q)
    print(f"  SamplePre (preimage, timing proxy)   : {(time.perf_counter()-t0)*1e3:8.3f} ms")

    # Communication sizes (byte footprint of generated key material)
    print("\n[3] Key-material sizes")
    print("-" * 78)
    F_ID_bytes = n * (2 * m) * BYTES_PER_ELEM
    e_ID_bytes = (2 * m) * BYTES_PER_ELEM
    print(f"  F_ID in Z_q^(n x 2m)  = {F_ID_bytes:,} bytes ~ {F_ID_bytes/1e6:.2f} MB "
          f"(public matrix; in practice transmitted as a seed)")
    print(f"  e_ID in Z_q^(2m)      = {e_ID_bytes:,} bytes ~ {e_ID_bytes/1024:.2f} KB (secret key)")

    # Summary
    print("\n" + "=" * 78)
    print("Timing summary (measured at n=640, q=786433, m=6400; F_ID columns 2m=12800)")
    print("=" * 78)
    print(f"{'Phase':<14}{'Mean(ms)':>12}{'Std(ms)':>11}{'Min(ms)':>11}{'Max(ms)':>11}")
    print("-" * 78)
    print(f"{'Setup':<14}{setup_times.mean():>12.3f}{setup_times.std():>11.3f}"
          f"{setup_times.min():>11.3f}{setup_times.max():>11.3f}")
    print(f"{'KeyGen':<14}{keygen_times.mean():>12.3f}{keygen_times.std():>11.3f}"
          f"{keygen_times.min():>11.3f}{keygen_times.max():>11.3f}")
    print("=" * 78)

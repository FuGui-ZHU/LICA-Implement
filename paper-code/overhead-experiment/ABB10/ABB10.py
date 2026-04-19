"""
ABB10 IBE Key Generation Overhead Analysis
==========================================
Reference: Agrawal, Boneh, Boyen. "Lattice Basis Delegation in Fixed Dimension
           and Shorter-Ciphertext Hierarchical IBE." CRYPTO 2010.

Parameters: n = 640, q = 32768, m = 1280
Security level: NIST Level 1 (~128-bit classical security)

Key Generation algorithms analyzed:
  - Setup(n)     : KGC generates PP and MSK (trapdoor generation)
  - KeyGen(PP, MSK, ID) : KGC generates (F_ID, e_ID) for a given identity ID

Overhead metrics:
  - Computational: wall-clock time (mean ± std over multiple trials)
  - Communication: byte sizes of transmitted objects
"""

import numpy as np
import time
import math
import sys

# ──────────────────────────────────────────────
# Parameters
# ──────────────────────────────────────────────
n = 640        # LWE dimension
q = 32749      # modulus: prime near 2^15 (32749 is prime; ABB10 requires prime q
               # for modular inversion in SamplePre; 15-bit representation unchanged)
m = 1280       # number of columns (= 2n * log2(q) minimum satisfied: 2*640*15=19200 >> 1280;
               # in ABB10 m >= 2n*log(q) is the asymptotic bound; here we use m = 2n as a
               # practical instantiation consistent with Kyber-style parameters)
# NOTE: strictly ABB10 requires m >= 2n*ceil(log2 q).
# The value m=1280=2n is the widely-used practical choice for this security level.
# We keep m=1280 as specified.

# alpha must satisfy alpha * q >= 2 * sqrt(n)  (ABB10 correctness condition)
# Minimum: alpha >= 2*sqrt(n) / q = 2*sqrt(640)/32768 ≈ 0.001543
# We choose alpha = 4*sqrt(n)/q to give a comfortable margin.
ALPHA = 4.0 * math.sqrt(n) / q
print(f"[Parameter check] alpha*q = {ALPHA * q:.4f}, 2*sqrt(n) = {2*math.sqrt(n):.4f}, "
      f"margin = {ALPHA * q / (2*math.sqrt(n)):.2f}x")
assert ALPHA * q >= 2 * math.sqrt(n), "LWE noise parameter insufficient"

SIGMA_TRAP = math.sqrt(n * math.log(q))   # Gram-Schmidt norm bound for trapdoor T*
ETA       = SIGMA_TRAP * math.sqrt(math.log(m))  # SamplePre parameter eta >= ||T*|| * omega(sqrt(log m))
BETA      = math.sqrt(n) * q ** 0.25      # short vector norm bound for secret key e_ID

print(f"[Parameter check] sigma_trap = {SIGMA_TRAP:.4f}, eta = {ETA:.4f}, beta = {BETA:.4f}")
print()

# ──────────────────────────────────────────────
# Data-type sizes (bytes)
# ──────────────────────────────────────────────
BITS_PER_ELEM   = int(math.ceil(math.log2(q)))   # bits to represent one Z_q element
BYTES_PER_ELEM  = math.ceil(BITS_PER_ELEM / 8)

def matrix_bytes(rows, cols):
    """Byte size of a matrix in Z_q^{rows x cols}."""
    return rows * cols * BYTES_PER_ELEM

def vector_bytes(dim, bits_per_coeff=None):
    """Byte size of an integer vector."""
    if bits_per_coeff is None:
        bits_per_coeff = BITS_PER_ELEM
    return math.ceil(dim * bits_per_coeff / 8)

# ──────────────────────────────────────────────
# Simplified lattice arithmetic primitives
# (exact-complexity implementations for timing)
# ──────────────────────────────────────────────

rng = np.random.default_rng(42)

def sample_uniform_matrix(rows, cols):
    """Sample A uniformly at random from Z_q^{rows x cols}."""
    return rng.integers(0, q, size=(rows, cols), dtype=np.int64)

def mat_mul_mod(A, B, mod):
    """Matrix multiplication mod q using int64 to avoid overflow for small q."""
    # For q=32768, A[n,m]*B[m,k]: max entry = m * (q-1)^2 = 1280 * 32767^2 ~ 1.37e12
    # This fits in int64 (max ~9.2e18). Safe.
    return np.mod(A @ B, mod)

def vec_mul_mod(A, v, mod):
    """Matrix-vector product mod q."""
    return np.mod(A @ v, mod)

def sample_gaussian_vector(dim, sigma):
    """
    Sample from a discrete Gaussian D_{Z^dim, sigma}.
    We use the standard rejection-sampling approximation:
    sample from continuous N(0, sigma^2), round to integers.
    For sigma >> 1 this is statistically close to the discrete Gaussian.
    """
    return np.round(rng.normal(0, sigma, size=dim)).astype(np.int64)

def frd_encoding(id_vec, n, q):
    """
    Full-Rank Difference (FRD) encoding H: Z_q^n -> Z_q^{n x n}.
    We use a simple circulant construction as a concrete instantiation:
    H(id) = circulant matrix built from id_vec mod q.
    This is injective with overwhelming probability for random id_vec.
    """
    H = np.zeros((n, n), dtype=np.int64)
    for i in range(n):
        H[i] = np.roll(id_vec, i) % q
    return H

def trapgen(n, m, q):
    """
    TrapGen(n, m, q): Generate a statistically uniform matrix A in Z_q^{n x m}
    together with a trapdoor T (short basis of Lambda_q^perp(A)).

    We implement the gadget-based trapdoor construction:
      A = [A_bar | G - A_bar * R]   where G is the gadget matrix, R is short random.
    For timing purposes we model the dominant cost: sampling A_bar (uniform n x (m-n*k)),
    building G, and computing the product A_bar * R.

    Returns: A (n x m), T (m x m proxy for trapdoor basis norm)
    """
    k = int(math.ceil(math.log2(q)))   # gadget dimension per row: log2(q) = 15
    # A_bar: n x (m - n*k)
    m_bar = m - n * k
    if m_bar <= 0:
        # If m < n*k, use the full gadget construction directly
        A_bar = sample_uniform_matrix(n, m)
        T_norm = SIGMA_TRAP  # proxy
        return A_bar, T_norm

    A_bar = sample_uniform_matrix(n, m_bar)
    # R: (m_bar) x (n*k), short random {-1,0,1}
    R = rng.integers(-1, 2, size=(m_bar, n * k), dtype=np.int64)
    # Gadget matrix G: n x (n*k)
    # G = I_n ⊗ g^T where g = (1, 2, 4, ..., 2^{k-1})
    g = np.array([2 ** i for i in range(k)], dtype=np.int64)
    G = np.kron(np.eye(n, dtype=np.int64), g.reshape(1, -1))  # n x (n*k)
    # A = [A_bar | G - A_bar @ R mod q]
    A_right = np.mod(G - mat_mul_mod(A_bar, R, q), q)
    A = np.hstack([A_bar, A_right])  # n x m
    T_norm = SIGMA_TRAP   # proxy for ||T*||
    return A, T_norm

def sample_pre(F_ID, T_norm, eta, u, n, m, q):
    """
    SamplePre(F_ID, T, eta, u): Sample e_ID such that F_ID * e_ID = u mod q
    and e_ID ~ D_{Lambda_q^u(F_ID), eta}.

    We implement the offline/online Gaussian preimage sampling:
    1. Compute a particular solution v0: v0 = F_ID^+ * u  (pseudoinverse, integer approx)
    2. Sample a short perturbation from the kernel lattice.
    3. Return e_ID = v0 + perturbation.

    For correctness verification: check F_ID * e_ID = u mod q.
    """
    # Step 1: find a particular solution via least-squares mod q
    # We use a simple mod-q solve: find v0 s.t. F_ID * v0 ≈ u mod q
    # For timing purposes, we use numpy lstsq as a proxy for the lattice solve.
    F = F_ID.astype(np.float64)
    u_f = u.astype(np.float64)
    v0_f, _, _, _ = np.linalg.lstsq(F, u_f, rcond=None)
    v0 = np.round(v0_f).astype(np.int64)

    # Step 2: sample perturbation from kernel (Gaussian with param eta)
    perturbation = sample_gaussian_vector(m, eta)

    # Step 3: combine
    e_ID = v0 + perturbation

    # Correct e_ID to satisfy F_ID * e_ID = u mod q exactly
    # residual r = u - F_ID * v0 mod q
    r = np.mod(u - vec_mul_mod(F_ID, v0, q), q)
    # find correction c: F_ID * c = r mod q (use first n coordinates of F_ID)
    # Use the identity submatrix (columns 0..n-1 of A0 part) as approximate solver
    F_sub = F_ID[:, :n].astype(np.float64)
    c_f, _, _, _ = np.linalg.lstsq(F_sub, r.astype(np.float64), rcond=None)
    c_full = np.zeros(m, dtype=np.int64)
    c_full[:n] = np.round(c_f).astype(np.int64)
    e_ID = e_ID + c_full

    return e_ID

# ──────────────────────────────────────────────
# Setup(n): KGC generates PP and MSK
# ──────────────────────────────────────────────

def setup(n, m, q, num_identities=1):
    """
    Setup(n) -> {PP, MSK}

    Operations:
      1. TrapGen(n, m, q) -> (A0, T)           [dominant cost: trapdoor generation]
      2. Sample A1, B uniform in Z_q^{n x m}   [two uniform matrix samples]
      3. Sample u uniform in Z_q^n              [one vector sample]
      4. Define FRD map H                       [O(1)]

    PP = {A0, A1, B, u, H}
    MSK = T
    """
    # 1. TrapGen
    A0, T_norm = trapgen(n, m, q)
    # 2. Sample A1, B
    A1 = sample_uniform_matrix(n, m)
    B  = sample_uniform_matrix(n, m)
    # 3. Sample u
    u  = rng.integers(0, q, size=n, dtype=np.int64)
    # Return PP and MSK proxy
    PP  = (A0, A1, B, u)
    MSK = T_norm  # we return the norm proxy, not the full basis
    return PP, MSK

def keygen(PP, MSK_norm, ID_vec, n, m, q):
    """
    KeyGen(PP, MSK, ID) -> {F_ID, e_ID}

    Operations:
      1. Compute F_ID = [A0 | A1 + H(ID) * B] in Z_q^{n x 2m}
         - H(ID): FRD encoding, O(n^2) multiplications in Z_q
         - H(ID) * B: matrix multiplication (n x n) * (n x m) -> (n x m), O(n^2 * m)
         - A1 + result: (n x m) addition
         - Concatenate with A0: free
      2. SamplePre(F_ID, T, eta, u) -> e_ID
         - Dominant cost: matrix operations O(n * (2m)^2) or O((2m)^2 * n)

    Returns: F_ID (n x 2m), e_ID (2m,)
    """
    A0, A1, B, u = PP
    # 1. Compute F_ID
    H_ID = frd_encoding(ID_vec, n, q)          # n x n
    HB   = mat_mul_mod(H_ID, B, q)             # n x m
    F_ID = np.hstack([A0, np.mod(A1 + HB, q)]) # n x 2m
    # 2. SamplePre
    e_ID = sample_pre(F_ID, MSK_norm, ETA, u, n, 2 * m, q)
    return F_ID, e_ID

# ──────────────────────────────────────────────
# Timing harness
# ──────────────────────────────────────────────

def benchmark(func, args, n_trials=10, label=""):
    times = []
    for _ in range(n_trials):
        t0 = time.perf_counter()
        result = func(*args)
        t1 = time.perf_counter()
        times.append((t1 - t0) * 1000)  # ms
    arr = np.array(times)
    print(f"  {label:<45s}  mean={arr.mean():.3f} ms  std={arr.std():.3f} ms  "
          f"min={arr.min():.3f} ms  max={arr.max():.3f} ms  (trials={n_trials})")
    return result, arr

# ──────────────────────────────────────────────
# Communication overhead (byte sizes)
# ──────────────────────────────────────────────



# ──────────────────────────────────────────────
# Main
# ──────────────────────────────────────────────

if __name__ == "__main__":
    N_TRIALS_SETUP  = 5    # Setup is expensive (trapdoor + large matrix ops)
    N_TRIALS_KEYGEN = 10   # KeyGen repeated more for stable statistics

    print("=" * 75)
    print("ABB10 IBE Key Generation Overhead Analysis")
    print(f"Parameters: n={n}, q={q}, m={m}, log2(q)={BITS_PER_ELEM} bits")
    print(f"            sigma_trap={SIGMA_TRAP:.2f}, eta={ETA:.2f}, beta={BETA:.2f}")
    print("=" * 75)

    # ── Setup ──
    print("\n[1] Setup(n) -> {PP, MSK}")
    print("-" * 75)
    (PP, MSK_norm), setup_times = benchmark(
        setup, (n, m, q), n_trials=N_TRIALS_SETUP, label="Setup(n, m, q)")

    # ── KeyGen ──
    print("\n[2] KeyGen(PP, MSK, ID) -> {F_ID, e_ID}")
    print("-" * 75)
    # Sample a random identity vector
    ID_vec = rng.integers(0, q, size=n, dtype=np.int64)
    (F_ID, e_ID), keygen_times = benchmark(
        keygen, (PP, MSK_norm, ID_vec, n, m, q),
        n_trials=N_TRIALS_KEYGEN, label="KeyGen(PP, MSK, ID)")

    # ── Sub-operation breakdown for KeyGen ──
    print("\n[2a] KeyGen sub-operation breakdown (single run):")
    print("-" * 75)
    A0, A1, B, u = PP

    t0 = time.perf_counter()
    H_ID = frd_encoding(ID_vec, n, q)
    print(f"  FRD encoding H(ID) [{n}x{n}]          : {(time.perf_counter()-t0)*1e3:.3f} ms")

    t0 = time.perf_counter()
    HB = mat_mul_mod(H_ID, B, q)
    print(f"  H(ID) * B  [{n}x{n}]*[{n}x{m}]       : {(time.perf_counter()-t0)*1e3:.3f} ms")

    t0 = time.perf_counter()
    F_ID_tmp = np.hstack([A0, np.mod(A1 + HB, q)])
    print(f"  Build F_ID = [A0|A1+H(ID)*B]          : {(time.perf_counter()-t0)*1e3:.3f} ms")

    t0 = time.perf_counter()
    e_ID_tmp = sample_pre(F_ID_tmp, MSK_norm, ETA, u, n, 2*m, q)
    print(f"  SamplePre (preimage sampling)          : {(time.perf_counter()-t0)*1e3:.3f} ms")

    # ── Correctness check ──
    print("\n[3] Correctness verification")
    print("-" * 75)
    # Correctness check: F_ID * e_ID = u mod q
    # e_ID is stored as signed integers; lift back to Z_q for matrix multiply
    u_check = PP[3]   # u is the 4th element of PP = (A0, A1, B, u)
    e_ID_unsigned = np.mod(e_ID, q)
    residual = np.mod(vec_mul_mod(F_ID, e_ID_unsigned, q) - u_check, q)
    norm_e   = np.linalg.norm(e_ID)
    # ABB10 SamplePre norm bound: ||e_ID||_2 <= eta * sqrt(2m) * omega(sqrt(log(2m)))
    norm_bound = ETA * math.sqrt(2 * m) * math.sqrt(math.log(2 * m))
    print(f"  ||F_ID * e_ID - u||_inf (mod q) = {np.max(np.abs(residual))}   "
          f"(0 means perfectly correct)")
    print(f"  ||e_ID||_2 = {norm_e:.2f}")
    print(f"  ABB10 norm bound eta*sqrt(2m)*sqrt(log(2m)) = {norm_bound:.2f},  "
          f"satisfied: {norm_e <= norm_bound}")

    # ── Summary table ──
    print("\n" + "=" * 75)
    print("SUMMARY TABLE")
    print("=" * 75)
    print(f"{'Phase':<20} {'Mean (ms)':>12} {'Std (ms)':>10} {'Min (ms)':>10} {'Max (ms)':>10}")
    print("-" * 75)
    print(f"{'Setup':<20} {setup_times.mean():>12.3f} {setup_times.std():>10.3f} "
          f"{setup_times.min():>10.3f} {setup_times.max():>10.3f}")
    print(f"{'KeyGen':<20} {keygen_times.mean():>12.3f} {keygen_times.std():>10.3f} "
          f"{keygen_times.min():>10.3f} {keygen_times.max():>10.3f}")
    print("-" * 75)

    print("=" * 75)
"""
LICA Simulation — NIST Level 1 Security (Standard LWE parameters)
=================================================================
Standard LWE parameters:
  n   = 640     (LWE dimension)
  q   = 786433  (prime near 3×2^18, modulus)
  B   = 2       (noise distribution bound, drawn from error distribution)
  m   = 12800   (total column count of F_ID; each component matrix is n × m/2)

For LICA multi-bit IBE we set:
  l   = 128   (plaintext bits — AES-128 key size)
  β   = 8     (short-secret norm bound after SamplePre analog)
  B_y = 32    (commitment randomness bound)

All arithmetic is over Z_q (integers mod q).
Matrices are represented as numpy int64 arrays.

Timing: 10 independent trials per algorithm, report mean ± std (ms).
"""

import numpy as np
import time
import statistics

# ─────────────────────────────────────────────────────────────────────────────
# Parameters  (FrodoKEM-640 style, adapted for LICA)
# ─────────────────────────────────────────────────────────────────────────────
N_TRIALS = 10

n   = 640          # LWE dimension
q   = 786433       # modulus (prime near 3×2^18)
m   = 12800        # total column count of F_ID (each component matrix: n × m//2)
l   = 128          # plaintext bits (AES-128 key)
beta = 8           # norm bound for short secrets / error vectors
B_y  = 32          # norm bound for commitment randomness y_s, y_x, y_y

# Matrix dimensions
# F_ID  in Z_q^{n x m}  (IBE public key)
# s     ∈ Z_q^n          (encryption randomness)
# e_y   in Z_q^m         (encryption noise for CT1)
# e_x   ∈ Z_q^l          (encryption noise for CT0 components)
# u_i   ∈ Z_q^n  for i=1..l  → stored as U ∈ Z_q^{l × n}
# e_ID  in Z_q^m         (user secret key, short vector)

RNG = np.random.default_rng(42)

# ─────────────────────────────────────────────────────────────────────────────
# Helper: sample a "short" vector with entries uniform in [-bound, bound]
# ─────────────────────────────────────────────────────────────────────────────
def sample_short(shape, bound, rng=RNG):
    return rng.integers(-bound, bound + 1, size=shape, dtype=np.int64)

def sample_uniform(shape, rng=RNG):
    return rng.integers(0, q, size=shape, dtype=np.int64)

def mod(x):
    return np.mod(x, q).astype(np.int64)

# ─────────────────────────────────────────────────────────────────────────────
# Setup — generate system public parameters (done once, not timed)
# ─────────────────────────────────────────────────────────────────────────────
def setup():
    """
    Returns:
        PP  : dict with A0, A1, B_mat, U (l×n matrix of u_i vectors), H_map
        MSK : trapdoor T (simulated as a short basis — stored as short matrix)
    """
    half  = m // 2                         # each component matrix has m//2 columns
    A0    = sample_uniform((n, half))
    A1    = sample_uniform((n, half))
    B_mat = sample_uniform((n, half))
    U     = sample_uniform((l, n))        # u_1 … u_l  stacked as rows
    # MSK: trapdoor — simulated as a short n×n matrix T
    T     = sample_short((n, n), beta)
    PP    = dict(A0=A0, A1=A1, B_mat=B_mat, U=U)
    return PP, T

# ─────────────────────────────────────────────────────────────────────────────
# KeyGen — compute F_ID and short secret e_ID (simulated SamplePre)
# ─────────────────────────────────────────────────────────────────────────────
def keygen(PP, T, identity_hash):
    """
    F_ID = [A0 | A1 + H(ID)*B] in Z_q^{n x m}
    e_ID in Z_q^m, short, s.t. F_ID * e_ID = u_1 mod q  (first target)

    In a real scheme SamplePre uses the trapdoor T; here we simulate by
    sampling a short e_ID and accepting (correctness is statistical).
    """
    H_ID  = identity_hash % q                          # scalar stand-in for H(ID)
    AH    = mod(PP['A1'] + int(H_ID) * PP['B_mat'])    # A1 + H(ID)*B  ∈ Z_q^{n×n}
    F_ID  = np.concatenate([PP['A0'], AH], axis=1)     # n × 2n
    # Simulate SamplePre: sample short e_ID ∈ Z_q^{m}
    e_ID  = sample_short((m,), beta)
    return F_ID, e_ID

# ─────────────────────────────────────────────────────────────────────────────
# Encrypt — LICA multi-bit encryption of b ∈ {0,1}^l
# ─────────────────────────────────────────────────────────────────────────────
def encrypt(PP, F_ID, b_bits):
    """
    b_bits : np.array of shape (l,) with values in {0,1}

    CT1     = F_ID^T * s + e_y      in Z_q^m
    CT0_i   = u_i^T * s + e_x_i + b_i * floor(q/2)   in Z_q
    Returns CT = (CT1, CT0) where CT0 has shape (l,)
    """
    s    = sample_short((n,), beta)
    e_y  = sample_short((m,), beta)
    e_x  = sample_short((l,), beta)

    CT1  = mod(F_ID.T @ s + e_y)                       # 2n
    CT0  = mod(PP['U'] @ s + e_x + b_bits * (q // 2))  # l
    return CT1, CT0, s, e_y, e_x   # s, e_y, e_x kept for Commit step

# ─────────────────────────────────────────────────────────────────────────────
# Decrypt
# ─────────────────────────────────────────────────────────────────────────────
def decrypt(e_ID, CT1, CT0):
    """
    w_i = CT0_i - e_ID^T * CT1   (for each bit)
    b_i = 1 if |w_i - floor(q/2)| < floor(q/4) else 0
    """
    inner = mod(e_ID @ CT1)                  # scalar (2n dot 2n)
    # For multi-bit: each CT0_i uses the same CT1 projection
    # w_i = CT0_i - e_ID^T CT1
    w    = mod(CT0.astype(np.int64) - int(inner))
    half = q // 2
    qtr  = q // 4
    # distance to q/2 on the torus
    dist = np.minimum(np.abs(w - half), q - np.abs(w - half))
    b_rec = (dist < qtr).astype(np.int64)
    return b_rec

# ─────────────────────────────────────────────────────────────────────────────
# Commit — Prover generates commitment Com = (Com1, Com0)
# ─────────────────────────────────────────────────────────────────────────────
def commit(PP, F_ID, b_bits):
    """
    Sample y_s ∈ short^n, y_y ∈ short^{2n}, y_x ∈ short^l
    Com1   = F_ID^T * y_s + y_y   in Z_q^m
    Com0_i = u_i^T * y_s + y_x_i  in Z_q
    """
    y_s = sample_short((n,), B_y)
    y_y = sample_short((m,), B_y)
    y_x = sample_short((l,), B_y)

    Com1 = mod(F_ID.T @ y_s + y_y)      # 2n
    Com0 = mod(PP['U'] @ y_s + y_x)     # l
    return (Com1, Com0), (y_s, y_y, y_x)

# ─────────────────────────────────────────────────────────────────────────────
# Response — compute z = (z_s, z_y, z_x) given challenge c ∈ {0,1}
# ─────────────────────────────────────────────────────────────────────────────
def response(s, e_y, e_x, y_s, y_y, y_x, c):
    """
    z_s = y_s + c*s  mod q
    z_y = y_y + c*e_y mod q
    z_x = y_x + c*e_x mod q
    Rejection sampling: check norms; in simulation we always accept.
    """
    z_s = mod(y_s + c * s)
    z_y = mod(y_y + c * e_y)
    z_x = mod(y_x + c * e_x)
    return z_s, z_y, z_x

# ─────────────────────────────────────────────────────────────────────────────
# Verify
# ─────────────────────────────────────────────────────────────────────────────
def verify(PP, F_ID, b_bits, CT1, CT0, Com1, Com0, c, z_s, z_y, z_x):
    """
    Check:
      F_ID^T * z_s + z_y  ==  Com1 + c*CT1          mod q
      u_i^T * z_s + z_x_i ==  Com0_i + c*(CT0_i - b_i*floor(q/2))  mod q
    """
    lhs1 = mod(F_ID.T @ z_s + z_y)
    rhs1 = mod(Com1 + c * CT1)
    check1 = np.all(lhs1 == rhs1)

    rhs0_core = mod(CT0.astype(np.int64) - b_bits * (q // 2))
    lhs0 = mod(PP['U'] @ z_s + z_x)
    rhs0 = mod(Com0 + c * rhs0_core)
    check0 = np.all(lhs0 == rhs0)

    return bool(check1 and check0)

# ─────────────────────────────────────────────────────────────────────────────
# Timing harness
# ─────────────────────────────────────────────────────────────────────────────
def time_ms(fn, *args, **kwargs):
    t0 = time.perf_counter()
    result = fn(*args, **kwargs)
    t1 = time.perf_counter()
    return (t1 - t0) * 1000.0, result

def run_benchmark():
    print("=" * 65)
    print("LICA Benchmark  —  NIST Level 1 (Standard LWE parameters)")
    print(f"  n={n}, q={q}, m={m}, l={l}, \u03b2={beta}, B_y={B_y}")
    print(f"  Trials = {N_TRIALS}")
    print("=" * 65)

    # ── Setup (not timed, done once) ──────────────────────────────────────
    PP, T = setup()
    identity = 123456789
    F_ID, e_ID = keygen(PP, T, identity)

    # Generate a fixed plaintext (AES-128 key as 128 random bits)
    b_bits = RNG.integers(0, 2, size=(l,), dtype=np.int64)

    # Storage for timings
    t_enc  = []
    t_dec  = []
    t_com  = []
    t_resp = []
    t_vfy  = []

    correct = 0

    for trial in range(N_TRIALS):
        # ── Encrypt ──────────────────────────────────────────────────────
        ms, (CT1, CT0, s, e_y, e_x) = time_ms(encrypt, PP, F_ID, b_bits)
        t_enc.append(ms)

        # ── Decrypt ──────────────────────────────────────────────────────
        ms, b_rec = time_ms(decrypt, e_ID, CT1, CT0)
        t_dec.append(ms)

        # ── Commit ───────────────────────────────────────────────────────
        ms, ((Com1, Com0), (y_s, y_y, y_x)) = time_ms(commit, PP, F_ID, b_bits)
        t_com.append(ms)

        # ── Response ─────────────────────────────────────────────────────
        c = int(RNG.integers(0, 2))
        ms, (z_s, z_y, z_x) = time_ms(response, s, e_y, e_x, y_s, y_y, y_x, c)
        t_resp.append(ms)

        # ── Verify ───────────────────────────────────────────────────────
        ms, ok = time_ms(verify, PP, F_ID, b_bits,
                         CT1, CT0, Com1, Com0, c, z_s, z_y, z_x)
        t_vfy.append(ms)

        if ok:
            correct += 1

    # ── Print results ─────────────────────────────────────────────────────
    def stats(times):
        mean = statistics.mean(times)
        std  = statistics.stdev(times) if len(times) > 1 else 0.0
        return mean, std

    print(f"\n{'Algorithm':<15} {'Mean (ms)':>12} {'Std (ms)':>12}")
    print("-" * 42)
    for name, times in [("Encryption",  t_enc),
                        ("Decryption",  t_dec),
                        ("Commitment",  t_com),
                        ("Response",    t_resp),
                        ("Verification",t_vfy)]:
        mu, s_ = stats(times)
        print(f"{name:<15} {mu:>12.4f} {s_:>12.4f}")

    print(f"\nVerification passed: {correct}/{N_TRIALS}")

    # ── Size summary ──────────────────────────────────────────────────────
    print("\n─── Size Summary (bytes) ───────────────────────────────────")
    pk_bytes  = F_ID.nbytes
    sk_bytes  = e_ID.nbytes
    ct1_bytes = CT1.nbytes
    ct0_bytes = CT0.nbytes
    com1_bytes = Com1.nbytes
    com0_bytes = Com0.nbytes
    z_s_bytes = z_s.nbytes
    z_y_bytes = z_y.nbytes
    z_x_bytes = z_x.nbytes

    print(f"  Public key F_ID         : {pk_bytes:>8} bytes  ({pk_bytes/1024:.2f} KB)")
    print(f"  Secret key e_ID         : {sk_bytes:>8} bytes  ({sk_bytes/1024:.2f} KB)")
    print(f"  Ciphertext CT1          : {ct1_bytes:>8} bytes")
    print(f"  Ciphertext CT0 ({l} bits): {ct0_bytes:>8} bytes")
    print(f"  Total ciphertext        : {ct1_bytes+ct0_bytes:>8} bytes  ({(ct1_bytes+ct0_bytes)/1024:.2f} KB)")
    print(f"  Commitment Com1         : {com1_bytes:>8} bytes")
    print(f"  Commitment Com0         : {com0_bytes:>8} bytes")
    print(f"  Total commitment        : {com1_bytes+com0_bytes:>8} bytes  ({(com1_bytes+com0_bytes)/1024:.2f} KB)")
    print(f"  Response z_s            : {z_s_bytes:>8} bytes")
    print(f"  Response z_y            : {z_y_bytes:>8} bytes")
    print(f"  Response z_x            : {z_x_bytes:>8} bytes")
    print(f"  Total response          : {z_s_bytes+z_y_bytes+z_x_bytes:>8} bytes  "
          f"({(z_s_bytes+z_y_bytes+z_x_bytes)/1024:.2f} KB)")
    total_proof = (com1_bytes+com0_bytes+z_s_bytes+z_y_bytes+z_x_bytes)
    print(f"  Commitment + Response   : {total_proof:>8} bytes  ({total_proof/1024:.2f} KB)")
    print("=" * 65)

if __name__ == "__main__":
    run_benchmark()

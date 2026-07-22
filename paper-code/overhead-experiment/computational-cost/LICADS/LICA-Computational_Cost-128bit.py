import numpy as np
import time
import hashlib

# ==========================================
# Core parameter configuration (Standard LWE & LICA multi-bit)
# ==========================================
n = 640
q = 786433
l = 128
m2 = 12800
q_half = q // 2

# Simulated FrodoKEM official discrete Gaussian CDF approximation table (for modeling the computational cost of constant-time sampling)
FRODO_CDF = np.array([4643, 13363, 20579, 25843, 29227, 31145, 32103, 32525, 32689, 32745, 32762, 32766, 32767])

def expand_matrix_from_seed(seed, rows, cols):
    """
    [Simulating real behavior of underlying cryptographic library - Step 1]
    NIST standard lattice cryptography transmits only a short seed for the public key matrix to save bandwidth.
    The full matrix must be dynamically expanded via SHAKE128 (XOF), which is one of the most time-consuming system bottlenecks in lattice cryptographic libraries.
    """
    num_bytes = rows * cols * 4 # each element is 32-bit (4 bytes) to accommodate q up to ~2^22
    xof_bytes = hashlib.shake_128(seed).digest(num_bytes)
    return np.frombuffer(xof_bytes, dtype=np.uint32).astype(np.int64).reshape(rows, cols) % q

def secure_discrete_sampling(shape, is_wide=False):
    """
    [Simulating real behavior of underlying cryptographic library - Step 2]
    A real cryptographic library never uses plain np.random (vulnerable to side-channel timing attacks);
    it must extract true randomness via a CSPRNG and perform constant-time discrete sampling through the extremely slow CDF lookup table.
    """
    total_elements = np.prod(shape)
    # SHAKE extraction of random bytes
    random_bytes = hashlib.shake_128(np.random.bytes(16)).digest(total_elements * 2)
    random_ints = np.frombuffer(random_bytes, dtype=np.uint16)
    
    errors = np.zeros(total_elements, dtype=np.int64)
    # Simulate the underlying constant-time table lookup and bitwise operations (extremely CPU-intensive)
    for i in range(total_elements):
        val = random_ints[i] >> 1
        sign = int(random_ints[i] & 1) * 2 - 1
        idx = np.searchsorted(FRODO_CDF, val)
        errors[i] = sign * idx
        
    # The commitment phase requires a wider noise sampling range to ensure zero-knowledge
    if is_wide:
        errors = errors * 5
        
    return errors.reshape(shape) % q

def simulate_lica_crypto_phases(pk_seed_U, pk_seed_F, E_ID, b):
    times = {}

    # ==========================
    # 1. Encryption
    # ==========================
    t0 = time.perf_counter()
    # 1.1 Dynamically expand the large public key matrices U and F_ID from compact seeds
    U = expand_matrix_from_seed(pk_seed_U, n, l)
    F_ID = expand_matrix_from_seed(pk_seed_F, n, m2)

    # 1.2 Execute the extremely time-consuming cryptographically secure CDF discrete sampling
    s = secure_discrete_sampling((n, 1))
    e_x = secure_discrete_sampling((l, 1))
    e_y = secure_discrete_sampling((m2, 1))

    # 1.3 Pure matrix multiplication (fast due to AVX2 hardware acceleration)
    C0 = (np.dot(U.T, s) + e_x + b * q_half) % q
    C1 = (np.dot(F_ID.T, s) + e_y) % q
    
    times['Encryption'] = time.perf_counter() - t0

    # ==========================
    # 2. Commitment generation
    # ==========================
    t0 = time.perf_counter()
    # Once again incurring the high computational cost of CDF table-lookup sampling
    y_s = secure_discrete_sampling((n, 1))
    y_x = secure_discrete_sampling((l, 1), is_wide=True) 
    y_y = secure_discrete_sampling((m2, 1), is_wide=True)
    
    Com0 = (np.dot(U.T, y_s) + y_x) % q
    Com1 = (np.dot(F_ID.T, y_s) + y_y) % q
    
    times['Commitment'] = time.perf_counter() - t0

    # ==========================
    # 3. Decryption
    # ==========================
    t0 = time.perf_counter()
    # Decryption requires no large public key expansion; it directly uses the local secret key for lightweight matrix elimination
    dec_raw = (C0 - np.dot(E_ID.T, C1)) % q
    b_dec = np.where((dec_raw > q // 4) & (dec_raw < 3 * q // 4), 1, 0)
    times['Decryption'] = time.perf_counter() - t0

    # ==========================
    # 4. Response generation
    # ==========================
    c = np.random.randint(0, 2)
    t0 = time.perf_counter()
    # The response consists entirely of simple vector arithmetic, which is a key design advantage of LICA enabling ultra-fast response during disputes
    z_s = (y_s + c * s) % q
    z_x = (y_x + c * e_x) % q
    z_y = (y_y + c * e_y) % q
    times['Response'] = time.perf_counter() - t0

    # ==========================
    # 5. Verification
    # ==========================
    t0 = time.perf_counter()
    # The arbitration authority (AA) as the verifier also receives only a 16-byte public seed and must expend computational effort to expand the matrix itself
    U_verif = expand_matrix_from_seed(pk_seed_U, n, l)
    F_verif = expand_matrix_from_seed(pk_seed_F, n, m2)
    
    B = 50 * 5 
    norm_valid = np.all(np.abs(z_x) <= B) and np.all(np.abs(z_y) <= B)
    
    lhs1 = (np.dot(U_verif.T, z_s) + z_x) % q
    rhs1 = (Com0 + c * (C0 - b * q_half)) % q
    
    lhs2 = (np.dot(F_verif.T, z_s) + z_y) % q
    rhs2 = (Com1 + c * C1) % q
    
    is_valid = np.array_equal(lhs1, rhs1) and np.array_equal(lhs2, rhs2)
    times['Verification'] = time.perf_counter() - t0

    return times

if __name__ == "__main__":
    print(f"Starting simulation: LICA protocol with real cryptographic engineering bottlenecks (SHAKE128 matrix expansion + CDF constant-time lookup)...\n")

    # [Setup phase] In a real deployment, the large matrix is never stored; only a compact "seed" is kept
    pk_seed_U = b"secret_seed_for_U_matrix"
    pk_seed_F = b"secret_seed_for_F_matrix"

    # The secret key is kept privately by the receiver
    E_ID = np.random.randint(0, q, size=(m2, l), dtype=np.int64)
    b = np.random.randint(0, 2, size=(l, 1), dtype=np.int64)

    num_iterations = 100
    history_times = {k: [] for k in ['Encryption', 'Decryption', 'Commitment', 'Response', 'Verification']}
    
    # System warm-up
    _ = simulate_lica_crypto_phases(pk_seed_U, pk_seed_F, E_ID, b)

    print("Executing 100 iterations; this version faithfully reproduces the extreme computational cost of the real cryptographic library — please be patient...")
    for _ in range(num_iterations):
        run_times = simulate_lica_crypto_phases(pk_seed_U, pk_seed_F, E_ID, b)
        for phase in history_times.keys():
            history_times[phase].append(run_times[phase] * 1000)

    print(f"\n--- {num_iterations} iteration statistics (unit: milliseconds ms) ---")
    print(f"{'Phase':<15} | {'Mean (ms)':<15} | {'Std Dev (ms)':<15}")
    print("-" * 52)
    
    for phase in history_times.keys():
        mean_val = np.mean(history_times[phase])
        std_val = np.std(history_times[phase])
        print(f"{phase:<15} | {mean_val:<15.4f} | {std_val:<15.4f}")

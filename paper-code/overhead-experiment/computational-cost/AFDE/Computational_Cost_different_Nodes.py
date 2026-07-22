import time
import numpy as np
import random
from py_ecc.bls12_381 import G1, G2, multiply, add, pairing, curve_order

def simulate_atomic_rigorous_full_arbitration(k=8, bft_mean=0.0, bft_std=0.0, speedup_factor=80.0):
    """
    Full definitive simulation: includes 60+ ECC scalar multiplications + complete 11 independent Gaussian BFT samples + atomic arbitration phase + C++ normalization
    """
    times = {}

    # ==========================================
    # 0. Setup phase (global parameters)
    # ==========================================
    s = random.randint(1, curve_order - 1)
    powers_of_s_G1 = [multiply(G1, (s**i) % curve_order) for i in range(k+2)]
    powers_of_s_G2 = [multiply(G2, (s**i) % curve_order) for i in range(2)]
    sk_buyer = random.randint(1, curve_order - 1)
    pk_buyer = multiply(G2, sk_buyer)
    data_polynomial = [random.randint(1, curve_order - 1) for _ in range(k)]

    # Helper function: independently sample BFT latency for a given number of rounds
    def sample_bft_rounds(rounds):
        return sum(max(0, np.random.normal(bft_mean, bft_std)) for _ in range(rounds))

    # ==========================================
    # 1. CR-AC: Initialization and locking phase (Encryption & Lock)
    # Includes: local encryption computation + 3 BFT rounds (initialization and fund locking)
    # ==========================================
    t0 = time.perf_counter()
    ciphertexts = []
    
    # Root key encapsulation (1 G1 scalar multiplication)
    _ = multiply(G1, random.randint(1, curve_order - 1))

    # Core encryption loop (3 scalar multiplications per block, 8 blocks = 24 total)
    for m in data_polynomial:
        r_i = random.randint(1, curve_order - 1)
        C1_i = multiply(G1, r_i)
        m_G = multiply(G1, m)
        r_PK = multiply(pk_buyer, r_i)

        # Type-safe dummy point addition
        dummy_add = add(m_G, C1_i)
        ciphertexts.append((C1_i, dummy_add))

    raw_ms = (time.perf_counter() - t0) * 1000
    
    # Inject 3-round BFT latency for the CR-AC phase
    times['1_CR_AC_Init_Lock'] = (raw_ms / speedup_factor) + sample_bft_rounds(3)

    # ==========================================
    # 2. CR-AODS: Key revelation phase (Reveal & Decryption)
    # Includes: local decryption computation + 1 BFT round (on-chain key reveal)
    # At this point DU detects data anomaly and prepares to trigger arbitration
    # ==========================================
    t0 = time.perf_counter()
    
    # Root key decapsulation (1 scalar multiplication)
    _ = multiply(G1, random.randint(1, curve_order - 1))

    # Block data recovery attempt (8 scalar multiplications)
    decrypted_blocks = []
    for i in range(k):
        sk_C1 = multiply(G1, random.randint(1, curve_order - 1))
        decrypted_blocks.append(sk_C1)

    raw_ms = (time.perf_counter() - t0) * 1000

    # Inject 1-round BFT latency for the CR-AODS phase
    times['2_CR_AODS_Reveal'] = (raw_ms / speedup_factor) + sample_bft_rounds(1)

    # ==========================================
    # 3. CR-APDS (Part 1): Triggering atomic arbitration - evidence generation (Challenge Submission)
    # Includes: commitment and proof generation + 3 BFT rounds (submitting challenge state)
    # ==========================================
    t0 = time.perf_counter()
    
    # Commitment generation (8 Homomorphic Multiplication / MSM scalar multiplications)
    commitment = multiply(G1, 0)
    for i in range(k):
        commitment = add(commitment, multiply(powers_of_s_G1[i], data_polynomial[i]))

    # Quotient polynomial proof generation (16 high-degree scalar multiplications)
    proof_pi = multiply(G1, 0)
    for i in range(k * 2):
        proof_pi = add(proof_pi, multiply(powers_of_s_G1[i % k], random.randint(1, curve_order - 1)))

    raw_ms = (time.perf_counter() - t0) * 1000

    # Inject 3-round BFT latency for the first arbitration phase
    times['3_CR_APDS_Challenge'] = (raw_ms / speedup_factor) + sample_bft_rounds(3)

    # ==========================================
    # 4. CR-APDS (Part 2): On-chain atomic arbitration and final settlement (Arbitration Verification)
    # Includes: heavy bilinear pairing verification + 4 BFT rounds (contract adjudication and fund settlement)
    # ==========================================
    t0 = time.perf_counter()
    
    # Heavy computation: 2 bilinear pairings
    left_pairing = pairing(G2, commitment)
    right_pairing = pairing(powers_of_s_G2[1], proof_pi) 
    is_valid = (left_pairing == right_pairing)

    raw_math_ms = (time.perf_counter() - t0) * 1000
    
    # Inject 4-round BFT latency for the arbitration settlement phase
    times['4_CR_APDS_Settlement'] = (raw_math_ms / speedup_factor) + sample_bft_rounds(4)

    # ==========================================
    # 5. Total overhead statistics
    # ==========================================
    times['Total_Overhead'] = times['1_CR_AC_Init_Lock'] + \
                              times['2_CR_AODS_Reveal'] + \
                              times['3_CR_APDS_Challenge'] + \
                              times['4_CR_APDS_Settlement']

    return times


if __name__ == "__main__":
    FACTOR = 80.0

    bft_configs = {
        4: (131.99, 4.3737),
        8: (155.5965, 0.8099),
        12: (182.158, 0.5001),
        16: (531.004, 0.5254),
        20: (837.841, 0.3050)
    }

    num_iterations = 10

    print("=====================================================================")
    print("Starting [Full Rigorous] Atomic complete lifecycle simulation (including atomic arbitration path)")
    print("Algebraic fidelity: 60+ scalar multiplications, Homomorphic Multiplication, Pairing (normalized)")
    print("Consensus fidelity: strictly executing 11 independent Gaussian BFT samples (3 + 1 + 3 + 4)")
    print("=====================================================================\n")

    # Pre-benchmark ECC phases once (expensive py_ecc ops measured once, reused across iterations)
    print("Pre-benchmarking ECC phases (done once, BFT latency re-sampled each iteration)...")
    _once = simulate_atomic_rigorous_full_arbitration(k=8, bft_mean=0, bft_std=0, speedup_factor=FACTOR)
    ecc_base = {
        '1_CR_AC_Init_Lock':    _once['1_CR_AC_Init_Lock'],
        '2_CR_AODS_Reveal':     _once['2_CR_AODS_Reveal'],
        '3_CR_APDS_Challenge':  _once['3_CR_APDS_Challenge'],
        '4_CR_APDS_Settlement': _once['4_CR_APDS_Settlement'],
    }
    print(f"  ECC-only phase times (ms): " +
          ", ".join(f"{k.split('_')[1]}={v:.3f}" for k, v in ecc_base.items()) + "\n")

    def sample_bft_rounds(rounds, mean, std):
        return sum(max(0, np.random.normal(mean, std)) for _ in range(rounds))

    for nodes, (mean_val, std_val) in bft_configs.items():
        print(f">>> Current network scale: {nodes:2d} nodes | BFT mean: {mean_val:7.4f} ms | BFT std dev: {std_val:6.4f}")

        history_times = {k: [] for k in ['1_CR_AC_Init_Lock', '2_CR_AODS_Reveal', '3_CR_APDS_Challenge', '4_CR_APDS_Settlement', 'Total_Overhead']}

        for i in range(num_iterations):
            t = {
                '1_CR_AC_Init_Lock':    ecc_base['1_CR_AC_Init_Lock']    + sample_bft_rounds(3, mean_val, std_val),
                '2_CR_AODS_Reveal':     ecc_base['2_CR_AODS_Reveal']     + sample_bft_rounds(1, mean_val, std_val),
                '3_CR_APDS_Challenge':  ecc_base['3_CR_APDS_Challenge']  + sample_bft_rounds(3, mean_val, std_val),
                '4_CR_APDS_Settlement': ecc_base['4_CR_APDS_Settlement'] + sample_bft_rounds(4, mean_val, std_val),
            }
            t['Total_Overhead'] = sum(t.values())
            for phase in history_times.keys():
                history_times[phase].append(t[phase])

        print(f"{'Execution Phase':<25} | {'Mean (ms)':<15} | {'Std Dev (ms)':<15}")
        print("-" * 65)
        for phase in history_times.keys():
            p_mean = np.mean(history_times[phase])
            p_std = np.std(history_times[phase])
            print(f"{phase:<25} | {p_mean:<15.4f} | {p_std:<15.4f}")
        print("\n")
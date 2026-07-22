import numpy as np

# 1. Base parameter definitions (Mean, Std)
AE = (38.3165, 1.3719)  # Asymmetric encryption
AD = (80.2156, 4.5074)  # Asymmetric decryption
H_mean = 0.3            # Hash mean latency
H_std = 0.02            # [Correction 1] Added Hash standard deviation to model CPU cache jitter under high concurrency
S = (1.4827, 0.0528)    # Signature latency reference value

# SE, SD (symmetric encryption/decryption): corresponding to {2000, 4000, 8000, 12000, 16000} bit
SE_list = [
    (0.009578, 0.004721), (0.009554, 0.002717), (0.010263, 0.006161), 
    (0.008645, 0.006673), (0.008776, 0.005874)
]
SD_list = [
    (0.009338, 0.001633), (0.009677, 0.00162), (0.009737, 0.002452), 
    (0.00804, 0.002392), (0.008875, 0.00401)
]
bit_sizes = [2000, 4000, 8000, 12000, 16000]

# BFT node base latency: {number of nodes: (mean latency, standard deviation)}
BFT_nodes = {
    4: (131.99, 4.3737),
    8: (155.5965, 0.8099),
    12: (182.158, 0.5001),
    16: (531.004, 0.5254),
    20: (837.841, 0.3050)
}

# BFT concurrent dynamic latency (with 16 nodes): {Q: mean latency}
BFT_Q_load = {
    100: 553.5,
    200: 1062,
    400: 1986.4,
    600: 3190.9,
    800: 3636.5
}

def calculate_overhead(Q, dynamic_bft_stat, fixed_bft_stat, num_dynamic, num_fixed, bit_index):
    d_bft_m, d_bft_s = dynamic_bft_stat
    f_bft_m, f_bft_s = fixed_bft_stat
    se_m, se_s = SE_list[bit_index]
    sd_m, sd_s = SD_list[bit_index]
    
    # Mean computation
    total_mean = (3 * S[0] + 
                  3 * Q * H_mean + 
                  (num_dynamic * d_bft_m + num_fixed * f_bft_m) + 
                  2 * AE[0] + 2 * se_m + 
                  2 * AD[0] + 2 * sd_m)
    
    # Standard deviation computation
    # [Correction 2] Introduce 3 * Q * (H_std**2) to expose the cumulative variance of high-concurrency computation
    total_var = (3 * (S[1]**2) + 
                 3 * Q * (H_std**2) + 
                 num_dynamic * (d_bft_s**2) + 
                 num_fixed * (f_bft_s**2) + 
                 2 * (AE[1]**2) + 2 * (se_s**2) + 
                 2 * (AD[1]**2) + 2 * (sd_s**2))
    
    return total_mean, np.sqrt(total_var)

# --- Print results ---
print(f"{'Test Scenario':<18} | {'Variable':<10} | {'Mean (ms)':<12} | {'Std (ms)':<12}")
print("-" * 65)

# Scenario 1: Q=1, bit=2000, varying number of nodes
for nodes, stat in BFT_nodes.items():
    m, s = calculate_overhead(1, stat, (0,0), 10, 0, 0)
    print(f"{'1.Varying nodes':<14} | {nodes:<10} | {m:<12.4f} | {s:<12.4f}")

print("-" * 65)

# Scenario 2: Nodes=16, bit=2000, varying Q
fixed_16_stat = BFT_nodes[16] # (531.004, 0.5254)
for Q_val, bft_m in BFT_Q_load.items():
    # [Correction 3] Network congestion rule: higher mean network latency inevitably causes greater jitter.
    # Dynamically amplify the BFT standard deviation proportional to the latency growth ratio.
    scale_factor = bft_m / BFT_nodes[16][0]
    dynamic_std = BFT_nodes[16][1] * scale_factor
    dynamic_stat = (bft_m, dynamic_std)

    m, s = calculate_overhead(Q_val, dynamic_stat, fixed_16_stat, 7, 3, 0)
    print(f"{'2.Varying requests Q':<14} | {Q_val:<10} | {m:<12.4f} | {s:<12.4f}")

print("-" * 65)

# Scenario 3: Nodes=16, Q=1, varying plaintext size
for i, size in enumerate(bit_sizes):
    m, s = calculate_overhead(1, BFT_nodes[16], (0,0), 10, 0, i)
    # [Correction 4] SE/SD standard deviation is extremely small (~0.004 level) and would be masked by the large variance of AD (4.5074).
    # Increasing std dev display precision to 6 decimal places allows observation of micro-scale computational perturbations from variable plaintext sizes.
    print(f"{'3.Varying plaintext':<14} | {str(size)+'b':<10} | {m:<12.4f} | {s:<12.6f}")
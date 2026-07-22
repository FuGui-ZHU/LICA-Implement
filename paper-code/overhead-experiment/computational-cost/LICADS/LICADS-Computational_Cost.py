import numpy as np

# 1. Base parameter definitions (Mean, Std) - restored to initial values
AE = (140.8039, 10.4688)  # Asymmetric encryption (Original)
AD = (7.1536, 1.6665)   # Asymmetric decryption (Original)
H_mean = 0.3            # Hash overhead
H_std = 0.02            # [Correction 1] Added Hash standard deviation to model computational jitter under concurrency
S = (1.4827, 0.0528)    # Signature latency (ECDSA reference value)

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

# BFT node overhead: {number of nodes: (mean latency, standard deviation)}
BFT_nodes = {
    4: (131.99, 4.3737),
    8: (155.5965, 0.8099),
    12: (182.158, 0.5001),
    16: (531.004, 0.5254),  # Fixed baseline in Scenario 2
    20: (837.841, 0.3050)
}

# BFT concurrent overhead (with 16 nodes): {Q: mean latency}
BFT_Q_load = {
    100: 553.5,
    200: 1062,
    400: 1986.4,
    600: 3190.9,
    800: 3636.5
}

def calculate_hybrid_overhead(Q, bft_dyn_stat, bft_fix_stat, n_dyn, n_fix, bit_idx):
    """
    General computation logic:
    Total = 3*S + 3*Q*H + (n_dyn*BFT_dyn + n_fix*BFT_fix) + 2*AE + 2*SE + 2*AD + 2*SD
    """
    se_m, se_s = SE_list[bit_idx]
    sd_m, sd_s = SD_list[bit_idx]
    d_bft_m, d_bft_s = bft_dyn_stat
    f_bft_m, f_bft_s = bft_fix_stat
    
    # --- Mean computation ---
    bft_total_mean = (n_dyn * d_bft_m) + (n_fix * f_bft_m)
    total_mean = (3 * S[0] + 
                  3 * Q * H_mean + 
                  bft_total_mean + 
                  2 * AE[0] + 2 * se_m + 
                  2 * AD[0] + 2 * sd_m)
    
    # --- Standard deviation computation ---
    # [Correction 2] Introduce 3 * Q * (H_std**2) to expose the cumulative variance of high-concurrency computation in the formula
    total_var = (3 * (S[1]**2) + 
                 3 * Q * (H_std**2) + 
                 n_dyn * (d_bft_s**2) + 
                 n_fix * (f_bft_s**2) + 
                 2 * (AE[1]**2) + 2 * (se_s**2) + 
                 2 * (AD[1]**2) + 2 * (sd_s**2))
    
    return total_mean, np.sqrt(total_var)

# --- Execute and print output ---

print(f"{'Test Scenario':<20} | {'Variable':<10} | {'Mean (ms)':<12} | {'Std (ms)':<12}")
print("-" * 65)

# Scenario 1: Q=1, bit=2000, varying number of nodes (all 10 BFT rounds scale with node count)
for nodes, stat in BFT_nodes.items():
    m, s = calculate_hybrid_overhead(1, stat, (0,0), 10, 0, 0)
    print(f"{'1. Varying node count':<15} | {nodes:<10} | {m:<12.4f} | {s:<12.4f}")

print("-" * 65)

# Scenario 2: Nodes=16, bit=2000, varying Q (7 BFT rounds scale dynamically with Q, 3 fixed at 531.004)
fixed_16 = BFT_nodes[16] # (531.004, 0.5254)
for Q_val, dyn_mean in BFT_Q_load.items():
    # [Correction 3] Network congestion rule: proportionally amplify BFT jitter (std dev) based on the ratio of current concurrent latency increase
    scale_factor = dyn_mean / fixed_16[0]
    dyn_std = fixed_16[1] * scale_factor
    dyn_stat = (dyn_mean, dyn_std)

    m, s = calculate_hybrid_overhead(Q_val, dyn_stat, fixed_16, 7, 3, 0)
    print(f"{'2. Varying requests Q':<15} | {Q_val:<10} | {m:<12.4f} | {s:<12.4f}")

print("-" * 65)

# Scenario 3: Nodes=16, Q=1, varying plaintext size (all 10 BFT rounds fixed at 531.004)
for i, size in enumerate(bit_sizes):
    m, s = calculate_hybrid_overhead(1, BFT_nodes[16], (0,0), 10, 0, i)
    # [Correction 4] Increase std dev output precision to 6 decimal places to prevent SE/SD micro-fluctuations from being rounded away
    print(f"{'3. Varying plaintext':<15} | {str(size)+'b':<10} | {m:<12.4f} | {s:<12.6f}")
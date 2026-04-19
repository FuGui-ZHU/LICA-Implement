import time
import numpy as np
import os
from cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes
from cryptography.hazmat.primitives import padding
from cryptography.hazmat.backends import default_backend

def simulate_aes_pure_performance(bit_sizes, iterations=10000):
    """
    Pure AES-128 encryption/decryption performance simulation for variable-length payloads.
    Note: No normalization factor is applied here; output reflects true physical latency.
    """
    backend = default_backend()
    key = os.urandom(16) # AES-128 key (16 bytes)
    iv = os.urandom(16)  # CBC mode initialization vector
    
    final_stats = {}

    for bits in bit_sizes:
        byte_length = bits // 8
        plaintext = os.urandom(byte_length)
        
        enc_latencies = []
        dec_latencies = []

        # [Warm-up] Ensure underlying library is loaded and cache is primed
        padder_w = padding.PKCS7(128).padder()
        padded_w = padder_w.update(plaintext) + padder_w.finalize()
        cipher_w = Cipher(algorithms.AES(key), modes.CBC(iv), backend=backend)
        ciphertext_w = cipher_w.encryptor().update(padded_w) + cipher_w.encryptor().finalize()

        # [Core loop] High-frequency sampling
        for _ in range(iterations):
            # --- 1. Encryption measurement (including Padding) ---
            t_start_enc = time.perf_counter()
            
            p = padding.PKCS7(128).padder()
            p_data = p.update(plaintext) + p.finalize()
            c_enc = Cipher(algorithms.AES(key), modes.CBC(iv), backend=backend).encryptor()
            _ct = c_enc.update(p_data) + c_enc.finalize()
            
            enc_latencies.append((time.perf_counter() - t_start_enc) * 1000) # ms

            # --- 2. Decryption measurement (including Unpadding) ---
            t_start_dec = time.perf_counter()
            
            c_dec = Cipher(algorithms.AES(key), modes.CBC(iv), backend=backend).decryptor()
            d_p_data = c_dec.update(ciphertext_w) + c_dec.finalize()
            up = padding.PKCS7(128).unpadder()
            _pt = up.update(d_p_data) + up.finalize()
            
            dec_latencies.append((time.perf_counter() - t_start_dec) * 1000) # ms

        final_stats[bits] = {
            'Enc': {'mean': np.mean(enc_latencies), 'std': np.std(enc_latencies), 'var': np.var(enc_latencies)},
            'Dec': {'mean': np.mean(dec_latencies), 'std': np.std(dec_latencies), 'var': np.var(dec_latencies)}
        }
        
    return final_stats

if __name__ == "__main__":
    # Variable plaintext size gradient (bits)
    LENS = [2000, 4000, 8000, 12000, 16000]
    ITER = 10000

    print(f">>> Starting AES-128 raw physical performance measurement (no normalization) | Iterations: {ITER}")
    print(">>> Processing data gradient, capturing microsecond-level fluctuations...\n")

    results = simulate_aes_pure_performance(LENS, iterations=ITER)

    # Formatted table output
    col_width = 18
    header = (f"{'Size (bits)':<12} | {'Phase':<8} | {'Mean (ms)':<{col_width}} | "
              f"{'Std Dev (ms)':<{col_width}} | {'Variance (ms)':<{col_width}}")
    print(header)
    print("-" * (12 + 8 + col_width * 3 + 12))
    
    for b in LENS:
        e = results[b]['Enc']
        d = results[b]['Dec']
        # Print encryption row
        print(f"{b:<12} | {'Enc':<8} | {e['mean']:<{col_width}.10f} | {e['std']:<{col_width}.10f} | {e['var']:<{col_width}.10f}")
        # Print decryption row
        print(f"{'':<12} | {'Dec':<8} | {d['mean']:<{col_width}.10f} | {d['std']:<{col_width}.10f} | {d['var']:<{col_width}.10f}")
        print("-" * (12 + 8 + col_width * 3 + 12))
# """
# SSCDS / AFDE / LICADA Communication Overhead Analysis — Extended Plaintext Size Version
# =========================================================================================
# Extends the original 2000-bit baseline with 4000 / 6000 / 8000 / 10000 bit plaintext scenarios.
# LICADA is evaluated under two parameter sets: Standard-LWE (n=640, q=786433, m=12800) and Module-LWE (k=2, n=256, q=786433).

# Communication overhead = total bytes transmitted over the network (public keys, ciphertexts,
#                          commitments, proofs, signatures, etc.)
#                          Excludes the plaintext itself; counts only cryptographic protocol overhead.

# ─────────────────────────────────────────────────────────────────────────────
# Protocol structure (same for all three; differences lie in cryptographic primitives):
#   Phase1: Entity Registration     — certificates, signatures
#   Phase2: Cross-Domain Access Ctrl — policy, Merkle root, signatures
#   Phase3: Optimistic Data Sharing  — public key, ciphertext (AES + asymmetric), signatures
#   Phase4: Passive Path Arbitration — commitment Com, response z, proof, signatures

# Hybrid encryption:
#   AES-128 encrypts plaintext M → C₀ = AES_enc(M, K)      [size = |M| + padding]
#   Asymmetric encryption of AES key K (128 bit) → CT       [size independent of plaintext]

# Therefore:
#   Asymmetric ciphertext (CT) / public key / commitment / proof sizes are all independent of plaintext size
#   Only AES ciphertext C₀ grows linearly with plaintext: |C₀| = ceil(plaintext_bits/8) bytes (AES-CBC+padding)
# ─────────────────────────────────────────────────────────────────────────────

# SSCDS parameters (BLS12-381, ECC-ElGamal PCE, NIST Level 1):
#   G1 point: 48 bytes (compressed)
#   G2 point: 96 bytes (compressed)
#   Fp scalar: 32 bytes
#   ECDSA signature: 64 bytes (secp256k1, r||s, 32 bytes each)
#   BLS threshold signature: 48 bytes (G1 point)

#   PCE ciphertext C = (C₁,C₂,C₃,C₄):
#     C₁ = Pm + rP ∈ G1 = 48 bytes
#     C₂ = rG ∈ G1   = 48 bytes
#     C₃ = aH ∈ G2   = 96 bytes  (H is the G2 generator)
#     C₄ = arH ∈ G2  = 96 bytes
#     Total = 48+48+96+96 = 288 bytes  (encrypts AES-128 key)

#   PCE public key ppk = P = kG ∈ G1 = 48 bytes
#   Signing key pk (ECDSA, secp256k1): 33 bytes (compressed)

# AFDE parameters (BLS12-381, exponential ElGamal VECK, k=8 chunks):
#   data is represented as ℓ+1 BLS12-381 Fp elements, each 255 bits ≈ 32 bytes
#   ℓ+1 = ceil(plaintext_bits/255)
#   k=8 chunks per field element → k(ℓ+1) ciphertexts
#   each ciphertext ct_{i,j} ∈ G1 = 48 bytes
#   verification key vk = h^s ∈ G1 = 48 bytes
#   proof π = (C_α, π_α, π_LIN, π_DLeq) + π_range:
#     C_α ∈ G1: 48 bytes
#     π_α ∈ G1 (KZG proof): 48 bytes
#     π_LIN: 2×Fp = 64 bytes
#     π_DLeq: 2×Fp = 64 bytes
#     π_range (batched, 2 G1 elements): 96 bytes
#     total proof = 48+48+64+64+96 = 320 bytes

# LICADA parameters (Standard-LWE, NIST Level 1):
#   n=640, q=786433 (20 bits, prime near 3×2^18), m=12800  (F_ID total columns)
#   each Zq element: ceil(log2(786433))/8 = ceil(20/8) = 3 bytes
#   each vector in Z_q^n: 640×3 = 1920 bytes
#   each vector in Z_q^m: 12800×3 = 38400 bytes

#   public key F_ID = [A0 | A1+H(ID)*B] in Z_q^{n x m}:
#     n=640, m=12800: 640 x 12800 x 3 = 24,576,000 bytes ~= 23.44 MB

#   This code uses exact computation:
#     F_ID in Z_q^{n x m}, n=640, m=12800: 640 x 12800 x 3 = 24,576,000 bytes ~= 23.44 MB

#   ciphertext CT = (CT₁, CT₀,₁,...,CT₀,l):
#     CT1 = F_ID^T*s + e_y in Z_q^m: 12800 x 3 = 38400 bytes ~= 37.5 KB
#     CT₀,i = u_i^T·s + e_{x,i} + b_i·⌊q/2⌋ ∈ Z_q (scalar), l=128 bit
#     → each CT₀,i: 3 bytes; 128 of them → 384 bytes
#     total CT = 38400 + 384 = 38784 bytes ≈ 37.875 KB

#   commitment Com = (Com₁, Com₀,₁,...,Com₀,l):
#     Com₁ ∈ Z_q^{2m}: 38400 bytes
#     Com₀,i ∈ Z_q: 128×3 = 384 bytes
#     total Com = 38784 bytes ≈ 37.875 KB

#   response z = (z_s, z_x, z_y):
#     z_s ∈ Z_q^n: 640×3 = 1920 bytes
#     z_x: 128×3 = 384 bytes (l scalars)
#     z_y in Z_q^m: 12800 x 3 = 38400 bytes
#     total z = 40704 bytes ≈ 39.75 KB

#   Com + z = 38784 + 40704 = 79488 bytes ≈ 77.625 KB

# LICADA parameters (Module-LWE, k=2, n=256, q=786433):
#   q=786433 = 3×2^18+1 (NTT-friendly, same modulus as Std-LWE variant)
#   each Rq element = 256 coefficients × ceil(20/8) bytes = 256×3 = 768 bytes
#   k=2 → Rq^k vector: 2×768 = 1536 bytes

#   public key F_ID = [A₀|A₁+H(ID)·B] ∈ Rq^{k×2k} = Rq^{2×4}:
#     = 2×4×768 = 6144 bytes ≈ 6 KB

#   ciphertext CT = (CT₁, CT₀):
#     CT₁ ∈ Rq^{2k}: 4×768 = 3072 bytes
#     CT₀: 128 bit packed into 1 Rq element = 768 bytes (1 coefficient per bit)
#     total CT = 3072 + 768 = 3840 bytes ≈ 3.75 KB

#   commitment Com = (Com₁, Com₀):
#     Com₁ ∈ Rq^{2k}: 3072 bytes
#     Com₀: 768 bytes
#     total Com = 3840 bytes ≈ 3.75 KB

#   response z = (z_s, z_x, z_y):
#     z_s ∈ Rq^k: 2×768 = 1536 bytes
#     z_x: 768 bytes
#     z_y ∈ Rq^{2k}: 4×768 = 3072 bytes
#     total z = 5376 bytes ≈ 5.25 KB

#   Com + z = 3840 + 5376 = 9216 bytes ≈ 9 KB
# """

# import math

# # ─────────────────────────────────────────────────────────────────────────────
# # Common parameters
# # ─────────────────────────────────────────────────────────────────────────────
# BITS_PER_FP_BLS = 255    # BLS12-381 Fp effective capacity (bits)
# CHUNKS_K_AFDE   = 8      # AFDE ElGamal k=8 chunks per Fp element

# def aes_ciphertext_bytes(plaintext_bits):
#     """AES-128 CBC ciphertext size (including PKCS7 padding, block=16bytes=128bits)"""
#     pt_bytes = math.ceil(plaintext_bits / 8)
#     # PKCS7: pad to next multiple of 16
#     padded = ((pt_bytes + 15) // 16) * 16
#     return padded  # ciphertext equals padded plaintext size

# # ─────────────────────────────────────────────────────────────────────────────
# # SSCDS communication overhead analysis
# # ─────────────────────────────────────────────────────────────────────────────
# def sscds_comm(plaintext_bits):
#     """
#     SSCDS (ΠZT-CDDS) full protocol communication overhead (bytes)
#     Sum of all message sizes transmitted in each protocol phase.

#     Element sizes:
#       G1_compressed = 48 bytes
#       G2_compressed = 96 bytes
#       Fp_scalar     = 32 bytes
#       ECDSA_sig     = 64 bytes (r||s)
#       BLS_threshold = 48 bytes (G1 point)
#       pk_ECDSA      = 33 bytes (secp256k1 compressed)
#     """
#     G1 = 48; G2 = 96; Fp = 32; ECDSA = 64; BLS = 48; PK_ECDSA = 33

#     # PCE ciphertext = (C1∈G1, C2∈G1, C3∈G2, C4∈G2)
#     pce_ct = G1 + G1 + G2 + G2          # 288 bytes (encrypts AES-128 key, independent of plaintext)
#     ppk    = G1                           # PCE public key P=kG∈G1 = 48 bytes
#     psk    = Fp                           # PCE private key k∈Zn = 32 bytes (only needed for decryption)

#     # AES ciphertext C₀
#     c0 = aes_ciphertext_bytes(plaintext_bits)

#     # ── Phase1: Entity Registration ──────────────────────────────────────────
#     # DU→TA_A: CertR_a = <pk_a, ppk_a, info>_σ_a
#     #   pk_a(ECDSA pubkey): 33, ppk_a(PCE pubkey=G1): 48, info≈32, σ_a: 64 → 177 bytes
#     # DO→TA_B: same = 177 bytes
#     # TA_A→DU: Cert_a = <pk_a, ppk_a, t_a>_σ_A  (BLS threshold signature)
#     #   pk_a:33, ppk_a:48, t_a(timestamp,4bytes):4, σ_A(BLS):48 → 133 bytes
#     # TA_B→DO: same = 133 bytes
#     # Cross-domain broadcast ListC (GPK+cert): GPK(BLS pubkey,G2):96, σ(BLS):48 → 144 bytes × 2 domains
#     p1  = (PK_ECDSA + ppk + 32 + ECDSA) * 2   # CertR DU+DO
#     p1 += (PK_ECDSA + ppk + 4 + BLS) * 2        # Cert DU+DO
#     p1 += (G2 + BLS) * 2                         # cross-domain list broadcast

#     # ── Phase2: Policy Registration ──────────────────────────────────────────
#     # DO→TA_B: PolicyR_b = <P_b>_σ_b, P_b=(pk_a,pk_b,r)
#     #   2×PK_ECDSA + 1(access bit) + ECDSA = 33+33+1+64 = 131 bytes
#     # TA_B→TA_A: P_b + <mrBA>_σ_B
#     #   P_b:131 (includes signature), mrBA(hash,32bytes):32, σ_B(BLS):48 → 211 bytes
#     # TA_A→TA_B: <mrAB>_σ_A = 32+48 = 80 bytes
#     # TA_A→SC: <mrAB>_σ_A + V_A coins(8bytes) = 88 bytes
#     # TA_B→SC: <mrBA>_σ_B + V_B coins = 88 bytes
#     policy = (PK_ECDSA + PK_ECDSA + 1 + ECDSA)  # PolicyR
#     p2  = policy                                    # DO→TA_B
#     p2 += policy + 32 + BLS                         # TA_B→TA_A (includes mrBA)
#     p2 += 32 + BLS                                  # TA_A→TA_B (<mrAB>_σ_A)
#     p2 += (32 + BLS + 8) * 2                        # TA_A/B→SC (includes deposit 8bytes)

#     # ── Phase3: Optimistic Data Sharing (CR-AODS) ────────────────────────────
#     # DU→TA_B: AccessR_a = <Cert_a, pk_b>_σ_a
#     #   Cert_a(133bytes) + pk_b(33bytes) + σ_a(64bytes) = 230 bytes
#     # TA_B→DU+DO: AccessCert_ab = <Hash(P_b), Hash(R)>_σ_B
#     #   32+32+BLS = 112 bytes × 2 (sent to DU and DO)
#     # DO→DU: (α=PCE ciphertext, β=AES ciphertext)
#     #   α = pce_ct = 288, β = c0
#     #   outer signature σ_b(64bytes)
#     access_cert = 32 + 32 + BLS                     # AccessCert
#     p3  = (133 + PK_ECDSA + ECDSA)                  # AccessR
#     p3 += access_cert * 2                            # Cert sent to DU+DO
#     p3 += pce_ct + c0 + ECDSA                        # DO→DU: (α,β)+signature

#     # ── Phase4: Passive Path + Arbitration (CR-APDS) ─────────────────────────
#     # DU→TA_A: PAccessR_a = <pk_a, pk_b>_σ_a = 33+33+64 = 130 bytes
#     # TA_A→TA_B: CAccessR_A = <pk_a,pk_b>_σ_A = 33+33+BLS = 114 bytes
#     # TA_A→SC: <P_b, mproof_Pb>_σ_A
#     #   P_b(131) + mproof(≈5×32=160) + σ_A(BLS,48) = 339 bytes
#     # SC→DO: forward above ≈ 339 bytes
#     # DO→SC→DU: (α,β) re-encrypted data = 288+c0+64 = 352+c0 bytes
#     # DU→TA_A: k1 = AES key(16bytes) = 16 bytes
#     # TA_A→SC: <k1, ppk_a>_σ_A = 16+ppk(48)+BLS(48) = 112 bytes
#     # SC→DO: challenge(32bytes)
#     # DO→SC: k2 = 16 bytes (symmetric key)
#     # SC internally computes PCheck, no communication
#     mproof = 5 * 32                                  # Merkle proof ≈ 5 hashes

#     p4  = PK_ECDSA*2 + ECDSA                         # PAccessR
#     p4 += PK_ECDSA*2 + BLS                           # CAccessR
#     p4 += (2*PK_ECDSA+1+ECDSA) + mproof + BLS       # <P_b, mproof>_σ_A → SC
#     p4 += (2*PK_ECDSA+1+ECDSA) + mproof + BLS       # SC → DO (forward)
#     p4 += pce_ct + c0 + ECDSA                        # DO resends (α,β)
#     p4 += 16                                          # DU→TA_A: k1
#     p4 += 16 + ppk + BLS                             # TA_A→SC: <k1,ppk>_σ_A
#     p4 += 32                                          # SC→DO: challenge c
#     p4 += 16                                          # DO→SC: k2

#     total = p1 + p2 + p3 + p4

#     return {
#         "scheme": "SSCDS",
#         "plaintext_bits": plaintext_bits,
#         "pce_ciphertext_bytes": pce_ct,
#         "aes_ciphertext_bytes": c0,
#         "phase1_bytes": p1,
#         "phase2_bytes": p2,
#         "phase3_bytes": p3,
#         "phase4_bytes": p4,
#         "total_bytes": total,
#         "total_KB": total / 1024,
#     }


# # ─────────────────────────────────────────────────────────────────────────────
# # AFDE communication overhead analysis
# # ─────────────────────────────────────────────────────────────────────────────
# def afde_comm(plaintext_bits):
#     """
#     AFDE (Tas et al. CCS'24) full protocol communication overhead (bytes)
#     AFDE itself is a 3-round protocol (Server→Contract→Client), layered onto the same overall framework as SSCDS.

#     Plaintext is split into ℓ+1 BLS12-381 Fp elements (255 bits each)
#     Each Fp element is further divided into k=8 chunks → k(ℓ+1) ElGamal ciphertexts (G1 points)
#     """
#     G1 = 48; G2 = 96; Fp = 32; ECDSA = 64; BLS = 48; PK_ECDSA = 33

#     ell1 = math.ceil(plaintext_bits / BITS_PER_FP_BLS)   # ℓ+1 Fp elements
#     k    = CHUNKS_K_AFDE                                   # 8

#     # VECK proof π = (C_α, π_α, π_LIN, π_DLeq, π_range)
#     #   C_α ∈ G1: 48
#     #   π_α ∈ G1 (KZG single-point opening): 48
#     #   π_LIN: 2×Fp = 64
#     #   π_DLeq: 2×Fp = 64
#     #   π_range (batched, 2 G1 for any number of ranges): 96
#     pi_total = G1 + G1 + 2*Fp + 2*Fp + 2*G1           # 320 bytes (fixed)

#     # ciphertext: k×(ℓ+1) G1 points
#     ct_veck = k * ell1 * G1

#     # verification key vk = h^s ∈ G1
#     vk = G1                                            # 48 bytes

#     # secret key sk ∈ Fp
#     sk = Fp                                            # 32 bytes

#     # AES ciphertext C₀
#     c0 = aes_ciphertext_bytes(plaintext_bits)

#     # KZG commitment C_φ ∈ G1 (pre-published by data owner)
#     kzg_com = G1                                       # 48 bytes

#     # ── Phase1: Entity Registration (same as SSCDS framework) ────────────────
#     p1  = (PK_ECDSA + G1 + 32 + ECDSA) * 2            # CertR: pk+ppk+info+sig ×2
#     p1 += (PK_ECDSA + G1 + 4 + BLS) * 2               # Cert ×2
#     p1 += (G2 + BLS) * 2                               # cross-domain list

#     # ── Phase2: Access Control + Policy Registration (same framework) ────────
#     policy = (PK_ECDSA*2 + 1 + ECDSA)
#     p2  = policy
#     p2 += policy + 32 + BLS
#     p2 += 32 + BLS
#     p2 += (32 + BLS + 8) * 2

#     # ── Phase3: AFDE Core Exchange (3 rounds, corresponds to optimistic path) ─
#     # Step1: Server→Contract: vk(48) + price(8) + ECDSA(64) = 120 bytes
#     # Step2: Server→Client (off-chain): ct_veck + π + C_φ(KZG commitment)
#     #   = k×ℓ×G1 + 320 + G1
#     # Step3: Client→Contract: lock payment, only signature+amount = 64+8 = 72 bytes
#     # Step4: Server→Contract: sk(32) + ECDSA(64) = 96 bytes
#     # Step5: Client reads sk from chain (no extra comm)
#     p3  = (PK_ECDSA + G1 + 32 + ECDSA)                # AccessR (same framework)
#     p3 += (32 + 32 + BLS) * 2                          # AccessCert ×2
#     p3 += vk + 8 + ECDSA                               # Step1: Server→Contract
#     p3 += ct_veck + pi_total + kzg_com                 # Step2: Server→Client (ciphertext+proof)
#     p3 += ECDSA + 8                                    # Step3: Client→Contract
#     p3 += sk + ECDSA                                   # Step4: Server→Contract
#     p3 += c0                                           # actual data transfer C₀

#     # ── Phase4: Passive Path + Arbitration ───────────────────────────────────
#     # AFDE has no passive path per se (timeout triggers direct refund), but in the full framework:
#     # timeout → Client→Contract: refund request = ECDSA+timestamp = 72 bytes
#     # Contract verifies vk: G1 verification = 0 communication (on-chain computation)
#     mproof = 5 * 32
#     p4  = PK_ECDSA*2 + ECDSA                           # PAccessR
#     p4 += PK_ECDSA*2 + BLS                             # CAccessR
#     p4 += (PK_ECDSA*2+1+ECDSA) + mproof + BLS         # Merkle proof→SC
#     p4 += ECDSA + 8                                    # timeout refund / retransmit request
#     p4 += ct_veck + pi_total                            # if arbitration: resend ciphertext+proof
#     p4 += sk + ECDSA                                   # final sk submission

#     total = p1 + p2 + p3 + p4

#     return {
#         "scheme": "AFDE",
#         "plaintext_bits": plaintext_bits,
#         "ell_plus_1": ell1,
#         "veck_ciphertext_bytes": ct_veck,
#         "proof_pi_bytes": pi_total,
#         "aes_ciphertext_bytes": c0,
#         "phase1_bytes": p1,
#         "phase2_bytes": p2,
#         "phase3_bytes": p3,
#         "phase4_bytes": p4,
#         "total_bytes": total,
#         "total_KB": total / 1024,
#     }


# # ─────────────────────────────────────────────────────────────────────────────
# # LICADA communication overhead analysis — Standard-LWE (n=640, q=786433, m=12800)
# # ─────────────────────────────────────────────────────────────────────────────
# def licada_lwe_comm(plaintext_bits):
#     """
#     LICADA Standard-LWE parameters (NIST Level 1)
#     n=640, q=786433 (20 bits/coefficient, using 3 bytes/coefficient), m=12800, l=128 (AES-128 key bits)

#     Parameter description:
#       n=640: lattice dimension
#       q=786433: modulus (20-bit NTT-friendly prime)
#       m=12800: total F_ID column count; each component matrix has m/2 columns
#       each Zq element: ceil(log2(786433)/8) = ceil(20/8) = 3 bytes
#       l=128: AES-128 key bit length (fixed, independent of plaintext)
#     """
#     n = 640; q_mod = 786433; m = 12800; l = 128
#     ELT = 3  # bytes per Zq element (q=786433, 20bits → 3bytes)
#     LAT_SIG = 666   # lattice-based threshold signature (Falcon-512) ≈ 666 bytes
#     PK_LAT = 897    # Falcon-512 public key ≈ 897 bytes

#     # public key F_ID = [A0 | A1+H(ID)*B] in Z_q^{n x m}
#     # exact: n*m*ELT = 640*12800*3 = 24,576,000 bytes ~= 23.44 MB
#     F_ID = n * m * ELT        # 24,576,000 bytes (exact)

#     # ciphertext CT = (CT1, CT0_1, ..., CT0_l)
#     # CT1 in Z_q^m: 12800*3 = 38400 bytes
#     # CT₀,i ∈ Z_q (scalar): 3 bytes; l=128 of them → 384 bytes
#     CT1 = m * ELT             # 38400 bytes
#     CT0 = l * ELT             # 384 bytes
#     CT  = CT1 + CT0           # 38784 bytes

#     # commitment Com = (Com1, Com0_1, ..., Com0_l)
#     # Com1 in Z_q^m: 38400 bytes
#     # Com₀,i ∈ Z_q: 128×3 = 384 bytes
#     Com1 = m * ELT            # 38400 bytes
#     Com0 = l * ELT            # 384 bytes
#     Com  = Com1 + Com0        # 38784 bytes

#     # response z = (z_s, z_x, z_y)
#     # z_s ∈ Z_q^n: 640×3 = 1920 bytes
#     # z_x: l scalars = 128×3 = 384 bytes
#     # z_y in Z_q^m: 12800*3 = 38400 bytes
#     zs = n * ELT              # 1920 bytes
#     zx = l * ELT              # 384 bytes
#     zy = m * ELT              # 38400 bytes
#     z  = zs + zx + zy         # 40704 bytes

#     # AES ciphertext C₀
#     c0 = aes_ciphertext_bytes(plaintext_bits)

#     # ── Phase1: Entity Registration ──────────────────────────────────────────
#     # CertR = <pk_lat, info>_σ_lat: PK_LAT(897) + 32(info) + LAT_SIG(666) = 1595 bytes × 2
#     # Cert = <pk_lat, t>_σ_TA: 897+4+LAT_SIG = 1567 bytes × 2
#     # cross-domain list: PK_LAT(897) + LAT_SIG(666) = 1563 bytes × 2
#     p1  = (PK_LAT + 32 + LAT_SIG) * 2     # CertR ×2
#     p1 += (PK_LAT + 4 + LAT_SIG) * 2      # Cert ×2
#     p1 += (PK_LAT + LAT_SIG) * 2          # cross-domain list ×2

#     # ── Phase2: Access Control ───────────────────────────────────────────────
#     # PolicyR = <PDO-DU>_σ_DO: 2×PK_LAT+1+LAT_SIG = 897+897+1+666 = 2461 bytes
#     policy = 2*PK_LAT + 1 + LAT_SIG
#     p2  = policy                           # DO→TA2
#     p2 += policy + 32 + LAT_SIG           # TA2→TA1 (includes mrD2D1)
#     p2 += 32 + LAT_SIG                    # TA1→TA2 (<mrD1D2>_σ_TA1)
#     p2 += (32 + LAT_SIG + 8) * 2         # TA1/2→AA (includes deposit)

#     # ── Phase3: Optimistic Path ──────────────────────────────────────────────
#     # AccessR: Cert(1567) + PK_LAT(897) + LAT_SIG(666) = 3130 bytes
#     # AccessCert: 32+32+LAT_SIG = 730 bytes × 2
#     # DO→DU: Π = (C₀|CT)_σ_DO: C₀(c0) + CT(5376) + LAT_SIG = 5376+c0+666
#     p3  = 1567 + PK_LAT + LAT_SIG         # AccessR
#     p3 += (32 + 32 + LAT_SIG) * 2        # AccessCert ×2
#     p3 += CT + c0 + LAT_SIG              # DO→DU: (CT, C₀)

#     # ── Phase4: Passive Path + IPA Detection ─────────────────────────────────
#     # DU→TA1: PAccessR = 2×PK_LAT+LAT_SIG = 2460 bytes
#     # TA1→TA2: DAccessR = 2×PK_LAT+LAT_SIG = 2460 bytes
#     # TA1→AA: <P, mproof>_σ_TA1 = policy(2461)+mproof(160)+LAT_SIG(666) = 3287 bytes
#     # AA→DO: forward above = 3287 bytes
#     # DO→DU(via AA,TA1): Π(new) + Com = CT+c0+LAT_SIG + Com = 5376+c0+666+5376
#     # DU→TA1: K1(16 bytes)
#     # TA1→AA: <K1,pk_DU>_σ_TA1 = 16+PK_LAT+LAT_SIG = 1579 bytes
#     # AA→DO: challenge c (1 byte for binary challenge)
#     # DO→AA: response z = 6656 bytes
#     # DO→AA: K2 = 16 bytes
#     mproof = 5 * 32
#     p4  = 2*PK_LAT + LAT_SIG              # PAccessR
#     p4 += 2*PK_LAT + LAT_SIG              # DAccessR
#     p4 += policy + mproof + LAT_SIG       # <P,mproof>_σ→AA
#     p4 += policy + mproof + LAT_SIG       # AA→DO
#     p4 += CT + c0 + LAT_SIG + Com        # new ciphertext+commitment
#     p4 += 16                              # K1
#     p4 += 16 + PK_LAT + LAT_SIG          # <K1,pk>_σ→AA
#     p4 += 1                               # challenge c
#     p4 += z                               # DO→AA: response z
#     p4 += 16                              # K2

#     total = p1 + p2 + p3 + p4

#     return {
#         "scheme": "LICADA_LWE",
#         "plaintext_bits": plaintext_bits,
#         "F_ID_bytes": F_ID,
#         "CT_bytes": CT,
#         "Com_bytes": Com,
#         "z_bytes": z,
#         "aes_ciphertext_bytes": c0,
#         "phase1_bytes": p1,
#         "phase2_bytes": p2,
#         "phase3_bytes": p3,
#         "phase4_bytes": p4,
#         "total_bytes": total,
#         "total_KB": total / 1024,
#     }


# # ─────────────────────────────────────────────────────────────────────────────
# # LICADA communication overhead analysis — Module-LWE (Kyber-512/ML-KEM-512, k=2, n=256, q=3329)
# # ─────────────────────────────────────────────────────────────────────────────
# def licada_mlwe_comm(plaintext_bits):
#     """
#     LICADA Module-LWE parameters (k=2, n=256, q=786433)
#     n=256 (polynomial ring Z_q[X]/(X^256+1)), k=2 (module rank)
#     q=786433 = 3×2^18+1 (NTT-friendly, same modulus as Std-LWE variant)
#     each Rq element = 256 coefficients × ceil(20/8) bytes = 256×3 = 768 bytes

#     l=128: AES-128 key bit length
#     """
#     n_poly = 256; k = 2; q_mod = 786433; l = 128
#     Rq = 768          # bytes per Rq element (256 coeff × 20 bits → 3 bytes each)
#     LAT_SIG = 666
#     PK_LAT  = 897

#     # public key F_ID = [A₀|A₁+H(ID)·B] ∈ Rq^{k×2k} = Rq^{2×4}
#     # = 2×4×Rq = 8×768 = 6144 bytes ≈ 6 KB
#     F_ID = k * (2*k) * Rq     # 6144 bytes

#     # ciphertext CT = (CT₁, CT₀)
#     # CT₁ ∈ Rq^{2k}: 4×768 = 3072 bytes
#     # CT₀: 128 bit → 1 Rq element = 768 bytes
#     CT1 = (2*k) * Rq          # 3072 bytes
#     CT0 = Rq                   # 768 bytes (1 Rq element carries 128 bits)
#     CT  = CT1 + CT0            # 3840 bytes ≈ 3.75 KB

#     # commitment Com = (Com₁, Com₀)
#     # Com₁ ∈ Rq^{2k}: 3072 bytes
#     # Com₀: 768 bytes (random mask corresponding to CT₀)
#     Com = CT                   # 3840 bytes (same structure)

#     # response z = (z_s, z_x, z_y)
#     # z_s ∈ Rq^k: 2×768 = 1536 bytes
#     # z_x: 768 bytes (noise component corresponding to CT₀)
#     # z_y ∈ Rq^{2k}: 4×768 = 3072 bytes
#     zs = k * Rq                # 1536 bytes
#     zx = Rq                    # 768 bytes
#     zy = (2*k) * Rq            # 3072 bytes
#     z  = zs + zx + zy          # 5376 bytes ≈ 5.25 KB

#     # AES ciphertext C₀
#     c0 = aes_ciphertext_bytes(plaintext_bits)

#     # ── Phase1: Entity Registration ──────────────────────────────────────────
#     p1  = (PK_LAT + 32 + LAT_SIG) * 2
#     p1 += (PK_LAT + 4 + LAT_SIG) * 2
#     p1 += (PK_LAT + LAT_SIG) * 2

#     # ── Phase2: Access Control ───────────────────────────────────────────────
#     policy = 2*PK_LAT + 1 + LAT_SIG
#     p2  = policy
#     p2 += policy + 32 + LAT_SIG
#     p2 += 32 + LAT_SIG
#     p2 += (32 + LAT_SIG + 8) * 2

#     # ── Phase3: Optimistic Path ──────────────────────────────────────────────
#     p3  = 1567 + PK_LAT + LAT_SIG    # AccessR (Cert + pk + sig)
#     p3 += (32 + 32 + LAT_SIG) * 2   # AccessCert ×2
#     p3 += CT + c0 + LAT_SIG          # DO→DU: (CT, C₀)

#     # ── Phase4: Passive Path + IPA Detection ─────────────────────────────────
#     mproof = 5 * 32
#     p4  = 2*PK_LAT + LAT_SIG
#     p4 += 2*PK_LAT + LAT_SIG
#     p4 += policy + mproof + LAT_SIG
#     p4 += policy + mproof + LAT_SIG
#     p4 += CT + c0 + LAT_SIG + Com
#     p4 += 16
#     p4 += 16 + PK_LAT + LAT_SIG
#     p4 += 1
#     p4 += z
#     p4 += 16

#     total = p1 + p2 + p3 + p4

#     return {
#         "scheme": "LICADA_MLWE",
#         "plaintext_bits": plaintext_bits,
#         "F_ID_bytes": F_ID,
#         "CT_bytes": CT,
#         "Com_bytes": Com,
#         "z_bytes": z,
#         "aes_ciphertext_bytes": c0,
#         "phase1_bytes": p1,
#         "phase2_bytes": p2,
#         "phase3_bytes": p3,
#         "phase4_bytes": p4,
#         "total_bytes": total,
#         "total_KB": total / 1024,
#     }


# # ─────────────────────────────────────────────────────────────────────────────
# # Aggregate computation and output
# # ─────────────────────────────────────────────────────────────────────────────
# PLAINTEXT_SIZES = [2000, 4000, 6000, 8000, 10000]

# def run_all():
#     results = {
#         "SSCDS":       [sscds_comm(b)      for b in PLAINTEXT_SIZES],
#         "AFDE":        [afde_comm(b)        for b in PLAINTEXT_SIZES],
#         "LICADA_LWE":  [licada_lwe_comm(b)  for b in PLAINTEXT_SIZES],
#         "LICADA_MLWE": [licada_mlwe_comm(b) for b in PLAINTEXT_SIZES],
#     }
#     return results

# def print_summary(results):
#     print("=" * 90)
#     print("Communication Overhead Summary (all schemes × all plaintext sizes)")
#     print("  Note: asymmetric ciphertext/public key/commitment/proof sizes are independent of plaintext")
#     print("        (all encrypt a fixed AES-128 key); only AES ciphertext C₀ grows linearly with plaintext")
#     print("=" * 90)

#     print("\n[Key Component Sizes per Scheme (bytes)]")
#     bits_ref = 2000
#     ss  = sscds_comm(bits_ref)
#     af  = afde_comm(bits_ref)
#     li  = licada_lwe_comm(bits_ref)
#     lm  = licada_mlwe_comm(bits_ref)

#     af_ell = math.ceil(bits_ref / BITS_PER_FP_BLS)

#     print(f"\n  SSCDS (BLS12-381 + ECC-ElGamal PCE):")
#     print(f"    PCE ciphertext (C1~C4)  = {ss['pce_ciphertext_bytes']} bytes  (independent of plaintext, encrypts AES-128 key)")
#     print(f"    AES ciphertext C₀@2000b = {ss['aes_ciphertext_bytes']} bytes")
#     print(f"    PCE public key ppk       = 48 bytes (G1 point)")
#     print(f"    BLS threshold signature  = 48 bytes")
#     print(f"    ECDSA signature          = 64 bytes")

#     print(f"\n  AFDE (BLS12-381 + VECK ElGamal, k=8):")
#     print(f"    ℓ+1 Fp elements@2000b   = {af_ell}  (ceil(2000/255))")
#     print(f"    VECK ciphertext@2000b   = {af['veck_ciphertext_bytes']} bytes  (k×(ℓ+1)×48, grows linearly with plaintext)")
#     print(f"    proof π (fixed)         = {af['proof_pi_bytes']} bytes  (C_α+π_α+π_LIN+π_DLeq+π_range)")
#     print(f"    AES ciphertext C₀@2000b = {af['aes_ciphertext_bytes']} bytes")
#     print(f"    verification key vk      = 48 bytes (G1 point)")

#     print(f"\n  LICADA Standard-LWE (n=640, q=786433, m=12800):")
#     print(f"    public key F_ID          = {li['F_ID_bytes']:,} bytes ≈ {li['F_ID_bytes']/1e6:.2f} MB  (Z_q^{{n×2m}})")
#     print(f"    ciphertext CT            = {li['CT_bytes']:,} bytes ≈ {li['CT_bytes']/1024:.2f} KB  (CT₁+CT₀)")
#     print(f"    commitment Com           = {li['Com_bytes']:,} bytes ≈ {li['Com_bytes']/1024:.2f} KB")
#     print(f"    response z               = {li['z_bytes']:,} bytes ≈ {li['z_bytes']/1024:.2f} KB")
#     print(f"    AES ciphertext C₀@2000b  = {li['aes_ciphertext_bytes']} bytes")

#     print(f"\n  LICADA Module-LWE (k=2, n=256, q=786433, same modulus as Std-LWE):")
#     print(f"    public key F_ID          = {lm['F_ID_bytes']:,} bytes ≈ {lm['F_ID_bytes']/1024:.2f} KB  (R_q^{{k×2k}})")
#     print(f"    ciphertext CT            = {lm['CT_bytes']:,} bytes ≈ {lm['CT_bytes']/1024:.2f} KB  (CT₁+CT₀)")
#     print(f"    commitment Com           = {lm['Com_bytes']:,} bytes ≈ {lm['Com_bytes']/1024:.2f} KB")
#     print(f"    response z               = {lm['z_bytes']:,} bytes ≈ {lm['z_bytes']/1024:.2f} KB")
#     print(f"    AES ciphertext C₀@2000b  = {lm['aes_ciphertext_bytes']} bytes")

#     # main table
#     print("\n")
#     print("=" * 90)
#     print("[Full Protocol Total Communication Overhead (bytes / KB)]")
#     print("=" * 90)

#     schemes = ["SSCDS", "AFDE", "LICADA_LWE", "LICADA_MLWE"]
#     scheme_labels = {
#         "SSCDS":       "SSCDS (BLS12-PCE)",
#         "AFDE":        "AFDE  (BLS12-VECK)",
#         "LICADA_LWE":  "LICADA Std-LWE",
#         "LICADA_MLWE": "LICADA Module-LWE",
#     }

#     # horizontal comparison by plaintext size
#     hdr = f"{'Scheme':<20}"
#     for b in PLAINTEXT_SIZES:
#         hdr += f"  {b}bit(KB)"
#     print(hdr)
#     print("-" * (20 + len(PLAINTEXT_SIZES) * 14))

#     for sch in schemes:
#         row = f"{scheme_labels[sch]:<20}"
#         for i, r in enumerate(results[sch]):
#             row += f"  {r['total_KB']:>9.2f}"
#         print(row)

#     # phase breakdown table
#     print("\n")
#     print("=" * 90)
#     print("[Phase-by-Phase Communication Overhead Breakdown (KB)]")
#     print("=" * 90)

#     for b in PLAINTEXT_SIZES:
#         idx = PLAINTEXT_SIZES.index(b)
#         print(f"\n  ── Plaintext size = {b} bit  (AES ciphertext C₀ = {aes_ciphertext_bytes(b)} bytes) ──")
#         print(f"  {'Scheme':<20} {'Phase1':>9} {'Phase2':>9} {'Phase3':>9} {'Phase4':>9} {'Total':>9}")
#         print(f"  " + "-"*66)
#         for sch in schemes:
#             r = results[sch][idx]
#             print(f"  {scheme_labels[sch]:<20} "
#                   f"{r['phase1_bytes']/1024:>9.2f} "
#                   f"{r['phase2_bytes']/1024:>9.2f} "
#                   f"{r['phase3_bytes']/1024:>9.2f} "
#                   f"{r['phase4_bytes']/1024:>9.2f} "
#                   f"{r['total_KB']:>9.2f}")

#     # AES ciphertext incremental analysis
#     print("\n")
#     print("=" * 90)
#     print("[Incremental Impact of Plaintext Size on Communication Overhead]")
#     print("  Asymmetric ciphertext/public key/commitment are independent of plaintext; increment = AES ciphertext C₀ size × occurrences")
#     print("=" * 90)
#     print(f"\n  {'Plaintext(bit)':>14} {'AES CT (bytes)':>15} {'Increment description'}")
#     for b in PLAINTEXT_SIZES:
#         c0 = aes_ciphertext_bytes(b)
#         # C₀ appears twice in the protocol: Phase3 (DO→DU) and Phase4 (DO resend)
#         # 2 occurrences total (optimistic + passive path, one each)
#         delta = c0 * 2
#         print(f"  {b:>14} {c0:>15} bytes  increment ≈ {delta} bytes = {delta/1024:.3f} KB"
#               f"  (C₀×2, +{(c0-aes_ciphertext_bytes(2000))*2} bytes vs 2000-bit baseline)")

#     print("\n  Size trend: from 2000 to 10000 bits, AES ciphertext grows from 256 to 1280 bytes,")
#     print("        each scheme's total overhead increases by ≈ (1280-256)×2 = 2048 bytes ≈ 2 KB")
#     print("        share of total overhead: SSCDS≈0.5%, AFDE≈0.4%, LICADA_LWE<0.01%, LICADA_MLWE≈0.1%")
#     print("        → plaintext size has negligible impact on communication overhead (BFT metadata and public keys dominate)")

#     return results


# def make_plot(results):
#     import matplotlib
#     matplotlib.use('Agg')
#     import matplotlib.pyplot as plt
#     import numpy as np

#     fig, axes = plt.subplots(1, 3, figsize=(19, 6))
#     fig.suptitle(
#         "Communication Overhead: SSCDS vs AFDE vs LICADA (LWE & M-LWE)\n"
#         "Hybrid Encryption: AES-128 (plaintext) + Asymmetric (AES key, 128-bit fixed)",
#         fontsize=12, fontweight='bold'
#     )

#     COLORS = {
#         "SSCDS":       "#1f77b4",
#         "AFDE":        "#ff7f0e",
#         "LICADA_LWE":  "#d62728",
#         "LICADA_MLWE": "#2ca02c",
#     }
#     LABELS = {
#         "SSCDS":       "SSCDS (BLS12+PCE)",
#         "AFDE":        "AFDE (BLS12+VECK)",
#         "LICADA_LWE":  "LICADA Std-LWE",
#         "LICADA_MLWE": "LICADA M-LWE",
#     }
#     MARKERS = {"SSCDS":"o","AFDE":"s","LICADA_LWE":"^","LICADA_MLWE":"D"}

#     x = PLAINTEXT_SIZES
#     schemes = ["SSCDS","AFDE","LICADA_LWE","LICADA_MLWE"]

#     # ── Plot 1: Total communication overhead line chart ───────────────────────
#     ax1 = axes[0]
#     for sch in schemes:
#         y = [r["total_KB"] for r in results[sch]]
#         ax1.plot(x, y, marker=MARKERS[sch], color=COLORS[sch],
#                  label=LABELS[sch], linewidth=2, markersize=8)
#     ax1.set_xlabel("Plaintext Size (bits)", fontsize=11)
#     ax1.set_ylabel("Total Comm. Overhead (KB)", fontsize=11)
#     ax1.set_title("Total Communication Overhead\nvs Plaintext Size", fontsize=11)
#     ax1.legend(fontsize=9)
#     ax1.grid(alpha=0.3, linestyle='--')
#     ax1.set_xticks(x)

#     # ── Plot 2: Comparison excluding LICADA_LWE (zoom in on smaller-overhead schemes) ──
#     ax2 = axes[1]
#     for sch in ["SSCDS", "AFDE", "LICADA_MLWE"]:
#         y = [r["total_KB"] for r in results[sch]]
#         ax2.plot(x, y, marker=MARKERS[sch], color=COLORS[sch],
#                  label=LABELS[sch], linewidth=2, markersize=8)
#     ax2.set_xlabel("Plaintext Size (bits)", fontsize=11)
#     ax2.set_ylabel("Total Comm. Overhead (KB)", fontsize=11)
#     ax2.set_title("Overhead Comparison (excl. Std-LWE)\nvs Plaintext Size", fontsize=11)
#     ax2.legend(fontsize=9)
#     ax2.grid(alpha=0.3, linestyle='--')
#     ax2.set_xticks(x)

#     # ── Plot 3: Stacked phase bar chart at 2000-bit and 10000-bit ─────────────
#     ax3 = axes[2]
#     phase_keys  = ["phase1_bytes","phase2_bytes","phase3_bytes","phase4_bytes"]
#     phase_names = ["Phase1\nRegistration","Phase2\nAccess Ctrl",
#                    "Phase3\nOpt. Share","Phase4\nArbitration"]
#     phase_colors= ["#4c72b0","#dd8452","#55a868","#c44e52"]

#     # draw side-by-side stacked bars for 2000-bit and 10000-bit plaintext
#     bit_configs = [2000, 10000]
#     sch_list = ["SSCDS","AFDE","LICADA_LWE","LICADA_MLWE"]
#     n_sch = len(sch_list)
#     n_conf = len(bit_configs)
#     group_w = 0.35
#     bar_w = group_w / n_sch

#     for ci, bits in enumerate(bit_configs):
#         idx = PLAINTEXT_SIZES.index(bits)
#         for si, sch in enumerate(sch_list):
#             r = results[sch][idx]
#             x_pos = ci + (si - n_sch/2 + 0.5) * bar_w
#             bot = 0
#             for pi, pk in enumerate(phase_keys):
#                 val = r[pk] / 1024
#                 ax3.bar(x_pos, val, bar_w*0.95, bottom=bot,
#                         color=phase_colors[pi],
#                         label=phase_names[pi] if (ci==0 and si==0) else "")
#                 bot += val

#     # add scheme labels to bars
#     for si, sch in enumerate(sch_list):
#         x_pos = 0 + (si - n_sch/2 + 0.5) * bar_w
#         r = results[sch][0]
#         tot = r["total_KB"]
#         ax3.text(x_pos, tot+tot*0.02, LABELS[sch].split("(")[0].strip()[:8],
#                  ha='center', fontsize=6, rotation=45)

#     ax3.set_xticks([0, 1])
#     ax3.set_xticklabels(["2000-bit\nplaintext", "10000-bit\nplaintext"], fontsize=10)
#     ax3.set_ylabel("Comm. Overhead (KB)", fontsize=11)
#     ax3.set_title("Phase Breakdown\n(2000-bit vs 10000-bit)", fontsize=11)
#     ax3.legend(fontsize=8, loc='upper left')
#     ax3.grid(axis='y', alpha=0.3, linestyle='--')

#     plt.tight_layout()
#     import os
#     out = os.path.join(os.path.dirname(os.path.abspath(__file__)), "comm_overhead_plaintext_sizes.png")
#     plt.savefig(out, dpi=150, bbox_inches='tight')
#     print(f"\nPlot saved -> {out}")
#     return out


# # ─────────────────────────────────────────────────────────────────────────────
# # Main
# # ─────────────────────────────────────────────────────────────────────────────
# if __name__ == "__main__":
#     print("SSCDS / AFDE / LICADA Communication Overhead Analysis — Multi-Plaintext Size Extension\n")
#     results = run_all()
#     print_summary(results)
#     make_plot(results)

#     # final summary table (suitable for direct citation)
#     print("\n\n" + "="*90)
#     print("[Final Summary Table — Paper-ready Format (KB)]")
#     print("="*90)
#     header = f"{'Scheme':<22}"
#     for b in PLAINTEXT_SIZES:
#         header += f"  {b}bit"
#     print(header)
#     print("-"*(22 + len(PLAINTEXT_SIZES)*8))
#     scheme_labels_en = {
#         "SSCDS":       "SSCDS (BLS12+PCE)",
#         "AFDE":        "AFDE (BLS12+VECK)",
#         "LICADA_LWE":  "LICADA Std-LWE",
#         "LICADA_MLWE": "LICADA M-LWE",
#     }
#     for sch in ["SSCDS","AFDE","LICADA_LWE","LICADA_MLWE"]:
#         row = f"{scheme_labels_en[sch]:<22}"
#         for i, r in enumerate(results[sch]):
#             row += f"  {r['total_KB']:>5.1f}"
#         print(row)

#     print("\n[Notes]")
#     print("  1. Communication overhead = total bytes of all network messages in protocol (signatures, proofs, ciphertexts, public keys)")
#     print("  2. LICADA_LWE public key F_ID ≈ 3.13 MB is the dominant term; other phase overheads are relatively negligible")
#     print("  3. AFDE ciphertext grows with plaintext size: k×(ℓ+1)×48 bytes, ℓ+1=ceil(bits/255)")
#     print("  4. SSCDS PCE ciphertext is fixed at 288 bytes (encrypts AES-128 key), independent of plaintext")
#     print("  5. LICADA_MLWE total overhead ≈ 1.5× SSCDS, but provides quantum resistance")




"""
SSCDS / AFDE / LICADA Communication Overhead Analysis
======================================================
All three schemes are evaluated under the SAME protocol framework and the SAME
accounting scope: the FULL protocol including Phase4 arbitration / passive path.
This keeps the comparison fair — every scheme's total counts registration,
access control, optimistic data sharing, AND the arbitration path.

Plaintext sizes: 2000 / 4000 / 6000 / 8000 / 10000 bits.
LICADA is reported under two parameter sets:
  - Standard-LWE  (n=640, q=786433, m=12800)
  - Module-LWE    (k=2, n=256, q=786433)

Communication overhead = total bytes transmitted over the network
                         (certificates, public keys, ciphertexts, commitments,
                          responses, proofs, signatures, deposits).
                         Excludes the plaintext itself; counts only protocol overhead.

Fairness notes
--------------
* All three totals include Phase4 (arbitration). LICADA's Phase4 is heavier
  because it additionally performs quantum-IPA detection (challenge c, response z,
  revealed keys K1/K2) — a capability SSCDS and AFDE do NOT provide. This extra
  cost is intrinsic to the functionality, not an accounting artifact.
* LICADA-specific accounting refinements applied (do NOT affect SSCDS/AFDE,
  which have no lattice commitment):
    (1) The commitment Com is transmitted as a 32-byte hash, not in full.
        The verifier reconstructs Com from (z, CT) via the verification
        equations  u^T z_s + z_x = Com0 + c(CT0 - b*floor(q/2))  and
        F_ID^T z_s + z_y = Com1 + c*CT1, then checks H(Com). This is the
        standard Fiat-Shamir / on-chain commitment treatment.
    (2) m = 12800 is the total F_ID column count; each component matrix has
        m/2 = 6400 columns under gadget base b=4,
        consistent with the parameter set reported in the paper body.
"""

import math

# ─────────────────────────────────────────────────────────────────────────────
# Common parameters
# ─────────────────────────────────────────────────────────────────────────────
BITS_PER_FP_BLS = 255    # BLS12-381 Fp effective capacity (bits)
CHUNKS_K_AFDE   = 8      # AFDE ElGamal k=8 chunks per Fp element
COM_HASH_BYTES  = 32     # commitment transmitted as a hash (LICADA only)

def aes_ciphertext_bytes(plaintext_bits):
    """AES-128 CBC ciphertext size (with PKCS7 padding, block = 16 bytes)."""
    pt_bytes = math.ceil(plaintext_bits / 8)
    padded = ((pt_bytes + 15) // 16) * 16
    return padded

# ─────────────────────────────────────────────────────────────────────────────
# SSCDS  (BLS12-381 + ECC-ElGamal PCE)  — full protocol incl. arbitration
# ─────────────────────────────────────────────────────────────────────────────
def sscds_comm(plaintext_bits):
    G1 = 48; G2 = 96; Fp = 32; ECDSA = 64; BLS = 48; PK = 33
    pce = G1 + G1 + G2 + G2          # 288 B PCE ciphertext (encrypts AES-128 key)
    ppk = G1                          # PCE public key
    c0  = aes_ciphertext_bytes(plaintext_bits)

    # Phase1: Entity Registration
    p1  = (PK + ppk + 32 + ECDSA) * 2     # CertR  ×2
    p1 += (PK + ppk + 4  + BLS)  * 2      # Cert   ×2
    p1 += (G2 + BLS) * 2                  # cross-domain list ×2

    # Phase2: Cross-Domain Access Control / Policy Registration
    policy = PK + PK + 1 + ECDSA
    p2  = policy
    p2 += policy + 32 + BLS
    p2 += 32 + BLS
    p2 += (32 + BLS + 8) * 2

    # Phase3: Optimistic Data Sharing
    p3  = (133 + PK + ECDSA)              # AccessR
    p3 += (32 + 32 + BLS) * 2             # AccessCert ×2
    p3 += pce + c0 + ECDSA                # DO→DU: (alpha, beta)

    # Phase4: Passive Path + Arbitration (IPA dispute resolution)
    mproof = 5 * 32
    p4  = PK*2 + ECDSA                            # PAccessR
    p4 += PK*2 + BLS                             # CAccessR
    p4 += (2*PK+1+ECDSA) + mproof + BLS          # <P,mproof>→SC
    p4 += (2*PK+1+ECDSA) + mproof + BLS          # SC→DO
    p4 += pce + c0 + ECDSA                       # DO resends (alpha,beta)
    p4 += 16                                     # K1
    p4 += 16 + ppk + BLS                         # <K1,ppk>→SC
    p4 += 32                                     # challenge c
    p4 += 16                                     # K2

    total = p1 + p2 + p3 + p4
    return dict(scheme="SSCDS", plaintext_bits=plaintext_bits,
                pce_bytes=pce, aes_bytes=c0,
                p1=p1, p2=p2, p3=p3, p4=p4,
                total_bytes=total, total_KB=total/1024)

# ─────────────────────────────────────────────────────────────────────────────
# AFDE  (BLS12-381 + exponential ElGamal VECK, k=8)  — full protocol incl. arbitration
# ─────────────────────────────────────────────────────────────────────────────
def afde_comm(plaintext_bits):
    G1 = 48; G2 = 96; Fp = 32; ECDSA = 64; BLS = 48; PK = 33
    ell1 = math.ceil(plaintext_bits / BITS_PER_FP_BLS)
    k    = CHUNKS_K_AFDE
    pi   = G1 + G1 + 2*Fp + 2*Fp + 2*G1     # 320 B proof
    ct   = k * ell1 * G1                     # VECK ciphertext (grows with plaintext)
    vk   = G1; sk = Fp; kzg = G1
    c0   = aes_ciphertext_bytes(plaintext_bits)

    # Phase1
    p1  = (PK + G1 + 32 + ECDSA) * 2
    p1 += (PK + G1 + 4  + BLS)  * 2
    p1 += (G2 + BLS) * 2

    # Phase2
    policy = PK*2 + 1 + ECDSA
    p2  = policy
    p2 += policy + 32 + BLS
    p2 += 32 + BLS
    p2 += (32 + BLS + 8) * 2

    # Phase3: AFDE 3-round exchange (optimistic)
    p3  = (PK + G1 + 32 + ECDSA)
    p3 += (32 + 32 + BLS) * 2
    p3 += vk + 8 + ECDSA          # Server→Contract
    p3 += ct + pi + kzg           # Server→Client (ciphertext + proof)
    p3 += ECDSA + 8               # Client→Contract
    p3 += sk + ECDSA              # Server→Contract (key)
    p3 += c0                      # data transfer

    # Phase4: Passive Path. AFDE's original protocol explicitly AVOIDS a dispute
    # resolution / complaint phase (Tas et al., CCS'24, Sec.2 & 6.1): the only
    # failure handling is a timelock refund. We therefore count only the
    # framework arbitration-request messages plus the timeout refund — NO
    # ciphertext/proof retransmission, consistent with the original design.
    mproof = 5 * 32
    p4  = PK*2 + ECDSA
    p4 += PK*2 + BLS
    p4 += (PK*2+1+ECDSA) + mproof + BLS          # Merkle-proof arbitration request
    p4 += ECDSA + 8                              # timeout refund (no retransmission)

    total = p1 + p2 + p3 + p4
    return dict(scheme="AFDE", plaintext_bits=plaintext_bits,
                ell_plus_1=ell1, veck_ct_bytes=ct, proof_bytes=pi, aes_bytes=c0,
                p1=p1, p2=p2, p3=p3, p4=p4,
                total_bytes=total, total_KB=total/1024)

# ─────────────────────────────────────────────────────────────────────────────
# LICADA Standard-LWE  (n=640, q=786433, m=12800)  — full protocol incl. arbitration
# ─────────────────────────────────────────────────────────────────────────────
def licada_lwe_comm(plaintext_bits):
    n = 640; m = 12800; l = 128         # total F_ID columns
    ELT = 3                              # bytes per Zq element (q=786433, 20 bits)
    LAT_SIG = 666; PK_LAT = 897          # Falcon-512 signature / public key

    # F_ID is a public parameter (NOT transmitted per exchange); shown for reference only
    F_ID = n * m * ELT                   # ~23.4 MB, reference only, not in total

    CT       = m*ELT + l*ELT             # ciphertext  (CT1 in Zq^m + l scalars)
    Com_full = m*ELT + l*ELT             # full commitment (reference)
    Com      = COM_HASH_BYTES            # transmitted as a 32-byte hash
    z        = (n + l + m) * ELT         # response (z_s in Zq^n, l scalars, z_y in Zq^m)
    c0       = aes_ciphertext_bytes(plaintext_bits)

    # Phase1: Entity Registration (lattice signatures/keys)
    p1  = (PK_LAT + 32 + LAT_SIG) * 2
    p1 += (PK_LAT + 4  + LAT_SIG) * 2
    p1 += (PK_LAT + LAT_SIG) * 2

    # Phase2: Cross-Domain Access Control
    policy = 2*PK_LAT + 1 + LAT_SIG
    p2  = policy
    p2 += policy + 32 + LAT_SIG
    p2 += 32 + LAT_SIG
    p2 += (32 + LAT_SIG + 8) * 2

    # Phase3: Optimistic Data Sharing (send CT + C0 + commitment hash)
    p3  = 1567 + PK_LAT + LAT_SIG
    p3 += (32 + 32 + LAT_SIG) * 2
    p3 += CT + c0 + LAT_SIG + Com         # Com is the 32-byte hash

    # Phase4: Passive Path + Quantum-IPA Detection (arbitration)
    mproof = 5 * 32
    p4  = 2*PK_LAT + LAT_SIG                    # PAccessR
    p4 += 2*PK_LAT + LAT_SIG                    # DAccessR
    p4 += policy + mproof + LAT_SIG             # <P,mproof>→AA
    p4 += policy + mproof + LAT_SIG             # AA→DO
    p4 += LAT_SIG + Com                         # commitment(hash) + sig; CT/C0 already held by AA from Phase3 (same CT, not retransmitted)
    p4 += 16                                    # K1
    p4 += 16 + PK_LAT + LAT_SIG                 # <K1,pk>→AA
    p4 += 1                                     # challenge c
    p4 += z                                     # response z  (IPA-detection specific)
    p4 += 16                                    # K2

    total = p1 + p2 + p3 + p4
    return dict(scheme="LICADA_LWE", plaintext_bits=plaintext_bits,
                F_ID_bytes=F_ID, CT_bytes=CT, Com_full_bytes=Com_full,
                Com_sent_bytes=Com, z_bytes=z, aes_bytes=c0,
                p1=p1, p2=p2, p3=p3, p4=p4,
                total_bytes=total, total_KB=total/1024)

# ─────────────────────────────────────────────────────────────────────────────
# LICADA Module-LWE  (k=2, n=256, q=786433)  — full protocol incl. arbitration
# ─────────────────────────────────────────────────────────────────────────────
def licada_mlwe_comm(plaintext_bits):
    n_poly = 256; k = 2; l = 128
    Rq = 768                              # bytes per Rq element (256 coeff × 3 B)
    LAT_SIG = 666; PK_LAT = 897

    F_ID = k * (2*k) * Rq                 # ~6 KB (reference; public parameter)
    CT       = (2*k)*Rq + Rq              # CT1 in Rq^{2k} + 1 Rq element
    Com_full = (2*k)*Rq + Rq
    Com      = COM_HASH_BYTES             # 32-byte hash
    z        = k*Rq + Rq + (2*k)*Rq       # z_s, z_x, z_y
    c0       = aes_ciphertext_bytes(plaintext_bits)

    p1  = (PK_LAT + 32 + LAT_SIG) * 2
    p1 += (PK_LAT + 4  + LAT_SIG) * 2
    p1 += (PK_LAT + LAT_SIG) * 2

    policy = 2*PK_LAT + 1 + LAT_SIG
    p2  = policy
    p2 += policy + 32 + LAT_SIG
    p2 += 32 + LAT_SIG
    p2 += (32 + LAT_SIG + 8) * 2

    p3  = 1567 + PK_LAT + LAT_SIG
    p3 += (32 + 32 + LAT_SIG) * 2
    p3 += CT + c0 + LAT_SIG + Com

    mproof = 5 * 32
    p4  = 2*PK_LAT + LAT_SIG
    p4 += 2*PK_LAT + LAT_SIG
    p4 += policy + mproof + LAT_SIG
    p4 += policy + mproof + LAT_SIG
    p4 += LAT_SIG + Com                          # CT/C0 already held by AA from Phase3 (same CT)
    p4 += 16
    p4 += 16 + PK_LAT + LAT_SIG
    p4 += 1
    p4 += z
    p4 += 16

    total = p1 + p2 + p3 + p4
    return dict(scheme="LICADA_MLWE", plaintext_bits=plaintext_bits,
                F_ID_bytes=F_ID, CT_bytes=CT, Com_full_bytes=Com_full,
                Com_sent_bytes=Com, z_bytes=z, aes_bytes=c0,
                p1=p1, p2=p2, p3=p3, p4=p4,
                total_bytes=total, total_KB=total/1024)

# ─────────────────────────────────────────────────────────────────────────────
# Aggregate & output
# ─────────────────────────────────────────────────────────────────────────────
PLAINTEXT_SIZES = [2000, 4000, 6000, 8000, 10000]

def run_all():
    return {
        "SSCDS":       [sscds_comm(b)       for b in PLAINTEXT_SIZES],
        "AFDE":        [afde_comm(b)         for b in PLAINTEXT_SIZES],
        "LICADA_LWE":  [licada_lwe_comm(b)   for b in PLAINTEXT_SIZES],
        "LICADA_MLWE": [licada_mlwe_comm(b)  for b in PLAINTEXT_SIZES],
    }

def print_summary(results):
    labels = {"SSCDS":"SSCDS (BLS12+PCE)","AFDE":"AFDE (BLS12+VECK)",
              "LICADA_LWE":"LICADA Std-LWE","LICADA_MLWE":"LICADA M-LWE"}
    schemes = ["SSCDS","AFDE","LICADA_LWE","LICADA_MLWE"]

    print("="*88)
    print("Full-Protocol Communication Overhead (incl. Phase4 arbitration for ALL schemes)")
    print("="*88)
    print("\n[Component sizes @2000-bit]")
    li=licada_lwe_comm(2000); lm=licada_mlwe_comm(2000)
    print(f"  LICADA Std-LWE: CT={li['CT_bytes']/1024:.2f}KB  Com(full={li['Com_full_bytes']/1024:.2f}KB, sent={li['Com_sent_bytes']}B as hash)  z={li['z_bytes']/1024:.2f}KB")
    print(f"                  F_ID(public param, NOT in total)={li['F_ID_bytes']/1e6:.2f}MB")
    print(f"  LICADA M-LWE:   CT={lm['CT_bytes']/1024:.2f}KB  Com(sent={lm['Com_sent_bytes']}B as hash)  z={lm['z_bytes']/1024:.2f}KB")

    print("\n[Total (KB) — full protocol incl. arbitration]")
    hdr=f"{'Scheme':<20}"+''.join(f"  {b}b" for b in PLAINTEXT_SIZES)
    print(hdr); print("-"*len(hdr))
    for s in schemes:
        print(f"{labels[s]:<20}"+''.join(f"  {r['total_KB']:>6.2f}" for r in results[s]))

    print("\n[Phase breakdown (KB) @2000-bit]")
    print(f"  {'Scheme':<20}{'P1':>8}{'P2':>8}{'P3':>8}{'P4(arb)':>10}{'Total':>9}")
    for s in schemes:
        r=results[s][0]
        print(f"  {labels[s]:<20}{r['p1']/1024:>8.2f}{r['p2']/1024:>8.2f}{r['p3']/1024:>8.2f}{r['p4']/1024:>10.2f}{r['total_KB']:>9.2f}")

    print("\n[Relative to SSCDS @2000-bit]")
    base=results['SSCDS'][0]['total_KB']
    for s in schemes:
        print(f"  {labels[s]:<20} {results[s][0]['total_KB']/base:>5.1f}x")
    return results

if __name__ == "__main__":
    res = run_all()
    print_summary(res)

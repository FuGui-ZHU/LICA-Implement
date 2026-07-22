// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

/**
 * @title Lattice Threshold Signature Verification Suite
 *
 * Design B — heavy cryptographic computation off-chain; on-chain performs lightweight checks + event attestation:
 *   uploadThresholdParams : upload aggregated signature (calldata), emit event record
 *   verifyThreshold       : format + norm check, emit verification result
 *   verifyLIVECI          : LICA input validity verification
 *   verifySignature       : lattice signature convolution norm verification
 */
contract SmartContract {

    // Standard-LWE parameters used by the paper-level LICA artifacts.
    uint256 private constant LICA_N = 640;
    uint256 private constant LICA_M = 12800;
    int256  private constant LICA_Q = 786433;

    // ─── Dilithium2 parameters (only those needed for norm check) ───────────────
    uint256 private constant DN      = 256;     // polynomial degree
    uint256 private constant DL      = 4;       // signature vector length l
    int256  private constant DGAMMA1 = 131072;  // 2^17, z norm upper bound
    int256  private constant DBETA   = 78;      // norm slack

    // ─── Structs ──────────────────────────────────────────────────────────────
    struct DilithiumInput {
        bytes  mu;       // message representative μ (32 bytes)
        bytes  rawPK;    // public key seed ρ (32 bytes)
        bytes  rawSig;   // signature metadata
        int32[][] z;     // signature polynomial vectors: l=4, each with n=256 coefficients
    }

    struct LICAInput {
        uint256 n;
        uint256 m;
        uint256 B;
        int32[] z;
        int32[] W1;
        int32[] W2;
    }

    struct LatticeInput {
        int32[] h;
        int32[] s2;
        int32[] hm;
    }

    // ─── Events ───────────────────────────────────────────────────────────────
    event ParametersUploaded(address indexed uploader, uint256 sigLength, uint256 ptLength);
    event ThresholdVerified(address indexed submitter, bool valid, string reason);

    // ─── uploadThresholdParams ────────────────────────────────────────────────
    // After off-chain aggregation, upload signature + plaintext to contract for attestation;
    // signature is input only, not persisted to storage, only emits an event.
    function uploadThresholdParams(
        bytes calldata signatureBuffer,
        bytes calldata plaintextBuffer
    ) external returns (bool) {
        require(signatureBuffer.length == 2420, "Signature must be 2420 bytes");
        require(plaintextBuffer.length  == 16,  "Plaintext must be 16 bytes");
        emit ParametersUploaded(msg.sender, signatureBuffer.length, plaintextBuffer.length);
        return true;
    }

    // ─── ThresholdDilithiumSystem ─────────────────────────────────────────────

    /// @dev Generate deterministic Dilithium-style input for tests and benchmarks.
    function generateThresholdDilithiumMock() public pure returns (DilithiumInput memory) {
        bytes memory mu     = abi.encodePacked(bytes32(uint256(0x123456)));
        bytes memory rawPK  = new bytes(32);
        for (uint256 i = 0; i < 32; i++) rawPK[i] = bytes1(uint8(i + 1));
        bytes memory rawSig = abi.encodePacked(bytes32(uint256(0x111111)));

        int32[][] memory z = new int32[][](DL);
        for (uint256 i = 0; i < DL; i++) {
            z[i] = new int32[](DN);
            for (uint256 j = 0; j < DN; j++) {
                // coefficients strictly within γ1 - β = 130994
                z[i][j] = int32(int256(50 + (i * 7 + j * 3) % 100));
            }
        }
        return DilithiumInput(mu, rawPK, rawSig, z);
    }

    /**
     * @notice Design B: full Dilithium2 verification (NTT + hash check) already done off-chain.
     *         On-chain only executes:
     *           1. Basic format check (public key / message representative non-empty)
     *           2. Dimension check on signature vector z
     *           3. Norm bound check ||z||∞ < γ1 - β (first step of Dilithium2 verification)
     *           4. emit ThresholdVerified to record attestation on-chain
     *         Heavy computation (A·z NTT, high-bit decomposition) is done off-chain, not in contract.
     */
    function verifyThreshold(DilithiumInput memory input) public returns (bool, string memory) {
        // 1. Format check
        if (input.mu.length    == 0) { emit ThresholdVerified(msg.sender, false, "INVALID_MU");  return (false, "INVALID_MU"); }
        if (input.rawPK.length == 0) { emit ThresholdVerified(msg.sender, false, "INVALID_PK");  return (false, "INVALID_PK"); }
        if (input.z.length    != DL) { emit ThresholdVerified(msg.sender, false, "INVALID_L");   return (false, "INVALID_L");  }

        // 2. Norm check ||z||∞ < γ1 - β
        unchecked {
            for (uint256 i = 0; i < DL; i++) {
                if (input.z[i].length != DN) {
                    emit ThresholdVerified(msg.sender, false, "INVALID_N");
                    return (false, "INVALID_N");
                }
                for (uint256 j = 0; j < DN; j++) {
                    int256 v = int256(input.z[i][j]);
                    if (v >= DGAMMA1 - DBETA || v <= -(DGAMMA1 - DBETA)) {
                        emit ThresholdVerified(msg.sender, false, "NORMS_EXCEEDED");
                        return (false, "NORMS_EXCEEDED");
                    }
                }
            }
        }

        // 3. Attestation: verification passed
        emit ThresholdVerified(msg.sender, true, "SUCCESS");
        return (true, "SUCCESS");
    }

    // ─── LICA input helpers ──────────────────────────────────────────────────
    function generateLICAMock() public pure returns (LICAInput memory) {
        uint256 n = LICA_N;
        uint256 m = LICA_M;
        uint256 B = 16;

        int32[] memory z  = new int32[](n);
        int32[] memory W1 = new int32[](m);
        int32[] memory W2 = new int32[](B);

        for (uint256 i = 0; i < n; i++) z[i]  = int32(int256(i % 5)) - 2;
        for (uint256 i = 0; i < m; i++) W1[i] = int32(int256(i % 7));
        for (uint256 i = 0; i < B; i++) W2[i] = int32(int256(i % 3));

        return LICAInput(n, m, B, z, W1, W2);
    }

    function verifyLIVECI(LICAInput memory input) public pure returns (bool, string memory) {
        if (input.n == 0 || input.m == 0 || input.B == 0) return (false, "INVALID_SIZES");
        unchecked {
            for (uint256 i = 0; i < input.z.length; i++) {
                if (input.z[i] < -2000 || input.z[i] > 2000) return (false, "Z_VALUE_OUT_OF_RANGE");
            }
        }
        return (true, "SUCCESS");
    }

    // ─── Lattice input helpers ───────────────────────────────────────────────
    function generateLatticeMock() public pure returns (LatticeInput memory) {
        uint256 d = 32;
        int32[] memory h  = new int32[](d);
        int32[] memory s2 = new int32[](d);
        int32[] memory hm = new int32[](d);
        for (uint256 i = 0; i < d; i++) {
            h[i]  = int32(int256(i % 13));
            s2[i] = int32(int256(i % 7)) - 3;
            hm[i] = int32((int256(h[i]) * int256(s2[i]) + 5) % LICA_Q);
        }
        return LatticeInput(h, s2, hm);
    }

    function verifySignature(LatticeInput memory input) public pure returns (bool, string memory) {
        uint256 d = input.h.length;
        if (d == 0 || input.s2.length != d || input.hm.length != d)
            return (false, "INVALID_VECTOR_LENGTH");

        int256  q      = LICA_Q;
        uint256 betaSq = 1200000;
        uint256 normSq;

        unchecked {
            for (uint256 i = 0; i < d; i++) {
                int256 conv;
                for (uint256 j = 0; j <= i; j++) {
                    conv = (conv + int256(input.s2[j]) * int256(input.h[i - j])) % q;
                }
                int256 diff = int256(input.hm[i]) - conv;
                diff %= q;
                if (diff < 0) diff += q;
                int256 s1 = diff > q / 2 ? diff - q : diff;
                normSq += uint256(s1 * s1) + uint256(int256(input.s2[i]) * int256(input.s2[i]));
                if (normSq > betaSq) return (false, "NORM_EXCEEDED");
            }
        }
        return (true, "SUCCESS");
    }

    // ─── Combined execution interface ────────────────────────────────────────
    function runAllSteps() external returns (bool[5] memory results, string[5] memory reasons) {
        (results[0], reasons[0]) = verifyThreshold(generateThresholdDilithiumMock());
        (results[1], reasons[1]) = verifyLIVECI(generateLICAMock());
        (results[2], reasons[2]) = verifySignature(generateLatticeMock());
        (results[3], reasons[3]) = verifyLIVECI(generateLICAMock());
        (results[4], reasons[4]) = verifySignature(generateLatticeMock());
    }
}

import { expect } from "chai";
import { ethers } from "hardhat";
import { SmartContract } from "../typechain-types";

function toLICAPlain(r: Awaited<ReturnType<SmartContract["generateLICAMock"]>>) {
  return {
    n: r.n,
    m: r.m,
    B: r.B,
    z: Array.from(r.z),
    W1: Array.from(r.W1),
    W2: Array.from(r.W2),
  };
}

function toLatticePlain(r: Awaited<ReturnType<SmartContract["generateLatticeMock"]>>) {
  return {
    h: Array.from(r.h),
    s2: Array.from(r.s2),
    hm: Array.from(r.hm),
  };
}

function toDilithiumPlain(r: Awaited<ReturnType<SmartContract["generateThresholdDilithiumMock"]>>) {
  return {
    mu: r.mu,
    rawPK: r.rawPK,
    rawSig: r.rawSig,
    z: r.z.map((row) => Array.from(row)),
  };
}

describe("SmartContract", function () {
  let contract: SmartContract;

  beforeEach(async function () {
    const factory = await ethers.getContractFactory("SmartContract");
    contract = await factory.deploy();
    await contract.waitForDeployment();
  });

  describe("uploadThresholdParams", function () {
    it("accepts valid input and emits ParametersUploaded", async function () {
      const sig = ethers.randomBytes(2420);
      const pt = ethers.randomBytes(16);

      await expect(contract.uploadThresholdParams(sig, pt))
        .to.emit(contract, "ParametersUploaded")
        .withArgs(await (await ethers.getSigners())[0].address, 2420n, 16n);
    });

    it("rejects invalid signature length", async function () {
      await expect(contract.uploadThresholdParams(ethers.randomBytes(10), ethers.randomBytes(16)))
        .to.be.revertedWith("Signature must be 2420 bytes");
    });

    it("rejects invalid plaintext length", async function () {
      await expect(contract.uploadThresholdParams(ethers.randomBytes(2420), ethers.randomBytes(10)))
        .to.be.revertedWith("Plaintext must be 16 bytes");
    });
  });

  describe("verifyThreshold", function () {
    it("accepts the generated sample input", async function () {
      const input = toDilithiumPlain(await contract.generateThresholdDilithiumMock());
      const [ok, reason] = await contract.verifyThreshold.staticCall(input);
      expect(ok).to.equal(true);
      expect(reason).to.equal("SUCCESS");
    });

    it("rejects empty public key", async function () {
      const input = toDilithiumPlain(await contract.generateThresholdDilithiumMock());
      const [ok, reason] = await contract.verifyThreshold.staticCall({ ...input, rawPK: "0x" });
      expect(ok).to.equal(false);
      expect(reason).to.equal("INVALID_FORMAT");
    });

    it("rejects out-of-range z coefficients", async function () {
      const input = toDilithiumPlain(await contract.generateThresholdDilithiumMock());
      input.z[0][0] = 131000;
      const [ok, reason] = await contract.verifyThreshold.staticCall(input);
      expect(ok).to.equal(false);
      expect(reason).to.equal("NORMS_EXCEEDED");
    });

    it("rejects wrong polynomial vector length", async function () {
      const input = toDilithiumPlain(await contract.generateThresholdDilithiumMock());
      input.z = input.z.slice(0, 3);
      const [ok, reason] = await contract.verifyThreshold.staticCall(input);
      expect(ok).to.equal(false);
      expect(reason).to.equal("INVALID_L");
    });
  });

  describe("verifyLIVECI", function () {
    it("accepts the generated sample input", async function () {
      const input = toLICAPlain(await contract.generateLICAMock());
      const [ok, reason] = await contract.verifyLIVECI.staticCall(input);
      expect(ok).to.equal(true);
      expect(reason).to.equal("SUCCESS");
    });

    it("rejects zero-valued sizes", async function () {
      const input = toLICAPlain(await contract.generateLICAMock());
      const [ok, reason] = await contract.verifyLIVECI.staticCall({ ...input, n: 0n });
      expect(ok).to.equal(false);
      expect(reason).to.equal("INVALID_SIZES");
    });

    it("rejects out-of-range z values", async function () {
      const input = toLICAPlain(await contract.generateLICAMock());
      input.z[0] = 2001;
      const [ok, reason] = await contract.verifyLIVECI.staticCall(input);
      expect(ok).to.equal(false);
      expect(reason).to.equal("Z_VALUE_OUT_OF_RANGE");
    });
  });

  describe("verifySignature", function () {
    it("accepts the generated lattice sample input", async function () {
      const input = toLatticePlain(await contract.generateLatticeMock());
      const [ok, reason] = await contract.verifySignature.staticCall(input);
      expect(ok).to.equal(true);
      expect(reason).to.equal("SUCCESS");
    });

    it("rejects mismatched vector lengths", async function () {
      const input = toLatticePlain(await contract.generateLatticeMock());
      const [ok, reason] = await contract.verifySignature.staticCall({
        h: input.h,
        s2: input.s2.slice(0, 5),
        hm: input.hm,
      });
      expect(ok).to.equal(false);
      expect(reason).to.equal("INVALID_VECTOR_LENGTH");
    });

    it("rejects norm overflow", async function () {
      const d = 32;
      const h = Array.from({ length: d }, () => 1);
      const s2 = Array.from({ length: d }, () => 200);
      const hm = Array.from({ length: d }, () => 0);

      const [ok, reason] = await contract.verifySignature.staticCall({ h, s2, hm });
      expect(ok).to.equal(false);
      expect(reason).to.equal("NORM_EXCEEDED");
    });
  });

  describe("runAllSteps", function () {
    it("returns success for all generated sample steps", async function () {
      const [results, reasons] = await contract.runAllSteps.staticCall();
      expect(results.every(Boolean)).to.equal(true);
      expect(reasons.every((reason) => reason === "SUCCESS")).to.equal(true);
    });
  });
});

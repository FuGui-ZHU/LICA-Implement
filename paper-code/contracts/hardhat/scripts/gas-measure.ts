/**
 * Measure gas for the four contract entry points.
 *
 * Besu:
 *   npx hardhat run scripts/gas-measure.ts --network besu
 *
 * Hardhat local:
 *   npx hardhat run scripts/gas-measure.ts
 */

import { ethers } from "hardhat";
import * as fs from "fs";
import * as path from "path";

async function main() {
  const [signer] = await ethers.getSigners();
  const provider = ethers.provider;

  const network = await provider.getNetwork();
  const isBesu  = network.chainId === 1337n;

  let addr: string;

  if (isBesu) {
    const deployPath = path.join(__dirname, "../deployments/besu-smart.json");
    if (!fs.existsSync(deployPath)) {
      throw new Error("Deployment file not found. Run: npx hardhat run scripts/deploy-smart.ts --network besu");
    }
    addr = JSON.parse(fs.readFileSync(deployPath, "utf8")).address;
    console.log(`  Use deployed contract: ${addr}`);
  } else {
    const Factory  = await ethers.getContractFactory("SmartContract");
    const contract = await Factory.deploy();
    await contract.waitForDeployment();
    addr = await contract.getAddress();
    console.log(`  Deploy fresh contract: ${addr}`);
  }

  const contract = await ethers.getContractAt("SmartContract", addr, signer);

  console.log("=".repeat(60));
  console.log("  SmartContract gas measurement");
  console.log("=".repeat(60));
  console.log(`  Chain ID : ${network.chainId}`);
  console.log(`  Address  : ${addr}\n`);

  async function measureGas(data: string, gasLimit = 30_000_000): Promise<bigint> {
    const nonce = await provider.getTransactionCount(signer.address, "pending");
    const tx = await signer.sendTransaction({ to: addr, data, nonce, gasLimit });
    const receipt = await tx.wait();
    if (!receipt) throw new Error("receipt null");
    if (receipt.status === 0) throw new Error("transaction reverted");
    return receipt.gasUsed;
  }

  const sig = ethers.randomBytes(2420);
  const pt  = ethers.randomBytes(16);
  const uploadData = contract.interface.encodeFunctionData("uploadThresholdParams", [sig, pt]);
  const uploadGas  = await measureGas(uploadData, 5_000_000);

  const dMockData      = contract.interface.encodeFunctionData("generateThresholdDilithiumMock");
  const dMockResult    = await provider.call({ to: addr, data: dMockData });
  const [dInput]       = contract.interface.decodeFunctionResult("generateThresholdDilithiumMock", dMockResult);
  const dilithiumData  = contract.interface.encodeFunctionData("verifyThreshold", [dInput]);
  const dilithiumGas   = await measureGas(dilithiumData, 30_000_000);

  const licaMockData   = contract.interface.encodeFunctionData("generateLICAMock");
  const licaMockResult = await provider.call({ to: addr, data: licaMockData });
  const [licaInput]    = contract.interface.decodeFunctionResult("generateLICAMock", licaMockResult);
  const licaData       = contract.interface.encodeFunctionData("verifyLIVECI", [licaInput]);
  const licaGas        = await measureGas(licaData, 5_000_000);

  const latMockData    = contract.interface.encodeFunctionData("generateLatticeMock");
  const latMockResult  = await provider.call({ to: addr, data: latMockData });
  const [latInput]     = contract.interface.decodeFunctionResult("generateLatticeMock", latMockResult);
  const latticeData    = contract.interface.encodeFunctionData("verifySignature", [latInput]);
  const latticeGas     = await measureGas(latticeData, 5_000_000);

  const results = [
    { name: "uploadThresholdParams",    gas: uploadGas    },
    { name: "verifyThreshold", gas: dilithiumGas },
    { name: "verifyLIVECI",               gas: licaGas      },
    { name: "verifySignature",            gas: latticeGas   },
  ];

  console.log("  ┌──────────────────────────────────┬─────────────────┐");
  console.log("  │ Function                         │       Gas       │");
  console.log("  ├──────────────────────────────────┼─────────────────┤");
  for (const r of results) {
    console.log(`  │ ${r.name.padEnd(32)} │ ${r.gas.toString().padStart(13)}   │`);
  }
  console.log("  └──────────────────────────────────┴─────────────────┘");

  const resultsDir = path.join(__dirname, "../results");
  if (!fs.existsSync(resultsDir)) fs.mkdirSync(resultsDir, { recursive: true });
  const timestamp = new Date().toISOString().replace(/[:.]/g, "-");
  const outPath   = path.join(resultsDir, `gas_measure_${timestamp}.json`);

  const summary = {
    timestamp: new Date().toISOString(),
    network: { chainId: network.chainId.toString() },
    contract: addr,
    gasUsed: Object.fromEntries(results.map(r => [r.name, r.gas.toString()])),
  };
  fs.writeFileSync(outPath, JSON.stringify(summary, null, 2));
  console.log(`\n  Saved → ${outPath}`);
  console.log("=".repeat(60));
}

main()
  .then(() => process.exit(0))
  .catch(err => { console.error(err); process.exit(1); });

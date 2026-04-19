/**
 * Benchmark gas for the four contract entry points.
 *
 * Usage:
 *   npx hardhat run scripts/benchmark-smart.ts --network besu
 *   TX_COUNT=20 npx hardhat run scripts/benchmark-smart.ts --network besu
 */

import { ethers } from "hardhat";
import * as fs from "fs";
import * as path from "path";

const TX_COUNT         = parseInt(process.env.TX_COUNT         ?? "20");
const WARMUP           = parseInt(process.env.WARMUP           ?? "3");
const DILITHIUM_SAMPLES = parseInt(process.env.DILITHIUM_SAMPLES ?? "5");

function stats(arr: number[]) {
  const n      = arr.length;
  const sorted = [...arr].sort((a, b) => a - b);
  const mean   = arr.reduce((s, v) => s + v, 0) / n;
  const std    = Math.sqrt(arr.reduce((s, v) => s + (v - mean) ** 2, 0) / n);
  const pct    = (p: number) => sorted[Math.min(Math.floor(p * n), n - 1)];
  return { mean, std, min: sorted[0], max: sorted[n - 1], p50: pct(0.5), p95: pct(0.95), p99: pct(0.99) };
}

function makeParams() {
  return { sig: ethers.randomBytes(2420), pt: ethers.randomBytes(16) };
}

async function sendTx(
  signer: Awaited<ReturnType<typeof ethers.getSigner>>,
  to: string,
  data: string,
  nonce: number,
  gasLimit = 29_000_000,
) {
  const tx      = await signer.sendTransaction({ to, data, nonce, gasLimit });
  const receipt = await tx.wait();
  if (!receipt) throw new Error("receipt is null");
  return receipt;
}

interface GasRecord {
  index: number; blockNumber: number; gasUsed: bigint; txHash: string;
}

async function main() {
  const [signer] = await ethers.getSigners();
  const provider = ethers.provider;

  const deployPath = path.join(__dirname, "../deployments/besu-smart.json");
  if (!fs.existsSync(deployPath)) {
    throw new Error("Deployment file not found. Run: npx hardhat run scripts/deploy-smart.ts --network besu");
  }
  const { address } = JSON.parse(fs.readFileSync(deployPath, "utf8"));
  const contract    = await ethers.getContractAt("SmartContract", address, signer);
  const contractAddr = await contract.getAddress();

  const network = await provider.getNetwork();
  const balance = await provider.getBalance(signer.address);

  console.log("=".repeat(64));
  console.log("  Besu QBFT SmartContract gas benchmark");
  console.log("=".repeat(64));
  console.log(`  Chain ID    : ${network.chainId}`);
  console.log(`  Contract    : ${address}`);
  console.log(`  Sender      : ${signer.address}`);
  console.log(`  Balance ETH : ${ethers.formatEther(balance)} ETH`);
  console.log(`  Warmup      : ${WARMUP}`);
  console.log(`  Samples     : ${TX_COUNT}`);
  console.log(`  Threshold   : ${DILITHIUM_SAMPLES} samples`);
  console.log("=".repeat(64));

  const dilithiumInput = await contract.generateThresholdDilithiumMock.staticCall();
  const licaInput      = await contract.generateLICAMock.staticCall();
  const latticeInput   = await contract.generateLatticeMock.staticCall();

  const dilithiumCalldata = contract.interface.encodeFunctionData("verifyThreshold", [dilithiumInput]);
  const licaCalldata      = contract.interface.encodeFunctionData("verifyLIVECI", [licaInput]);
  const latticeCalldata   = contract.interface.encodeFunctionData("verifySignature", [latticeInput]);

  console.log(`\n[1/5] Warm up ${WARMUP} uploadThresholdParams calls...`);
  let nonce = await provider.getTransactionCount(signer.address, "pending");
  for (let i = 0; i < WARMUP; i++) {
    const { sig, pt } = makeParams();
    const tx = await contract.uploadThresholdParams(sig, pt, { nonce: nonce++ });
    await tx.wait();
    process.stdout.write(".");
  }
  console.log(" done\n");

  console.log(`[2/5] Measure uploadThresholdParams (${TX_COUNT} tx)...`);
  const uploadRecords: GasRecord[] = [];
  nonce = await provider.getTransactionCount(signer.address, "pending");
  for (let i = 0; i < TX_COUNT; i++) {
    const { sig, pt } = makeParams();
    const tx      = await contract.uploadThresholdParams(sig, pt, { nonce: nonce++ });
    const receipt = await tx.wait();
    if (!receipt) throw new Error("upload receipt null");
    uploadRecords.push({ index: i, blockNumber: receipt.blockNumber, gasUsed: receipt.gasUsed, txHash: receipt.hash });
    process.stdout.write(`\r  ${i+1}/${TX_COUNT}  gas ${receipt.gasUsed}  block #${receipt.blockNumber}   `);
  }
  console.log();

  console.log(`\n[3/5] Measure verifyThreshold (${DILITHIUM_SAMPLES} tx)...`);
  const dilithiumRecords: GasRecord[] = [];
  nonce = await provider.getTransactionCount(signer.address, "pending");
  for (let i = 0; i < DILITHIUM_SAMPLES; i++) {
    const receipt = await sendTx(signer, contractAddr, dilithiumCalldata, nonce++);
    dilithiumRecords.push({ index: i, blockNumber: receipt.blockNumber, gasUsed: receipt.gasUsed, txHash: receipt.hash });
    process.stdout.write(`\r  ${i+1}/${DILITHIUM_SAMPLES}  gas ${receipt.gasUsed}  block #${receipt.blockNumber}   `);
  }
  console.log();

  console.log(`\n[4/5] Measure verifyLIVECI (${TX_COUNT} tx)...`);
  const licaRecords: GasRecord[] = [];
  nonce = await provider.getTransactionCount(signer.address, "pending");
  for (let i = 0; i < TX_COUNT; i++) {
    const receipt = await sendTx(signer, contractAddr, licaCalldata, nonce++);
    licaRecords.push({ index: i, blockNumber: receipt.blockNumber, gasUsed: receipt.gasUsed, txHash: receipt.hash });
    process.stdout.write(`\r  ${i+1}/${TX_COUNT}  gas ${receipt.gasUsed}  block #${receipt.blockNumber}   `);
  }
  console.log();

  console.log(`\n[5/5] Measure verifySignature (${TX_COUNT} tx)...`);
  const latticeRecords: GasRecord[] = [];
  nonce = await provider.getTransactionCount(signer.address, "pending");
  for (let i = 0; i < TX_COUNT; i++) {
    const receipt = await sendTx(signer, contractAddr, latticeCalldata, nonce++);
    latticeRecords.push({ index: i, blockNumber: receipt.blockNumber, gasUsed: receipt.gasUsed, txHash: receipt.hash });
    process.stdout.write(`\r  ${i+1}/${TX_COUNT}  gas ${receipt.gasUsed}  block #${receipt.blockNumber}   `);
  }
  console.log();

  const uploadGasStat    = stats(uploadRecords.map(r => Number(r.gasUsed)));
  const dilithiumGasStat = stats(dilithiumRecords.map(r => Number(r.gasUsed)));
  const licaGasStat      = stats(licaRecords.map(r => Number(r.gasUsed)));
  const latticeGasStat   = stats(latticeRecords.map(r => Number(r.gasUsed)));

  console.log("\n" + "=".repeat(64));
  console.log("  Gas summary");
  console.log("=".repeat(64));
  console.log("  ┌──────────────────────────────────┬─────────────┬─────────────┐");
  console.log("  │ Module                           │  Mean (gas) │     Std     │");
  console.log("  ├──────────────────────────────────┼─────────────┼─────────────┤");
  const row = (name: string, s: ReturnType<typeof stats>) =>
    `  │ ${name.padEnd(32)} │ ${s.mean.toFixed(0).padStart(11)} │ ${s.std.toFixed(2).padStart(11)} │`;
  console.log(row("uploadThresholdParams",    uploadGasStat));
  console.log(row("verifyThreshold", dilithiumGasStat));
  console.log(row("verifyLIVECI",               licaGasStat));
  console.log(row("verifySignature",            latticeGasStat));
  console.log("  └──────────────────────────────────┴─────────────┴─────────────┘");

  const resultsDir = path.join(__dirname, "../results");
  if (!fs.existsSync(resultsDir)) fs.mkdirSync(resultsDir, { recursive: true });
  const timestamp = new Date().toISOString().replace(/[:.]/g, "-");

  const moduleGasCsvPath = path.join(resultsDir, `smart_module_gas_${timestamp}.csv`);
  const moduleGasRows: string[] = ["module,index,blockNumber,gasUsed,txHash"];
  uploadRecords.forEach(r    => moduleGasRows.push(`uploadThresholdParams,${r.index},${r.blockNumber},${r.gasUsed},${r.txHash}`));
  dilithiumRecords.forEach(r => moduleGasRows.push(`verifyThreshold,${r.index},${r.blockNumber},${r.gasUsed},${r.txHash}`));
  licaRecords.forEach(r      => moduleGasRows.push(`verifyLIVECI,${r.index},${r.blockNumber},${r.gasUsed},${r.txHash}`));
  latticeRecords.forEach(r   => moduleGasRows.push(`verifySignature,${r.index},${r.blockNumber},${r.gasUsed},${r.txHash}`));
  fs.writeFileSync(moduleGasCsvPath, moduleGasRows.join("\n"));

  const summary = {
    config: { TX_COUNT, DILITHIUM_SAMPLES, WARMUP, chainId: network.chainId.toString(), contract: address },
    modules: {
      uploadThresholdParams:    { gasUsed: { ...uploadGasStat,    unit: "gas" } },
      verifyThreshold: { gasUsed: { ...dilithiumGasStat, unit: "gas" } },
      verifyLIVECI:               { gasUsed: { ...licaGasStat,      unit: "gas" } },
      verifySignature:            { gasUsed: { ...latticeGasStat,   unit: "gas" } },
    },
    timestamp: new Date().toISOString(),
  };

  const jsonPath = path.join(resultsDir, `smart_benchmark_${timestamp}.json`);
  fs.writeFileSync(jsonPath, JSON.stringify(summary, (_, v) => typeof v === "bigint" ? v.toString() : v, 2));

  console.log(`\n  Module Gas CSV → ${moduleGasCsvPath}`);
  console.log(`  JSON           → ${jsonPath}`);
  console.log("=".repeat(64));
}

main()
  .then(() => process.exit(0))
  .catch(err => { console.error(err); process.exit(1); });

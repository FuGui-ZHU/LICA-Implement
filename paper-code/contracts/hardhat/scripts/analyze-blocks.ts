/**
 * analyze-blocks.ts — Block and QBFT Communication Overhead Analysis
 *
 * Metrics measured:
 *   - Block interval statistics (actual vs configured 2s)
 *   - Transactions per block
 *   - Block gas usage
 *   - QBFT consensus rounds (parsed from extraData) → communication overhead metric
 *   - Theoretical message count estimation
 *
 * Usage:
 *   npx hardhat run scripts/analyze-blocks.ts --network besu
 *   BLOCK_COUNT=50 npx hardhat run scripts/analyze-blocks.ts --network besu
 */

import { ethers } from "hardhat";
import * as fs from "fs";
import * as path from "path";

const BLOCK_COUNT     = parseInt(process.env.BLOCK_COUNT ?? "30");
const BLOCK_PERIOD_MS = 2000; // blockperiodseconds * 1000

// ── Statistics utilities ──────────────────────────────────────────────────────
function stats(arr: number[]) {
  if (arr.length === 0) return { mean: 0, std: 0, min: 0, max: 0 };
  const n    = arr.length;
  const mean = arr.reduce((s, v) => s + v, 0) / n;
  const std  = Math.sqrt(arr.reduce((s, v) => s + (v - mean) ** 2, 0) / n);
  return { mean, std, min: Math.min(...arr), max: Math.max(...arr) };
}

function fmt(n: number, d = 2) { return n.toFixed(d).padStart(10); }

// ── QBFT extraData parsing ────────────────────────────────────────────────────
/**
 * QBFT extra data format (Besu 26.x):
 *   Overall RLP list: RLP([vanity(32B), [validators], votes, round, seals])
 *   - decoded[0]: 32-byte vanity (ASCII string padding)
 *   - decoded[1]: validator address list
 *   - decoded[2]: vote list (usually empty)
 *   - decoded[3]: round number ("0x" = 0, "0x01" = 1, ...)
 *   - decoded[4]: committed seals list
 *
 * Returns { round, validatorCount } (round=0 means normal first round, >0 means extra rounds occurred); null on failure
 */
function parseQbftExtraData(extraData: string): { round: number; validatorCount: number } | null {
  try {
    const decoded = ethers.decodeRlp(extraData) as unknown[];
    if (!Array.isArray(decoded) || decoded.length < 4) return null;

    // decoded[1] = validator address list
    const validatorCount = Array.isArray(decoded[1]) ? decoded[1].length : 0;

    // decoded[3] = round, possibly "0x" (=0) or "0x01".
    const roundRaw = decoded[3];
    if (typeof roundRaw === "string") {
      const round = roundRaw === "0x" ? 0 : parseInt(roundRaw, 16);
      return { round, validatorCount };
    }
    return null;
  } catch {
    return null;
  }
}

/**
 * Rough message-count estimate for QBFT.
 */
function estimateMsgCount(round: number, n: number): number {
  const normal      = n * (n - 1);
  const roundChange = round * n * (n - 1);
  return normal + roundChange;
}

async function main() {
  const provider = ethers.provider;
  const network  = await provider.getNetwork();
  const latest   = await provider.getBlockNumber();

  console.log("=".repeat(60));
  console.log("  Besu QBFT block analysis");
  console.log("=".repeat(60));
  console.log(`  Chain ID      : ${network.chainId}`);
  console.log(`  Latest block  : #${latest}`);
  console.log(`  Block count   : ${BLOCK_COUNT}`);
  console.log(`  Validators    : parsed from extraData`);
  console.log(`  Target period : ${BLOCK_PERIOD_MS} ms`);
  console.log("=".repeat(60));

  const startBlock = Math.max(1, latest - BLOCK_COUNT + 1);
  const endBlock   = latest;

  interface BlockRecord {
    number:         number;
    timestamp:      number;
    intervalMs:     number | null;
    txCount:        number;
    gasUsed:        number;
    gasLimit:       number;
    gasUtil:        number;
    validatorCount: number | null;
    round:          number | null;
    msgEstimate:    number | null;
  }

  console.log(`\nFetch blocks #${startBlock} ~ #${endBlock} ...`);
  const blockData: BlockRecord[] = [];
  let prevTimestamp: number | null = null;

  for (let n = startBlock; n <= endBlock; n++) {
    const block = await provider.getBlock(n);
    if (!block) continue;

    const intervalMs = prevTimestamp !== null
      ? (block.timestamp - prevTimestamp) * 1000
      : null;

    const parsed = parseQbftExtraData(block.extraData);
    const round          = parsed?.round          ?? null;
    const validatorCount = parsed?.validatorCount ?? null;
    const msgEstimate    = (round !== null && validatorCount !== null)
      ? estimateMsgCount(round, validatorCount)
      : null;

    blockData.push({
      number:         block.number,
      timestamp:      block.timestamp,
      intervalMs,
      txCount:        block.transactions.length,
      gasUsed:        Number(block.gasUsed),
      gasLimit:       Number(block.gasLimit),
      gasUtil:        block.gasLimit > 0n
                        ? Number((block.gasUsed * 10000n) / block.gasLimit) / 100
                        : 0,
      validatorCount,
      round,
      msgEstimate,
    });

    prevTimestamp = block.timestamp;
    process.stdout.write(`\r  Processed ${n - startBlock + 1}/${BLOCK_COUNT} blocks`);
  }
  console.log();

  const validators = blockData.find(b => b.validatorCount !== null)?.validatorCount ?? 0;

  const intervals = blockData.filter(b => b.intervalMs !== null).map(b => b.intervalMs!);
  const txCounts  = blockData.map(b => b.txCount);
  const gasUtils  = blockData.map(b => b.gasUtil);
  const rounds    = blockData.filter(b => b.round !== null).map(b => b.round!);
  const msgCounts = blockData.filter(b => b.msgEstimate !== null).map(b => b.msgEstimate!);

  const intervalStat = stats(intervals);
  const txStat       = stats(txCounts);
  const gasStat      = stats(gasUtils);
  const roundStat    = stats(rounds);
  const msgStat      = stats(msgCounts);

  const extraRoundCount = rounds.filter(r => r > 0).length;
  const normalRound     = rounds.filter(r => r === 0).length;

  console.log("\n[Block interval ms]");
  console.log(`  Target       : ${BLOCK_PERIOD_MS.toFixed(0).padStart(10)} ms`);
  console.log(`  Mean         : ${fmt(intervalStat.mean)} ms`);
  console.log(`  Std          : ${fmt(intervalStat.std)} ms`);
  console.log(`  Min          : ${fmt(intervalStat.min)} ms`);
  console.log(`  Max          : ${fmt(intervalStat.max)} ms`);
  console.log(`  Mean delta   : ${fmt(intervalStat.mean - BLOCK_PERIOD_MS)} ms`);

  console.log("\n[Transactions per block]");
  console.log(`  Mean         : ${fmt(txStat.mean)}`);
  console.log(`  Std          : ${fmt(txStat.std)}`);
  console.log(`  Max          : ${fmt(txStat.max)}`);
  console.log(`  Non-empty    : ${txCounts.filter(c => c > 0).length} / ${BLOCK_COUNT}`);

  console.log("\n[Block gas usage %]");
  console.log(`  Mean         : ${fmt(gasStat.mean)}`);
  console.log(`  Max          : ${fmt(gasStat.max)}`);

  console.log("\n[QBFT rounds]");
  if (rounds.length > 0) {
    console.log(`  Parsed       : ${rounds.length} / ${BLOCK_COUNT}`);
    console.log(`  Round 0      : ${normalRound}`);
    console.log(`  Round > 0    : ${extraRoundCount}`);
    console.log(`  Mean         : ${fmt(roundStat.mean)}`);
    console.log(`  Max          : ${fmt(roundStat.max)}`);
  } else {
    console.log("  extraData parsing failed");
  }

  console.log(`\n[Message estimate, n=${validators}]`);
  console.log(`  Formula      : n*(n-1) + round*n*(n-1)`);
  console.log(`  Round 0      : ${validators * (validators - 1)} messages/block`);
  if (msgCounts.length > 0) {
    console.log(`  Mean         : ${fmt(msgStat.mean)} messages/block`);
    console.log(`  Max          : ${fmt(msgStat.max)} messages/block`);
  }

  const resultsDir = path.join(__dirname, "../results");
  if (!fs.existsSync(resultsDir)) fs.mkdirSync(resultsDir, { recursive: true });
  const timestamp = new Date().toISOString().replace(/[:.]/g, "-");

  const csvPath = path.join(resultsDir, `blocks_${timestamp}.csv`);
  const header  = "blockNumber,timestamp,intervalMs,txCount,gasUsed,gasLimit,gasUtil%,qbftRound,msgEstimate";
  const rows    = blockData.map(b =>
    `${b.number},${b.timestamp},${b.intervalMs ?? ""},${b.txCount},${b.gasUsed},${b.gasLimit},${b.gasUtil.toFixed(2)},${b.round ?? ""},${b.msgEstimate ?? ""}`
  );
  fs.writeFileSync(csvPath, [header, ...rows].join("\n"));

  const summary = {
    config: { BLOCK_COUNT, validators, BLOCK_PERIOD_MS, chainId: network.chainId.toString() },
    blockInterval: { ...intervalStat, unit: "ms", configMs: BLOCK_PERIOD_MS },
    txPerBlock:    txStat,
    gasUtilPct:    gasStat,
    qbftRound:     rounds.length > 0
      ? { ...roundStat, extraRoundBlocks: extraRoundCount, normalRoundBlocks: normalRound }
      : null,
    commMsgEstimate: msgCounts.length > 0
      ? { ...msgStat, unit: "messages/block", normalExpected: validators * (validators - 1) }
      : null,
    timestamp: new Date().toISOString(),
  };
  const jsonPath = path.join(resultsDir, `blocks_${timestamp}.json`);
  fs.writeFileSync(jsonPath, JSON.stringify(summary, null, 2));

  console.log(`\n  CSV  → ${csvPath}`);
  console.log(`  JSON → ${jsonPath}`);
  console.log("=".repeat(60));
}

main()
  .then(() => process.exit(0))
  .catch(err => { console.error(err); process.exit(1); });

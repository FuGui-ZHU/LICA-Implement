/**
 * deploy-smart.ts — Deploy SmartContract to the Besu network
 *
 * Usage:
 *   npx hardhat run scripts/deploy-smart.ts --network besu
 *
 * Deployment info saved to deployments/besu-smart.json
 */

import { ethers } from "hardhat";
import * as fs from "fs";
import * as path from "path";

async function main() {
  const [deployer] = await ethers.getSigners();
  const provider = ethers.provider;

  const balance = await provider.getBalance(deployer.address);
  const network = await provider.getNetwork();

  console.log("=".repeat(60));
  console.log("  Deploy SmartContract (lattice cryptography verification contract)");
  console.log("=".repeat(60));
  console.log(`  Deployer account : ${deployer.address}`);
  console.log(`  Account balance  : ${ethers.formatEther(balance)} ETH`);
  console.log(`  Network chainId  : ${network.chainId}`);

  console.log("\n==> Deploying SmartContract ...");
  const Factory = await ethers.getContractFactory("SmartContract");
  const contract = await Factory.deploy();
  await contract.waitForDeployment();

  const address = await contract.getAddress();
  console.log(`    Contract address : ${address}`);

  const deployInfo = {
    contract: "SmartContract",
    network: network.chainId.toString(),
    address,
    deployer: deployer.address,
    timestamp: new Date().toISOString(),
  };

  const deploymentsDir = path.join(__dirname, "../deployments");
  if (!fs.existsSync(deploymentsDir)) {
    fs.mkdirSync(deploymentsDir, { recursive: true });
  }
  fs.writeFileSync(
    path.join(deploymentsDir, "besu-smart.json"),
    JSON.stringify(deployInfo, null, 2)
  );

  console.log("  Deployment info saved to deployments/besu-smart.json");
  console.log("=".repeat(60));
}

main()
  .then(() => process.exit(0))
  .catch((err) => { console.error(err); process.exit(1); });

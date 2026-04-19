import { HardhatUserConfig } from "hardhat/config";
import "@nomicfoundation/hardhat-toolbox";
import * as dotenv from "dotenv";

dotenv.config();

const DEPLOYER_PRIVATE_KEY = process.env.DEPLOYER_PRIVATE_KEY || "";
const OTHER_PRIVATE_KEY = process.env.OTHER_PRIVATE_KEY || "";
const BESU_ACCOUNTS = [DEPLOYER_PRIVATE_KEY, OTHER_PRIVATE_KEY].filter(Boolean);

const config: HardhatUserConfig = {
  solidity: {
    version: "0.8.20",
    settings: {
      optimizer: { enabled: true, runs: 200 },
    },
  },
  networks: {
    hardhat: {
      blockGasLimit: 300_000_000,
    },
    besu: {
      url: process.env.BESU_RPC_URL || "http://localhost:8545",
      chainId: 1337,
      accounts: BESU_ACCOUNTS,
    },
  },
};

export default config;

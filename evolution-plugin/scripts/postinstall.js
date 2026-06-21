#!/usr/bin/env node
"use strict";

const fs = require("fs");
const path = require("path");
const { chmodSync, createWriteStream, existsSync, mkdirSync, statSync } = require("fs");
const { pipeline } = require("stream/promises");
const { Readable } = require("stream");

const pkg = require("../package.json");
const VERSION = pkg.version;
const REPO = "lengzhao/evolution";
const BIN_DIR = path.join(__dirname, "..", "bin");
const BIN_PATH = path.join(BIN_DIR, "evolution");

const PLATFORM_ASSETS = {
  "darwin-arm64": "evolution-darwin-arm64",
  "darwin-x64": "evolution-darwin-amd64",
  "linux-arm64": "evolution-linux-arm64",
  "linux-x64": "evolution-linux-amd64",
};

function log(msg) {
  console.log(`[@lengzhao/claude-code-evolution] ${msg}`);
}

function shouldSkip() {
  if (process.env.EVOLUTION_SKIP_POSTINSTALL === "1") {
    log("skip postinstall (EVOLUTION_SKIP_POSTINSTALL=1)");
    return true;
  }
  if (existsSync(BIN_PATH)) {
    try {
      const st = statSync(BIN_PATH);
      if (st.size > 0 && (st.mode & 0o111)) {
        log("binary already present, skipping download");
        return true;
      }
    } catch {
      // continue to download
    }
  }
  return false;
}

function assetName() {
  const key = `${process.platform}-${process.arch}`;
  const name = PLATFORM_ASSETS[key];
  if (!name) {
    throw new Error(
      `unsupported platform ${key}. Supported: ${Object.keys(PLATFORM_ASSETS).join(", ")}`
    );
  }
  return name;
}

async function download(url, dest) {
  const res = await fetch(url, { redirect: "follow" });
  if (!res.ok) {
    throw new Error(`download failed (${res.status}): ${url}`);
  }
  mkdirSync(path.dirname(dest), { recursive: true });
  const body = Readable.fromWeb(res.body);
  await pipeline(body, createWriteStream(dest, { mode: 0o755 }));
}

async function main() {
  if (shouldSkip()) {
    return;
  }

  const asset = assetName();
  const tag = VERSION.startsWith("v") ? VERSION : `v${VERSION}`;
  const url = `https://github.com/${REPO}/releases/download/${tag}/${asset}`;

  log(`downloading ${asset} from ${tag}...`);
  const tmp = `${BIN_PATH}.download`;
  try {
    await download(url, tmp);
    chmodSync(tmp, 0o755);
    fs.renameSync(tmp, BIN_PATH);
    log(`installed ${BIN_PATH}`);
  } catch (err) {
    if (existsSync(tmp)) {
      fs.unlinkSync(tmp);
    }
    console.error(
      `[@lengzhao/claude-code-evolution] postinstall failed: ${err.message}\n` +
        `  If GitHub release ${tag} is missing, publish a release first.\n` +
        `  Manual install: https://github.com/${REPO}/releases/tag/${tag}`
    );
    process.exit(1);
  }
}

main();

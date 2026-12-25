// Keeps the pinned copy of the hub API definition in protocol/.
//   node scripts/protocol.mjs update <path to the spec repository>
//   node scripts/protocol.mjs check
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";

const COPY = new URL("../protocol/hub-v1.yaml", import.meta.url);
const SOURCE = new URL("../protocol/source.json", import.meta.url);
const sha256 = (bytes) => createHash("sha256").update(bytes).digest("hex");

const [command, specPath] = process.argv.slice(2);

if (command === "update" && specPath) {
  // Reads committed content only, so the recorded commit always matches the copy.
  const git = (...args) => execFileSync("git", ["-C", specPath, ...args]);
  const commit = git("rev-parse", "HEAD").toString().trim();
  const api = git("show", `${commit}:protocol/openapi/hub-v1.yaml`);
  const version = git("show", `${commit}:protocol/VERSION`).toString().trim();
  const source = { repository: "miesegg/spec", path: "protocol/openapi/hub-v1.yaml", version, commit, sha256: sha256(api) };
  writeFileSync(COPY, api);
  writeFileSync(SOURCE, JSON.stringify(source, null, 2) + "\n");
  console.log(`Pinned protocol ${version} from commit ${commit.slice(0, 7)}. Now run: npm run protocol:types`);
} else if (command === "check") {
  const source = JSON.parse(readFileSync(SOURCE, "utf8"));
  if (sha256(readFileSync(COPY)) !== source.sha256) {
    console.error("protocol/hub-v1.yaml was edited by hand. Change it in the spec repository instead.");
    process.exit(1);
  }
  console.log(`Protocol copy matches ${source.version} (${source.commit.slice(0, 7)}).`);
} else {
  console.error("Usage: node scripts/protocol.mjs update <path to spec repository> | check");
  process.exit(2);
}

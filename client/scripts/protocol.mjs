// Keeps the pinned copies of files from the spec repository in protocol/.
//   node scripts/protocol.mjs update <path to the spec repository>
//   node scripts/protocol.mjs check
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";

/** Names in client/protocol/ and paths in the spec repository. */
const FILES = {
  "game-editing-v1.json": "protocol/test-vectors/game-editing-v1.json",
  "hub-v1.yaml": "protocol/openapi/hub-v1.yaml",
  "release-control-v1.json": "protocol/test-vectors/release-control-v1.json",
  "release-manifest-semantics-v1.json": "protocol/test-vectors/release-manifest-semantics-v1.json",
  "release-manifest-signing-v1.json": "protocol/test-vectors/release-manifest-signing-v1.json",
  "release-manifest-v1.json": "protocol/test-vectors/release-manifest-v1.json",
};
const local = (name) => new URL(`../protocol/${name}`, import.meta.url);
const sha256 = (bytes) => createHash("sha256").update(bytes).digest("hex");

const [command, specPath] = process.argv.slice(2);

if (command === "update" && specPath) {
  // Reads committed content only, so the recorded commit always matches the copies.
  const git = (...args) => execFileSync("git", ["-C", specPath, ...args]);
  const commit = git("rev-parse", "HEAD").toString().trim();
  const version = git("show", `${commit}:protocol/VERSION`).toString().trim();
  const files = {};
  for (const [name, path] of Object.entries(FILES)) {
    const content = git("show", `${commit}:${path}`);
    writeFileSync(local(name), content);
    files[name] = { path, sha256: sha256(content) };
  }
  writeFileSync(local("source.json"), JSON.stringify({ repository: "miesegg/spec", version, commit, files }, null, 2) + "\n");
  console.log(`Pinned protocol ${version} from commit ${commit.slice(0, 7)}. Now run: npm run protocol:types`);
} else if (command === "check") {
  const source = JSON.parse(readFileSync(local("source.json"), "utf8"));
  for (const name of Object.keys(FILES)) {
    if (sha256(readFileSync(local(name))) !== source.files[name]?.sha256) {
      console.error(`protocol/${name} was edited by hand. Change it in the spec repository instead.`);
      process.exit(1);
    }
  }
  console.log(`Protocol copies match ${source.version} (${source.commit.slice(0, 7)}).`);
} else {
  console.error("Usage: node scripts/protocol.mjs update <path to spec repository> | check");
  process.exit(2);
}

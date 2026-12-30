// Prints the licenses of everything that is part of the client for one or more Rust targets.
//   node scripts/licenses.mjs x86_64-pc-windows-gnu
import { execFileSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";

const root = new URL("..", import.meta.url).pathname;
const targets = process.argv.slice(2);
if (targets.length === 0) {
  console.error("Usage: node scripts/licenses.mjs <Rust target>...");
  process.exit(2);
}
const metadata = JSON.parse(
  execFileSync("cargo", ["metadata", "--format-version", "1", "--locked", ...targets.flatMap((target) => ["--filter-platform", target])], {
    cwd: join(root, "src-tauri"),
    maxBuffer: 1 << 28,
    stdio: ["ignore", "pipe", "inherit"],
  }),
);

// Everything reachable without the tools that are only used while building or testing.
const nodes = new Map(metadata.resolve.nodes.map((node) => [node.id, node]));
const used = new Set();
const visit = (id) => {
  if (used.has(id)) return;
  used.add(id);
  for (const dependency of nodes.get(id).deps) if (dependency.dep_kinds.some(({ kind }) => kind === null)) visit(dependency.pkg);
};
visit(metadata.resolve.root);
used.delete(metadata.resolve.root);

const clean = (text) => text.replace(/\r\n/g, "\n").trim();
const textsIn = (folder) =>
  readdirSync(folder, { withFileTypes: true })
    .filter((entry) => entry.isFile() && /^(un)?licen[sc]e|^copying|^notice/i.test(entry.name))
    .map((entry) => clean(readFileSync(join(folder, entry.name), "utf8")));

const parts = metadata.packages
  .filter((part) => used.has(part.id))
  .map((part) => ({
    name: `${part.name} ${part.version}`,
    license: part.license ?? "see below",
    authors: part.authors.join(", "),
    source: part.repository ?? `https://crates.io/crates/${part.name}`,
    texts: textsIn(dirname(part.manifest_path)),
  }));
for (const name of ["svelte", "@tauri-apps/api"]) {
  const folder = join(root, "node_modules", name);
  const { version, license } = JSON.parse(readFileSync(join(folder, "package.json"), "utf8"));
  parts.push({ name: `${name} ${version}`, license, authors: "", source: `https://www.npmjs.com/package/${name}`, texts: textsIn(folder) });
}
const extra = (name, license, source, file) => parts.push({ name, license, authors: "", source, texts: [clean(readFileSync(file, "utf8"))] });
extra("JetBrains Mono", "OFL-1.1", "https://github.com/JetBrains/JetBrainsMono", join(root, "public/licenses/JetBrainsMono-OFL.txt"));
parts.push({ name: "Rust standard library", license: "MIT OR Apache-2.0", authors: "The Rust Project Contributors", source: "https://github.com/rust-lang/rust", texts: [] });
if (targets.some((target) => target.includes("windows"))) {
  extra("Microsoft WebView2 loader (WebView2Loader.dll)", "BSD-3-Clause", "https://www.nuget.org/packages/Microsoft.Web.WebView2", join(root, "licenses/WebView2.txt"));
  // On Arch, and on Debian and Ubuntu.
  const places = ["/usr/share/licenses/mingw-w64-crt/COPYING.MinGW-w64-runtime.txt", "/usr/share/doc/mingw-w64-common/copyright"];
  const runtime = places.find(existsSync);
  if (!runtime) throw new Error(`None of ${places.join(", ")} exists; the client contains parts of the MinGW runtime`);
  extra("MinGW-w64 runtime", "see below", "https://www.mingw-w64.org", runtime);
}

// Many parts share the same text, which is printed once.
const texts = new Map();
for (const part of parts) {
  part.numbers = part.texts.map((text) => {
    if (!texts.has(text)) texts.set(text, texts.size + 1);
    return texts.get(text);
  });
}
// Some parts name their license without including its text, so the common ones must be there.
const included = [...texts.keys()].join("\n");
for (const phrase of ["Permission is hereby granted, free of charge", "Apache License", "Mozilla Public License Version 2.0"]) {
  if (!included.includes(phrase)) throw new Error(`no text with "${phrase}"`);
}

const line = "=".repeat(80);
console.log(`The miese.gg LAN client is free software under the GNU Affero General Public License, version 3 or later;
see LICENSE.txt. Source code: https://github.com/miese-gg/lan

It contains the following software by others. Parts under the Mozilla Public
License 2.0 (MPL-2.0) are used unchanged; their source code is at the given address.\n`);
for (const { name, license, authors, source, numbers } of parts.sort((a, b) => a.name.localeCompare(b.name))) {
  console.log(`${name}\n  License: ${license}${numbers.length ? ` (texts ${numbers.join(", ")})` : ""}`);
  if (authors) console.log(`  Authors: ${authors}`);
  console.log(`  Source:  ${source}`);
}
for (const [text, number] of texts) console.log(`\n${line}\nText ${number}\n${line}\n\n${text}`);

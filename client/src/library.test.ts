import { describe, expect, test } from "vitest";
import { releaseNotes, type Game, type Release } from "./api/hub";
import { formatSize, percent, shortKey } from "./format";
import { gameState, Library, type InstalledGame } from "./library.svelte";
import { sampleHub, sampleInstaller } from "./sample";
import { sampleGames, sampleReleases } from "./sample/games";

const linux = { os: "linux", arch: "x86_64" };
const sample = (id: string): Game => sampleGames.find((game) => game.game_id === id)!;
const pack = sample("miese-pack");
const installedPack = (versionSeq: number, version = "any"): InstalledGame => ({ gameId: "miese-pack", title: "Miese Pack", version, versionSeq });

describe("game state", () => {
  test("covers games that are not installed", () => {
    expect(gameState(pack, linux)).toBe("available");
    expect(gameState(sample("lan-bingo"), linux)).toBe("no-release");
    expect(gameState(sample("kellerkart"), linux)).toBe("unsupported");
    expect(gameState({ ...pack, yanked_at: "2026-12-24T12:00:00Z" }, linux)).toBe("withdrawn");
  });

  test("compares the internal counter, never the version name", () => {
    expect(gameState(pack, linux, installedPack(16, "9.9.9"))).toBe("update");
    expect(gameState(pack, linux, installedPack(17, "0.0.1"))).toBe("installed");
    expect(gameState(pack, linux, installedPack(18))).toBe("installed");
  });

  test("offers no update that can't be installed", () => {
    expect(gameState(pack, { os: "macos", arch: "aarch64" }, installedPack(16))).toBe("installed");
    expect(gameState({ ...pack, yanked_at: "2026-12-24T12:00:00Z" }, linux, installedPack(16))).toBe("installed");
  });
});

describe("installing", () => {
  test("records the new version only after it finished", async () => {
    const library = new Library(linux, sampleInstaller(false, 0), [installedPack(16, "1.4.1")]);
    const done = library.install(pack);
    expect(library.stateOf(pack)).toBe("downloading");
    expect(library.installed["miese-pack"]?.version).toBe("1.4.1");
    await done;
    expect(library.installed["miese-pack"]?.version).toBe("1.4.2");
    expect(library.transferFor("miese-pack")?.state).toBe("done");
  });

  test("keeps the old version after a failure", async () => {
    const library = new Library(linux, sampleInstaller(true, 0), [installedPack(16, "1.4.1")]);
    await library.install(pack);
    expect(library.transferFor("miese-pack")?.state).toBe("failed");
    expect(library.installed["miese-pack"]?.version).toBe("1.4.1");
    expect(library.stateOf(pack)).toBe("update");
  });

  test("ignores a second click and games without a matching download", async () => {
    const library = new Library(linux, sampleInstaller(false, 0));
    const first = library.install(pack);
    await library.install(pack);
    await library.install(sample("kellerkart"));
    expect(library.transfers).toHaveLength(1);
    await first;
  });
});

describe("sample hub follows the catalogue rules", () => {
  const hub = sampleHub(sampleGames, sampleReleases);
  const ids = async (query: Parameters<typeof hub.listGames>[0]) => (await hub.listGames(query)).games.map((game) => game.game_id);

  test("search ignores case and composition, and is literal", async () => {
    expect(await ids({ q: "HU\u0308TTE" })).toEqual(["luanti-huette"]);
    expect(await ids({ q: "%" })).toEqual([]);
  });

  test("tags match exactly and combine with search", async () => {
    expect(await ids({ tag: "racing" })).toEqual(["kellerkart", "supertuxkart"]);
    expect(await ids({ tag: "race" })).toEqual([]);
    expect(await ids({ tag: "racing", q: "tux" })).toEqual(["supertuxkart"]);
  });

  test("pages do not skip or repeat games", async () => {
    const first = await hub.listGames({ limit: 4 });
    const second = await hub.listGames({ limit: 4, after: first.next_after! });
    expect([...first.games, ...second.games].map((game) => game.game_id)).toEqual(await ids({}));
    expect(second.next_after).toBeNull();
  });
});

test("reads release notes and survives broken manifests", () => {
  const release = sampleReleases[0]!;
  const withText = (manifest_json: string): Release => ({ ...release, manifest_json });
  expect(releaseNotes(release)).toContain("laundry room");
  for (const text of ["not json", "null", "[]", '{"changelog_md":5}']) expect(releaseNotes(withText(text))).toBeNull();
});

test("formats values", () => {
  expect([1.02e9, 912e6, 1500].map(formatSize)).toEqual(["1.0 GB", "912 MB", "2 kB"]);
  expect(percent(999, 1000)).toBe(99);
  expect(shortKey("4f35" + "0".repeat(56) + "71aa")).toBe("4f35…71aa");
});

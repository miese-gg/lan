import { describe, expect, test } from "vitest";
import { releaseNotes, type Game, type Release } from "./api/hub";
import vectors from "../../spec/protocol/test-vectors/release-control-v1.json";
import { formatSize, initials, percent, shortKey } from "./format";
import { decide, Library, type InstalledGame } from "./library.svelte";
import { sampleHub, sampleInstaller } from "./sample";
import { sampleGames, sampleReleases } from "./sample/games";

const linux = { os: "linux", arch: "x86_64" };
const sample = (id: string): Game => sampleGames.find((game) => game.game_id === id)!;
const pack = sample("miese-pack");
const installedPack = (versionSeq: number, version = "any"): InstalledGame => ({ gameId: "miese-pack", title: "Miese Pack", version, versionSeq });

const stateFor = (game: Game, platform = linux, installed?: InstalledGame) => decide(game, platform, installed).state;

describe("game state", () => {
  test("covers games that are not installed", () => {
    expect(stateFor(pack)).toBe("available");
    expect(stateFor(sample("lan-bingo"))).toBe("no-release");
    expect(stateFor(sample("kellerkart"))).toBe("unsupported");
    expect(decide({ ...pack, yanked_at: "2026-12-24T12:00:00Z", yank_reason: "Broken." }, linux)).toMatchObject({ state: "withdrawn", withdrawn: "Broken." });
  });

  test("compares the internal counter, never the version name", () => {
    expect(stateFor(pack, linux, installedPack(16, "9.9.9"))).toBe("update");
    expect(stateFor(pack, linux, installedPack(17, "0.0.1"))).toBe("installed");
  });

  test.each(vectors.play_decisions.filter((vector) => vector.game !== null))("shared case: $name", (vector) => {
    const { yank_reason, version_rule, latest_seq, selected_seq, yanked_seqs } = vector.game!;
    const release = (seq: number | null) =>
      seq === null ? null : { ...pack.latest_release!, version_seq: seq, targets: vector.has_build ? pack.latest_release!.targets : [] };
    const game: Game = {
      ...pack,
      yanked_at: yank_reason && "2026-12-24T12:00:00Z",
      yank_reason,
      version_rule: version_rule as Game["version_rule"],
      latest_release: release(latest_seq),
      selected_release: release(selected_seq),
      yanked_releases: yanked_seqs.map((version_seq) => ({ release_id: "release_test_1", version: "x", version_seq, yanked_at: "2026-12-24T12:00:00Z", yank_reason: "Broken." })),
    };
    const { state, offered, withdrawn, older } = decide(game, linux, installedPack(vector.installed_seq));
    const offers = state === "update" || state === "switch";
    expect({
      can_play: state !== "switch",
      offer_seq: offers ? offered!.version_seq : null,
      warn_withdrawn: withdrawn !== undefined,
      warn_older: offers && older,
    }).toEqual(vector.expected);
  });
});

describe("installing", () => {
  test("records the new version only after it finished", async () => {
    const library = new Library(linux, sampleInstaller(false, 0), [installedPack(16, "1.4.1")]);
    const done = library.install(pack);
    expect(library.decide(pack).state).toBe("downloading");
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
    expect(library.decide(pack).state).toBe("update");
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
  const release = sampleReleases.findLast((candidate) => candidate.game_id === "kellerkart")!;
  const withText = (manifest_json: string): Release => ({ ...release, manifest_json });
  expect(releaseNotes(release)).toContain("laundry room");
  for (const text of ["not json", "null", "[]", '{"changelog_md":5}']) expect(releaseNotes(withText(text))).toBeNull();
});

test("formats values", () => {
  expect([1.02e9, 912e6, 1500].map(formatSize)).toEqual(["1.0 GB", "912 MB", "2 kB"]);
  expect(["Quake III", "SuperTuxKart", "Luanti: Hütte", "LAN Bingo", "flo", "x", "ミエ"].map(initials)).toEqual(["QI", "ST", "LH", "LB", "FL", "X", "ミエ"]);
  expect(percent(999, 1000)).toBe(99);
  expect(shortKey("4f35" + "0".repeat(56) + "71aa")).toBe("4f35…71aa");
});

// Made-up games for developing the interface. Nothing here comes from a hub.
import type { Game, Release } from "../api/hub";

interface SampleGame {
  id: string;
  title: string;
  owner: "flo" | "anni" | "jan";
  description: string;
  tags: string[];
  release?: { version: string; seq: number; date: string; notes: string; targets: [os: string, size: number][] };
}

const OWNERS = {
  flo: { user_id: "user_01J3MIESE7K2Q9F4", nickname: "flo", active_pubkey: "4f355bdcb7cc0af728ef3cceb9615d90684bb5b2ca5f859ab0f0b704075871aa" },
  anni: { user_id: "user_01J3ANNI00000001", nickname: "anni", active_pubkey: "a1".repeat(32) },
  jan: { user_id: "user_01J3JAN000000001", nickname: "jan", active_pubkey: "b2".repeat(32) },
};

const SAMPLES: SampleGame[] = [
  {
    id: "kellerkart",
    title: "Kellerkart",
    owner: "jan",
    description: "Kart racing through the cellar we actually play in.\n\nUp to 8 players. Gamepad recommended.",
    tags: ["clan-made", "racing"],
    release: { version: "0.4", seq: 4, date: "2026-12-19T20:10:00Z", notes: "- new track: laundry room\n- fixed: karts no longer fall through the stairs", targets: [["windows", 214e6]] },
  },
  {
    id: "lan-bingo",
    title: "LAN Bingo",
    owner: "flo",
    description: "Bingo with everything that goes wrong at a LAN party.",
    tags: ["clan-made", "party"],
  },
  {
    id: "luanti-huette",
    title: "Luanti: Hütte",
    owner: "anni",
    description: "Our building world with a fixed set of mods.\n\nJoin through the server list after starting.",
    tags: ["building", "co-op"],
    release: { version: "2026-12", seq: 6, date: "2026-12-21T14:00:00Z", notes: "- new mods: trains, lifts\n- the old world still works", targets: [["linux", 96e6], ["windows", 104e6], ["macos", 121e6]] },
  },
  {
    id: "miese-pack",
    title: "Miese Pack",
    owner: "anni",
    description: "The clan's own collection of maps, skins and settings.",
    tags: ["clan-made", "mods"],
    release: { version: "1.4.2", seq: 17, date: "2026-12-22T18:02:00Z", notes: "- fixed the world spawn\n- updated the loader\n- two new maps from jan", targets: [["linux", 1.02e9], ["windows", 1.02e9]] },
  },
  {
    id: "openarena",
    title: "OpenArena",
    owner: "flo",
    description: "Free arena shooter for late-night brackets.",
    tags: ["arena", "shooter"],
    release: { version: "0.8.8-miese", seq: 2, date: "2026-12-10T19:30:00Z", notes: "- tournament settings included", targets: [["linux", 912e6], ["windows", 918e6], ["macos", 915e6]] },
  },
  {
    id: "supertuxkart",
    title: "SuperTuxKart",
    owner: "flo",
    description: "Free kart racer with a big track collection.",
    tags: ["party", "racing"],
    release: { version: "lan-2026.3", seq: 3, date: "2026-12-20T12:00:00Z", notes: "- LAN server list prepared\n- all extra tracks included", targets: [["linux", 684e6], ["windows", 690e6]] },
  },
];

export const sampleReleases: Release[] = SAMPLES.flatMap((sample) => {
  if (!sample.release) return [];
  const { version, seq, date, notes } = sample.release;
  return {
    release_id: `release_${sample.id}_${seq}`.padEnd(12, "0"),
    game_id: sample.id,
    version,
    version_seq: seq,
    signer_pubkey: OWNERS[sample.owner].active_pubkey,
    published_at: date,
    // Not a complete or signed manifest: the interface only reads the release notes.
    manifest_json: JSON.stringify({ changelog_md: notes }),
    manifest_sig: "00".repeat(64),
    yanked_at: null,
    yank_reason: null,
  };
});

export const sampleGames: Game[] = SAMPLES.map((sample) => {
  const release = sampleReleases.find((candidate) => candidate.game_id === sample.id);
  return {
    game_id: sample.id,
    title: sample.title,
    description_md: sample.description,
    tags: sample.tags,
    owner: OWNERS[sample.owner],
    created_at: "2026-11-01T18:00:00Z",
    yanked_at: null,
    yank_reason: null,
    version_rule: "newest",
    selected_release: null,
    yanked_releases: [],
    next_version_seq: (release?.version_seq ?? 0) + 1,
    latest_release:
      release && sample.release
        ? {
            release_id: release.release_id,
            version: release.version,
            version_seq: release.version_seq,
            published_at: release.published_at,
            targets: sample.release.targets.map(([os, size]) => ({ os, arch: "x86_64", size })),
          }
        : null,
  };
});

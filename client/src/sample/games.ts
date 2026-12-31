// Made-up games for developing the interface. Nothing here comes from a hub.
import type { Game, Release } from "../api/hub";

interface SampleGame {
  id: string;
  title: string;
  owner: "flo" | "anni" | "jan";
  description: string;
  tags: string[];
  players?: [min: number, max: number];
  picture?: boolean;
  screenshots?: number;
  /** Notes of older versions, from the first one on. */
  older?: string[];
  /** The hub requires this older release instead of the newest one. */
  required?: { version: string; seq: number };
  /** The newest release was withdrawn for this reason. */
  withdrawn?: string;
  release?: { version: string; seq: number; date: string; notes: string; targets: [os: string, size: number][] };
}

const OWNERS = {
  flo: { user_id: "user_01J3MIESE7K2Q9F4", nickname: "flo", active_pubkey: "4f355bdcb7cc0af728ef3cceb9615d90684bb5b2ca5f859ab0f0b704075871aa" },
  anni: { user_id: "user_01J3ANNI00000001", nickname: "anni", active_pubkey: "a1".repeat(32) },
  jan: { user_id: "user_01J3JAN000000001", nickname: "jan", active_pubkey: "b2".repeat(32) },
};

const SAMPLES: SampleGame[] = [
  {
    id: "hedgewars",
    title: "Hedgewars",
    owner: "jan",
    description: "Turn-based artillery with hedgehogs.",
    tags: ["party"],
    players: [2, 8],
    required: { version: "1.0.3-lan", seq: 4 },
    release: { version: "1.1.0-beta", seq: 5, date: "2026-12-23T12:00:00Z", notes: "- new weapons, still being tested", targets: [["linux", 231e6], ["windows", 240e6]] },
  },
  {
    id: "kellerkart",
    title: "Kellerkart",
    owner: "jan",
    description: "Kart racing through the cellar we actually play in.\n\nUp to 8 players. Gamepad recommended.",
    tags: ["clan-made", "racing"],
    players: [1, 8],
    picture: true,
    screenshots: 4,
    older: ["- first version", "- a second track", "- gamepads work"],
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
    players: [2, 16],
    release: { version: "0.8.8-miese", seq: 2, date: "2026-12-10T19:30:00Z", notes: "- tournament settings included", targets: [["linux", 912e6], ["windows", 918e6], ["macos", 915e6]] },
  },
  {
    id: "sauerbraten",
    title: "Sauerbraten",
    owner: "jan",
    description: "Fast shooter with a map editor inside the game.",
    tags: ["arena", "shooter"],
    withdrawn: "Crashes when joining a server.",
    release: { version: "2026-12", seq: 3, date: "2026-12-18T12:00:00Z", notes: "- new server list", targets: [["linux", 980e6]] },
  },
  {
    id: "supertuxkart",
    title: "SuperTuxKart",
    owner: "flo",
    description: "Free kart racer with a big track collection.",
    tags: ["party", "racing"],
    players: [1, 8],
    release: { version: "lan-2026.3", seq: 3, date: "2026-12-20T12:00:00Z", notes: "- LAN server list prepared\n- all extra tracks included", targets: [["linux", 684e6], ["windows", 690e6]] },
  },
];

function release(sample: SampleGame, version: string, seq: number, notes: string): Release {
  return {
    release_id: `release_${sample.id}_${seq}`.padEnd(12, "0"),
    game_id: sample.id,
    version,
    version_seq: seq,
    signer_pubkey: OWNERS[sample.owner].active_pubkey,
    published_at: sample.release?.date ?? "",
    // Not a complete or signed manifest: the interface only reads the release notes.
    manifest_json: JSON.stringify({ changelog_md: notes }),
    manifest_sig: "00".repeat(64),
    yanked_at: sample.withdrawn ? "2026-12-24T12:00:00Z" : null,
    yank_reason: sample.withdrawn ?? null,
  };
}

export const sampleReleases: Release[] = SAMPLES.flatMap((sample) => [
  ...(sample.older ?? []).map((notes, index) => release(sample, `0.${index + 1}`, index + 1, notes)),
  ...(sample.required ? [release(sample, sample.required.version, sample.required.seq, "- the version for the tournament")] : []),
  ...(sample.release ? [release(sample, sample.release.version, sample.release.seq, sample.release.notes)] : []),
]);

/** A checkered flag in the evening. */
export const samplePicture = `data:image/svg+xml,${encodeURIComponent(
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 18"><defs><linearGradient id="a" x2="0" y2="1"><stop stop-color="#1b2a55"/><stop offset="1" stop-color="#c4532d"/></linearGradient><pattern id="b" width="4" height="4" patternUnits="userSpaceOnUse"><path fill="#fff" d="M0 0h4v4H0z"/><path d="M0 0h2v2H0zM2 2h2v2H2z"/></pattern></defs><path fill="url(#a)" d="M0 0h32v18H0z"/><circle cx="23" cy="13" r="4" fill="#ffc25a"/><path fill="#141019" d="M0 15q16-4 32 0v3H0z"/><path fill="#ccc" d="M7 3h.6v13H7z"/><path fill="url(#b)" d="M7.6 3h12v8h-12z"/></svg>`,
)}`;

export const sampleGames: Game[] = SAMPLES.map((sample) => {
  const releases = sampleReleases.filter((candidate) => candidate.game_id === sample.id);
  const summary = (seq: number | undefined) => {
    const found = releases.find((candidate) => candidate.version_seq === seq);
    if (!found || !sample.release) return null;
    const { release_id, version, version_seq, published_at } = found;
    return { release_id, version, version_seq, published_at, targets: sample.release.targets.map(([os, size]) => ({ os, arch: "x86_64", size })) };
  };
  return {
    game_id: sample.id,
    title: sample.title,
    description_md: sample.description,
    tags: sample.tags,
    players: sample.players ? { min: sample.players[0], max: sample.players[1] } : null,
    owner: OWNERS[sample.owner],
    created_at: "2026-11-01T18:00:00Z",
    yanked_at: null,
    yank_reason: null,
    picture: sample.picture ? { sha256: "c".repeat(64), mime: "image/png", size: 1 } : null,
    screenshots: Array.from({ length: sample.screenshots ?? 0 }, (_, index) => ({ sha256: String(index).repeat(64), mime: "image/png" as const, size: 1 })),
    version_rule: sample.required ? "required" : "newest",
    selected_release: summary(sample.required?.seq),
    yanked_releases: releases.flatMap(({ release_id, version, version_seq, yanked_at, yank_reason }) =>
      yanked_at && yank_reason ? [{ release_id, version, version_seq, yanked_at, yank_reason }] : [],
    ),
    next_version_seq: (sample.release?.seq ?? 0) + 1,
    latest_release: sample.withdrawn ? null : summary(sample.release?.seq),
  };
});

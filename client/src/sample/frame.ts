// Made-up data for developing the interface. Nothing here comes from a hub.
import type { FrameData } from "../frame";

export const sampleFrame: FrameData = {
  hub: {
    online: true,
    meta: {
      hub_version: "0.1.0-dev.0",
      protocol_versions: ["1.0"],
      canonical_public_url: "http://lanbox.local:8080",
      server_time: "2026-12-26T18:00:00Z",
      mumble_url: "lanbox.local:64738",
    },
  },
  user: {
    user_id: "user_01J3MIESE7K2Q9F4",
    active_pubkey: "4f355bdcb7cc0af728ef3cceb9615d90684bb5b2ca5f859ab0f0b704075871aa",
    nickname: "flo",
    role: "member",
  },
  installed: [
    { gameId: "miese-pack", title: "Miese Pack", updateAvailable: true },
    { gameId: "openarena", title: "OpenArena", updateAvailable: false },
    { gameId: "quake-iii", title: "Quake III", updateAvailable: false },
  ],
  activeDownloads: 1,
};

import type { components } from "./api/schema";

export type HubMeta = components["schemas"]["HubMeta"];
export type AuthIdentity = components["schemas"]["AuthIdentity"];

export type View = "library" | "downloads";

export interface InstalledGame {
  gameId: string;
  title: string;
  updateAvailable: boolean;
}

export interface FrameData {
  hub: { online: boolean; meta: HubMeta };
  user: AuthIdentity;
  installed: InstalledGame[];
  activeDownloads: number;
}

/** Shortens a public key for display. Never use the result to compare keys. */
export function shortKey(pubkey: string): string {
  return `${pubkey.slice(0, 4)}…${pubkey.slice(-4)}`;
}

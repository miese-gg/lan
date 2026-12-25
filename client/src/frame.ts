import type { components } from "./api/schema";

export type HubMeta = components["schemas"]["HubMeta"];
export type AuthIdentity = components["schemas"]["AuthIdentity"];

export type View = { page: "library" } | { page: "downloads" } | { page: "game"; gameId: string };

/** What the client remembers about its hub and user, so it also works while the hub is offline. */
export interface Session {
  online: boolean;
  meta: HubMeta;
  user: AuthIdentity;
}

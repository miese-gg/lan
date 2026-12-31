import type { Game, Players } from "./api/hub";

export type System = "linux" | "windows" | "macos";

/** A folder the author chose. Only the desktop app knows where `id` leads. */
export interface Build {
  id: number;
  folder: string;
  files: number;
  size: number;
  /** Files that can start the game, the most likely one first. */
  programs: string[];
}

export interface NewGame {
  gameId: string;
  title: string;
  description: string;
  tags: string[];
  players: Players;
}

export const MAX_SCREENSHOTS = 6;

export interface NewRelease {
  gameId: string;
  version: string;
  notes: string;
  builds: { id: number; program: string }[];
}

export type PublishStep = { step: "packing"; done: number; size: number } | { step: "uploading"; sent: number; size: number } | { step: "finishing" };

export interface Publisher {
  createGame(game: NewGame): Promise<Game>;
  /** Replaces title, description, tags, and players. The ID says which game it is and never changes. */
  editGame(game: NewGame): Promise<Game>;
  /** Takes the data URL of a JPEG image, or null to remove the picture. */
  setPicture(gameId: string, picture: string | null): Promise<Game>;
  /** Takes the data URL of a JPEG image and adds it after the others. */
  addScreenshot(gameId: string, picture: string): Promise<Game>;
  removeScreenshot(gameId: string, sha256: string): Promise<Game>;
  /** Returns null if the author closed the window without choosing. */
  chooseBuild(system: System): Promise<Build | null>;
  publish(release: NewRelease, onstep: (step: PublishStep) => void): Promise<void>;
}

/** Suggests an ID for a title: "Kellerkart: Größer!" becomes "kellerkart-groesser". */
export function suggestId(title: string): string {
  const german: Record<string, string> = { ä: "ae", ö: "oe", ü: "ue", ß: "ss" };
  return title
    .toLowerCase()
    .normalize("NFC")
    .replace(/[äöüß]/g, (letter) => german[letter] ?? letter)
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/[^a-z0-9]+/g, "-")
    .slice(0, 64)
    .replace(/^-+|-+$/g, "");
}

/** Reads tags as people type them: "Co-op, party" becomes ["co-op", "party"]. */
export function parseTags(text: string): string[] {
  const tags = text.split(/[,\s]+/).map((tag) => suggestId(tag).slice(0, 32).replace(/-+$/, ""));
  return [...new Set(tags.filter(Boolean))].slice(0, 10);
}

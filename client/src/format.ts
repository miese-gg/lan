import type { Players } from "./api/hub";

const OS_NAMES: Record<string, string> = { windows: "Windows", linux: "Linux", macos: "macOS" };

export function formatSize(bytes: number): string {
  if (bytes >= 1e9) return `${(bytes / 1e9).toFixed(1)} GB`;
  if (bytes >= 1e6) return `${Math.round(bytes / 1e6)} MB`;
  return `${Math.max(1, Math.round(bytes / 1e3))} kB`;
}

export function formatDate(timestamp: string): string {
  return new Date(timestamp).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
}

/** Day and time in this computer's time zone, such as "29 Dec, 14:05". */
export function formatTime(timestamp: string): string {
  return new Date(timestamp).toLocaleString("en-GB", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
}

export function formatPlatform(platform: { os: string; arch: string }): string {
  return `${OS_NAMES[platform.os] ?? platform.os} ${platform.arch}`;
}

export function percent(received: number, size: number): number {
  return size > 0 ? Math.min(100, Math.floor((received / size) * 100)) : 0;
}

/** How many people can play, such as "1–6 players", or nothing if that is unknown. */
export function formatPlayers(players: Players | null | undefined): string {
  if (!players) return "";
  const { min, max } = players;
  return `${min === max ? min : `${min}–${max}`} ${max === 1 ? "player" : "players"}`;
}

/** Two letters that stand for a name: the first of its first two words, or its first two. */
export function initials(name: string): string {
  const [first, second] = name.match(/\p{Lu}?\p{Ll}+|\p{Lu}+|\p{N}+/gu) ?? [];
  const letters = first && second ? [Array.from(first)[0], Array.from(second)[0]] : Array.from(name).slice(0, 2);
  return letters.join("").toUpperCase();
}

/** Shortens a public key for display. Never use the result to compare keys. */
export function shortKey(pubkey: string): string {
  return `${pubkey.slice(0, 4)}…${pubkey.slice(-4)}`;
}

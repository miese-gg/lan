import { fireEvent, render, screen } from "@testing-library/svelte";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

/** A hub behind the real connection of the desktop app. */
const fake = vi.hoisted(() => ({ broken: false, calls: [] as string[] }));
vi.mock("@tauri-apps/api/core", () => ({ isTauri: () => false, Channel: class {}, invoke: (command: string, args: Record<string, unknown>) => invoke(command, args) }));

import { desktop } from "./desktop";
import DesktopApp from "./DesktopApp.svelte";
import { sampleHub } from "./sample";
import { sampleGames, sampleReleases } from "./sample/games";

const hub = sampleHub(sampleGames, sampleReleases);

async function invoke(command: string, args: Record<string, unknown>): Promise<unknown> {
  fake.calls.push(command);
  switch (command) {
    case "session":
      return { status: "ready", hub: "http://lanbox.local", user: { user_id: "u", active_pubkey: "a".repeat(64), nickname: "flo", role: "member" } };
    case "games":
      return { platform: { os: "linux", arch: "x86_64" }, installed: [] };
    case "version":
      return "1.2.3";
    case "check_update":
      return null;
  }
  if (fake.broken) throw { code: "offline" };
  switch (command) {
    case "check_hub":
      return null;
    case "list_games":
      return hub.listGames(args.query as object);
    case "get_game":
      return hub.getGame(args.gameId as string);
    case "list_releases":
      return hub.listReleases(args.gameId as string);
    case "get_picture":
      return hub.getPicture(args.sha256 as string);
  }
  throw new Error(`unexpected ${command}`);
}

const pass = (seconds: number) => vi.advanceTimersByTimeAsync(seconds * 1000);
const checks = () => fake.calls.filter((command) => command === "check_hub").length;

beforeEach(() => {
  vi.useFakeTimers();
  Object.assign(fake, { broken: false, calls: [] });
});
afterEach(() => {
  vi.useRealTimers();
});

test("finds the hub again by itself and loads the open page", async () => {
  fake.broken = true;
  render(DesktopApp, { desktop });
  await pass(1);
  expect(screen.getByText("hub offline")).toBeTruthy();
  expect(screen.getByText(/hub can't be reached/)).toBeTruthy();
  await pass(20);
  expect(checks()).toBe(4);

  fake.broken = false;
  await pass(6);
  expect(screen.getByText("hub online")).toBeTruthy();
  expect(screen.queryByText(/hub can't be reached/)).toBeNull();
  expect(screen.getByRole("heading", { level: 3, name: "OpenArena" })).toBeTruthy();
});

test("notices a lost hub without a click, and asks rarely while all is well", async () => {
  render(DesktopApp, { desktop });
  await pass(59);
  expect(checks()).toBe(0);
  fake.broken = true;
  await pass(2);
  expect(screen.getByText("hub offline")).toBeTruthy();
  // What is already shown stays.
  expect(screen.getByRole("heading", { level: 3, name: "OpenArena" })).toBeTruthy();
});

test("a game page loads again with its picture, screenshots, and notes", async () => {
  render(DesktopApp, { desktop });
  await pass(1);
  fake.broken = true;
  await fireEvent.click(screen.getByRole("button", { name: "Kellerkart" }));
  await pass(1);
  expect(screen.getByRole("alert")).toBeTruthy();
  fake.broken = false;
  await pass(6);
  expect(screen.queryByRole("alert")).toBeNull();
  expect(screen.getByText(/karts no longer fall/)).toBeTruthy();
  expect(document.querySelector(".hero > img")).toBeTruthy();
  expect(document.querySelectorAll(".shots img").length).toBe(4);
});

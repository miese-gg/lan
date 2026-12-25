import { fireEvent, render, screen, within } from "@testing-library/svelte";
import { expect, test } from "vitest";
import App from "./App.svelte";
import type { Scenario } from "./sample";

const start = (initialScenario: Scenario = "normal") => render(App, { initialScenario, speed: { delay: 0, tick: 0 } });
const click = async (role: "button", name: string | RegExp) => fireEvent.click(await screen.findByRole(role, { name }));
const card = async (title: string) => (await screen.findByRole("heading", { level: 2, name: title })).closest("article")!;

test("always labels sample data and offers no areas without API rules", () => {
  start();
  expect(screen.getByText("sample data")).toBeTruthy();
  expect(screen.queryByText(/chat|knowledge|voice/i)).toBeNull();
});

test("lists games with their state", async () => {
  start();
  expect(within(await card("Miese Pack")).getByText("update available")).toBeTruthy();
  expect(within(await card("OpenArena")).getByText("installed")).toBeTruthy();
  const windowsOnly = within(await card("Kellerkart"));
  expect(windowsOnly.getByText("not for your system")).toBeTruthy();
  expect(windowsOnly.queryByRole("button", { name: /Install/ })).toBeNull();
  expect(within(await card("LAN Bingo")).getByText("no release yet")).toBeTruthy();
});

test("searches, and recovers from an empty result", async () => {
  start();
  await card("OpenArena");
  await fireEvent.input(screen.getByRole("searchbox"), { target: { value: "nothing like this" } });
  expect(await screen.findByText("No games match your search.")).toBeTruthy();
  await click("button", "Show all games");
  expect(await card("OpenArena")).toBeTruthy();
});

test("filters by tag", async () => {
  start();
  const tags = within(await card("SuperTuxKart"));
  await fireEvent.click(tags.getByRole("button", { name: /#racing/ }));
  await screen.findByRole("button", { name: /remove filter/ });
  await expect.poll(() => screen.queryByRole("heading", { name: "OpenArena" })).toBeNull();
  expect(await card("Kellerkart")).toBeTruthy();
});

test("opens a game, shows its notes, and installs it", async () => {
  start();
  await click("button", "SuperTuxKart");
  const heading = await screen.findByRole("heading", { level: 1, name: "SuperTuxKart" });
  expect(document.activeElement).toBe(heading);
  expect(await screen.findByText(/all extra tracks included/)).toBeTruthy();
  expect(screen.getByText("Published by").nextElementSibling?.textContent).toBe("flo (key 4f35…71aa)");
  await click("button", /^Install/);
  await click("button", /^Play SuperTuxKart/);
  expect(await screen.findByText("Simulated: SuperTuxKart would start now.")).toBeTruthy();
  await click("button", /Downloads/);
  expect(await screen.findByRole("button", { name: "SuperTuxKart lan-2026.3" })).toBeTruthy();
});

test("explains a failed update and keeps the old version playable", async () => {
  start("download-fails");
  const pack = within(await card("Miese Pack"));
  await fireEvent.click(pack.getByRole("button", { name: /^Update/ }));
  expect(await pack.findByText(/Version 1\.4\.1 still works/)).toBeTruthy();
  expect(pack.getByRole("button", { name: /^Try again/ })).toBeTruthy();
  expect(pack.getByRole("button", { name: /^Play/ })).toBeTruthy();
});

test("keeps installed games playable while the hub is offline", async () => {
  start("offline");
  expect(screen.getByText("hub offline")).toBeTruthy();
  expect(await screen.findByText(/hub can't be reached/)).toBeTruthy();
  await click("button", /^Play OpenArena/);
  expect(await screen.findByText("Simulated: OpenArena would start now.")).toBeTruthy();
});

test("switches to the empty library", async () => {
  start();
  await card("OpenArena");
  await fireEvent.change(screen.getByRole("combobox"), { target: { value: "empty" } });
  expect(await screen.findByText("Nobody has published a game on this hub yet.")).toBeTruthy();
  expect(screen.getByText("No games yet")).toBeTruthy();
});

import { fireEvent, render, screen } from "@testing-library/svelte";
import { expect, test } from "vitest";
import App from "./App.svelte";
import { shortKey } from "./frame";
import { sampleFrame } from "./sample/frame";

test("always labels sample data", () => {
  render(App);
  expect(screen.getByText("sample data")).toBeTruthy();
});

test("switches between library and downloads", async () => {
  render(App);
  expect(screen.getByRole("heading", { level: 1, name: "Game library" })).toBeTruthy();

  await fireEvent.click(screen.getByRole("button", { name: /Downloads/ }));

  expect(screen.getByRole("heading", { level: 1, name: "Downloads" })).toBeTruthy();
  expect(screen.getByRole("button", { name: /Downloads/ }).getAttribute("aria-current")).toBe("page");
  expect(screen.getByRole("button", { name: /Library/ }).getAttribute("aria-current")).toBeNull();
});

test("shows an offline hub and what still works", () => {
  render(App, { data: { ...sampleFrame, hub: { ...sampleFrame.hub, online: false } } });
  expect(screen.getByText("hub offline")).toBeTruthy();
  expect(screen.getByText(/still play installed games/)).toBeTruthy();
});

test("handles a new user without games", () => {
  render(App, { data: { ...sampleFrame, installed: [], activeDownloads: 0 } });
  expect(screen.getByText("No games yet")).toBeTruthy();
});

test("offers no areas without API rules", () => {
  render(App);
  expect(screen.queryByText(/chat|knowledge|voice/i)).toBeNull();
});

test("shortens keys", () => {
  expect(shortKey(sampleFrame.user.active_pubkey)).toBe("4f35…71aa");
});

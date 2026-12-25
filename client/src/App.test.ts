import { render, screen } from "@testing-library/svelte";
import { expect, test } from "vitest";
import App from "./App.svelte";

test("shows the application name", () => {
  render(App);
  expect(screen.getByRole("heading", { name: "miese.gg" })).toBeTruthy();
});

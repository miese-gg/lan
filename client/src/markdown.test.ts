import { render } from "@testing-library/svelte";
import { expect, test } from "vitest";
import Markdown from "./components/Markdown.svelte";
import { parseMarkdown, plainText } from "./markdown";

const html = (text: string) =>
  render(Markdown, { text }).container.querySelector(".markdown")!.innerHTML.replace(/<!--.*?-->/gs, "").replace(/ (class|aria-level)="[^"]*"/g, "").replace(/>\s+</g, "><").trim();

test.each([
  ["**bold** and *italic* and `code`", "<p><strong>bold</strong> and <em>italic</em> and <code>code</code></p>"],
  ["one\ntwo\n\nthree", "<p>one<br>two</p><p>three</p>"],
  ["# Big\n## Small ##", '<p role="heading">Big</p><p role="heading">Small</p>'],
  ["- a\n- b\n  - c\n    more\n- d", "<ul><li>a</li><li>b<ul><li>c<p>more</p></li></ul></li><li>d</li></ul>"],
  ["* a\n\n* b", "<ul><li>a</li><li>b</li></ul>"],
  ["3. three\n4. four", '<ol start="3"><li>three</li><li>four</li></ol>'],
  ["> quoted\n> - list", "<blockquote><p>quoted</p><ul><li>list</li></ul></blockquote>"],
  ["```\n**as is**\n```", "<pre>**as is**</pre>"],
  ["a\n\n---\n\nb", "<p>a</p><hr><p>b</p>"],
  ["file_name_here, 2 * 3 * 4, \\*no\\*, **open", "<p>file_name_here, 2 * 3 * 4, *no*, **open</p>"],
  ["**a *b* c**", "<p><strong>a <em>b</em> c</strong></p>"],
  ["[page](https://example.org/a_b)", "<p><span>page</span><span>(https://example.org/a_b)</span></p>"],
])("shows %j", (text, expected) => {
  expect(html(text)).toBe(expected);
});

test("never runs anything an author wrote", () => {
  const attack = '<img src=x onerror=alert(1)> **<script>alert(1)</script>** [x](javascript:alert(1)) `<b>`\n\n```\n</pre><iframe src=x>\n```';
  const { container } = render(Markdown, { text: attack });
  expect(container.querySelector("img, script, iframe, a, b")).toBeNull();
  expect(container.textContent).toContain("[x](javascript:alert(1))");
});

test("stays fast with hostile texts", () => {
  const started = performance.now();
  for (const piece of ["**a ", "*", "_a", "[", "[a](", "`", "> ", "- ", "  ", "**a** *b* ", "\\", "1. "]) {
    parseMarkdown(piece.repeat(100_000 / piece.length));
    parseMarkdown(`${piece}\n`.repeat(100_000 / (piece.length + 1)));
  }
  expect(performance.now() - started).toBeLessThan(5000);
});

test("gives plain text for short places", () => {
  expect(plainText("# Kart\nFast **racing** for\n8 players\n\n- a\n- `b`")).toBe("Kart Fast racing for 8 players a, b");
});

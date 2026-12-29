// A small part of Markdown for descriptions and release notes. These texts come from other people, so the
// result is plain data: nothing in it is ever treated as HTML, and links are only shown, not opened.

export type Inline =
  | { type: "text" | "code"; text: string }
  | { type: "bold" | "italic"; content: Inline[] }
  | { type: "link"; content: Inline[]; url: string };

export type Block =
  | { type: "heading"; level: number; content: Inline[] }
  | { type: "paragraph"; lines: Inline[][] }
  | { type: "list"; ordered: boolean; start: number; items: { content: Inline[]; blocks: Block[] }[] }
  | { type: "quote"; blocks: Block[] }
  | { type: "code"; text: string }
  | { type: "line" };

const MAX_DEPTH = 6;
const ITEM = /^( *)(?:([-*+])|(\d{1,9})[.)]) +(.*)$/;

export function parseMarkdown(text: string): Block[] {
  return parseBlocks(text.replace(/\r\n?/g, "\n").replace(/\t/g, "    ").split("\n"), 0);
}

function parseBlocks(lines: string[], depth: number): Block[] {
  const blocks: Block[] = [];
  let paragraph: Inline[][] = [];
  const finish = () => {
    if (paragraph.length > 0) blocks.push({ type: "paragraph", lines: paragraph });
    paragraph = [];
  };
  for (let at = 0; at < lines.length; at++) {
    const line = lines[at]!;
    const heading = /^ {0,3}(#{1,6}) +(.*?)(?: +#+)? *$/.exec(line);
    if (line.trim() === "") {
      finish();
    } else if (line.trimStart().startsWith("```")) {
      finish();
      let end = at + 1;
      while (end < lines.length && !lines[end]!.trimStart().startsWith("```")) end++;
      blocks.push({ type: "code", text: lines.slice(at + 1, end).join("\n") });
      at = end;
    } else if (heading) {
      finish();
      blocks.push({ type: "heading", level: heading[1]!.length, content: parseInline(heading[2]!) });
    } else if (/^ {0,3}([-*_])( *\1){2,} *$/.test(line)) {
      finish();
      blocks.push({ type: "line" });
    } else if (depth < MAX_DEPTH && /^ {0,3}>/.test(line)) {
      finish();
      let end = at;
      while (end < lines.length && /^ {0,3}>/.test(lines[end]!)) end++;
      blocks.push({ type: "quote", blocks: parseBlocks(lines.slice(at, end).map((quoted) => quoted.replace(/^ {0,3}> ?/, "")), depth + 1) });
      at = end - 1;
    } else if (depth < MAX_DEPTH && ITEM.test(line)) {
      finish();
      const [list, next] = parseList(lines, at, depth);
      blocks.push(list);
      at = next - 1;
    } else {
      paragraph.push(parseInline(line.trim()));
    }
  }
  finish();
  return blocks;
}

function parseList(lines: string[], at: number, depth: number): [Block, number] {
  const first = ITEM.exec(lines[at]!)!;
  const indent = first[1]!.length;
  const ordered = first[3] !== undefined;
  const items: { content: Inline[]; blocks: Block[] }[] = [];
  while (at < lines.length) {
    const item = ITEM.exec(lines[at]!);
    if (!item || item[1]!.length !== indent || (item[3] !== undefined) !== ordered) break;
    // Everything that is indented further belongs to this item.
    let end = at + 1;
    while (end < lines.length && (lines[end]!.trim() === "" ? /^ /.test(lines[end + 1] ?? "") : lines[end]!.search(/\S/) > indent)) end++;
    const inner = lines.slice(at + 1, end);
    const shift = Math.min(...inner.filter((line) => line.trim()).map((line) => line.search(/\S/)), Infinity);
    items.push({ content: parseInline(item[4]!), blocks: parseBlocks(inner.map((line) => line.slice(shift === Infinity ? 0 : shift)), depth + 1) });
    at = end;
    // One empty line between items does not end the list.
    if (lines[at]?.trim() === "" && ITEM.exec(lines[at + 1] ?? "")?.[1]!.length === indent) at++;
  }
  return [{ type: "list", ordered, start: ordered ? Number(first[3]) : 1, items }, at];
}

export function parseInline(text: string, depth = 0): Inline[] {
  const result: Inline[] = [];
  let plain = "";
  const add = (node: Inline) => {
    if (plain) result.push({ type: "text", text: plain });
    plain = "";
    result.push(node);
  };
  // Remembers what has no counterpart in the rest of the text, so that long texts stay fast.
  const missing = new Set<string>();
  const find = (mark: string, from: number) => {
    if (missing.has(mark)) return -1;
    const at = text.indexOf(mark, from);
    if (at < 0) missing.add(mark);
    return at;
  };
  const isWord = (character: string | undefined) => character !== undefined && /[\p{L}\p{N}]/u.test(character);

  let at = 0;
  scan: while (at < text.length) {
    const character = text[at]!;
    if (character === "\\" && /[\\`*_[\](){}#+\-.!>~|]/.test(text[at + 1] ?? "")) {
      plain += text[at + 1];
      at += 2;
      continue;
    }
    if (character === "`") {
      const end = find("`", at + 1);
      if (end > at + 1) {
        add({ type: "code", text: text.slice(at + 1, end) });
        at = end + 1;
        continue;
      }
    }
    if (depth < MAX_DEPTH && (character === "*" || character === "_")) {
      for (const mark of [character + character, character]) {
        if (!text.startsWith(mark, at) || /\s|^$/.test(text[at + mark.length] ?? "")) continue;
        const end = find(mark, at + mark.length + 1);
        // Underscores inside words, as in file_names, are ordinary characters.
        const inWord = character === "_" && (isWord(text[at - 1]) || isWord(text[end + mark.length]));
        if (end < 0 || inWord || /\s/.test(text[end - 1]!)) continue;
        add({ type: mark.length === 2 ? "bold" : "italic", content: parseInline(text.slice(at + mark.length, end), depth + 1) });
        at = end + mark.length;
        continue scan;
      }
    }
    if (depth < MAX_DEPTH && character === "[") {
      const middle = find("](", at + 1);
      const end = middle < 0 ? -1 : find(")", middle + 2);
      const url = end < 0 ? "" : text.slice(middle + 2, end).trim();
      if (/^https?:\/\/[^\s<>"]+$/i.test(url) && middle > at + 1 && !text.slice(at + 1, middle).includes("[")) {
        add({ type: "link", content: parseInline(text.slice(at + 1, middle), depth + 1), url });
        at = end + 1;
        continue;
      }
    }
    plain += character;
    at++;
  }
  if (plain) result.push({ type: "text", text: plain });
  return result;
}

/** The text without any formatting, for places with room for only one line. */
export function plainText(text: string): string {
  const inline = (nodes: Inline[]): string => nodes.map((node) => ("text" in node ? node.text : inline(node.content))).join("");
  const block = (node: Block): string => {
    switch (node.type) {
      case "heading":
        return inline(node.content);
      case "paragraph":
        return node.lines.map(inline).join(" ");
      case "list":
        return node.items.map((item) => [inline(item.content), ...item.blocks.map(block)].join(" ")).join(", ");
      case "quote":
        return node.blocks.map(block).join(" ");
      case "code":
        return node.text;
      case "line":
        return "";
    }
  };
  return parseMarkdown(text).map(block).filter(Boolean).join(" ");
}

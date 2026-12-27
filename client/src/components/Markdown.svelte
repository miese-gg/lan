<script lang="ts">
  import { parseMarkdown, type Block, type Inline } from "../markdown";

  let { text }: { text: string } = $props();
  const blocks = $derived(parseMarkdown(text));
</script>

{#snippet inline(nodes: Inline[])}
  {#each nodes as node, index (index)}{#if node.type === "text"}{node.text}{:else if node.type === "code"}<code>{node.text}</code>{:else if node.type === "bold"}<strong>{@render inline(node.content)}</strong>{:else if node.type === "italic"}<em>{@render inline(node.content)}</em>{:else if node.type === "link"}<span class="info">{@render inline(node.content)}</span> <span class="quiet">({node.url})</span>{/if}{/each}
{/snippet}

{#snippet list(nodes: Block[])}
  {#each nodes as node, index (index)}
    {#if node.type === "heading"}
      <p class={["heading", { large: node.level === 1 }]} role="heading" aria-level={Math.min(node.level + 2, 6)}>{@render inline(node.content)}</p>
    {:else if node.type === "paragraph"}
      <p>{#each node.lines as line, number (number)}{#if number > 0}<br />{/if}{@render inline(line)}{/each}</p>
    {:else if node.type === "list"}
      <svelte:element this={node.ordered ? "ol" : "ul"} start={node.ordered ? node.start : undefined}>
        {#each node.items as item, number (number)}<li>{@render inline(item.content)}{@render list(item.blocks)}</li>{/each}
      </svelte:element>
    {:else if node.type === "quote"}
      <blockquote>{@render list(node.blocks)}</blockquote>
    {:else if node.type === "code"}
      <pre>{node.text}</pre>
    {:else}
      <hr />
    {/if}
  {/each}
{/snippet}

<div class="markdown">{@render list(blocks)}</div>

<style>
  .markdown {
    max-width: 80ch;
    overflow-wrap: anywhere;
  }
  .markdown :global(> * + *) {
    margin-top: 10px;
  }
  .heading {
    font-weight: 700;
  }
  .large {
    font-size: var(--lead);
    font-weight: 400;
  }
  ul,
  ol {
    margin: 0;
    padding-left: 24px;
  }
  ul {
    list-style: "– ";
    padding-left: 18px;
  }
  li::marker {
    color: var(--muted);
  }
  blockquote {
    margin: 0;
    padding-left: 14px;
    border-left: 2px solid var(--edge);
    color: var(--muted);
  }
  code,
  pre {
    background: var(--night);
    font: inherit;
  }
  code {
    padding: 0 4px;
  }
  pre {
    margin: 0;
    padding: 10px 12px;
    border: 1px solid var(--edge);
    white-space: pre-wrap;
  }
  hr {
    border: 0;
    border-top: 1px solid var(--edge);
  }
</style>

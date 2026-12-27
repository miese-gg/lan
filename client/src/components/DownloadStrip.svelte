<script lang="ts">
  import { formatSize } from "../format";
  import type { Library } from "../library.svelte";
  import ProgressBar from "./ProgressBar.svelte";

  let { library, onopen }: { library: Library; onopen: () => void } = $props();

  const running = $derived(library.transfers.filter((transfer) => transfer.state === "running"));
  // The oldest one is the most interesting: it finishes first.
  const transfer = $derived(running.at(-1));
</script>

{#if transfer}
  <footer>
    <button class="open" onclick={onopen}>{transfer.title}{running.length > 1 ? ` and ${running.length - 1} more` : ""}</button>
    <ProgressBar {transfer} />
    <span class="quiet">{formatSize(transfer.received)} of {formatSize(transfer.size)}</span>
  </footer>
{/if}

<style>
  footer {
    display: grid;
    grid-template-columns: auto minmax(60px, 1fr) auto;
    align-items: center;
    gap: 18px;
    padding: 10px 20px;
    border-top: 1px solid var(--edge);
    background: var(--raised);
  }
</style>

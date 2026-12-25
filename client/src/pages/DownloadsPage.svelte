<script lang="ts">
  import ProgressBar from "../components/ProgressBar.svelte";
  import { formatSize } from "../format";
  import type { Library, Transfer } from "../library.svelte";

  interface Props {
    library: Library;
    onopen: (gameId: string) => void;
  }
  let { library, onopen }: Props = $props();

  const running = $derived(library.transfers.filter((transfer) => transfer.state === "running"));
  const finished = $derived(library.transfers.filter((transfer) => transfer.state !== "running"));
</script>

{#snippet row(transfer: Transfer)}
  <li>
    <div class="head">
      <button onclick={() => onopen(transfer.gameId)}>{transfer.title} {transfer.version}</button>
      {#if transfer.state === "done"}
        <span class="badge installed">installed</span><span class="size">{formatSize(transfer.size)}</span>
      {:else if transfer.state === "failed"}
        <span class="badge failed">failed</span>
      {/if}
    </div>
    {#if transfer.state === "running"}<ProgressBar {transfer} />{/if}
  </li>
{/snippet}

<h1 class="page-title">Downloads</h1>

{#if library.transfers.length === 0}
  <p class="notice">No downloads yet. Install a game from the library to see it here.</p>
{/if}
{#if running.length > 0}
  <h2 class="section-title">Running</h2>
  <ul>{#each running as transfer (transfer.gameId)}{@render row(transfer)}{/each}</ul>
{/if}
{#if finished.length > 0}
  <h2 class="section-title">Finished</h2>
  <ul>{#each finished as transfer (transfer.gameId)}{@render row(transfer)}{/each}</ul>
{/if}

<style>
  ul {
    display: grid;
    gap: 10px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    padding: 13px;
    border: 1px solid var(--hair);
    background: var(--panel);
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
  }
  .head + :global(.progress) {
    margin-top: 10px;
  }
  button {
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--amber-soft);
    text-align: left;
  }
  button:hover {
    text-decoration: underline;
  }
  .size {
    margin-left: auto;
    color: var(--muted);
    font-size: 13px;
  }
</style>

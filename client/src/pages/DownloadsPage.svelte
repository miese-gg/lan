<script lang="ts">
  import ProgressBar from "../components/ProgressBar.svelte";
  import { formatSize, percent } from "../format";
  import type { Library } from "../library.svelte";

  interface Props {
    library: Library;
    onopen: (gameId: string) => void;
  }
  let { library, onopen }: Props = $props();
</script>

<h1>Downloads</h1>

{#if library.transfers.length === 0}
  <p class="notice">No downloads yet. Install a game from the library to see it here.</p>
{:else}
  <ul>
    {#each library.transfers as transfer (transfer.gameId)}
      <li>
        <button class="open" onclick={() => onopen(transfer.gameId)}>{transfer.title} {transfer.version}</button>
        {#if transfer.state === "running"}
          <span class="info">{percent(transfer.received, transfer.size)}%</span>
          <div class="bar"><ProgressBar label={`Downloading ${transfer.title}`} value={percent(transfer.received, transfer.size)} /></div>
        {:else if transfer.state === "done"}
          <span class="quiet">{formatSize(transfer.size)}, installed</span>
        {:else}
          <span class="wrong">failed</span>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  h1 {
    margin-bottom: 24px;
  }
  li {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 10px 16px;
    padding: 14px 0;
    border-top: 1px solid var(--edge);
  }
  .bar {
    grid-column: 1 / -1;
  }
</style>

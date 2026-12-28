<script lang="ts">
  import type { Updating } from "../updating.svelte";

  interface Props {
    updating: Updating;
    /** A restart would interrupt this. */
    publishing: boolean;
  }
  let { updating, publishing }: Props = $props();
</script>

{#if updating.problem}
  <footer class="problem" role="alert">
    <span>{updating.problem}</span>
    <button class="btn" onclick={() => (updating.problem = "")}>Close</button>
  </footer>
{/if}
{#if updating.version}
  <footer>
    <span role="status">
      {#if updating.restarting}
        Starting version {updating.version}. This can take a minute.
      {:else}
        Update ready: miese.gg LAN client {updating.version}{publishing ? ". You can restart after publishing." : ""}
      {/if}
    </span>
    <button class="btn main" disabled={publishing || updating.restarting} onclick={() => updating.restart()}>Restart</button>
  </footer>
{/if}

<style>
  footer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 18px;
    padding: 10px 20px;
    border-top: 1px solid var(--edge);
    border-left: 4px solid var(--cyan);
    background: var(--raised);
  }
  .problem {
    border-left-color: var(--red);
  }
  span {
    overflow-wrap: anywhere;
  }
</style>

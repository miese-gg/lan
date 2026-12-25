<script lang="ts">
  import type { Game } from "../api/hub";
  import type { InstalledGame, Library } from "../library.svelte";
  import ProgressBar from "./ProgressBar.svelte";

  interface Props {
    library: Library;
    gameId: string;
    /** Missing while the hub can't be reached; installed games stay playable. */
    game?: Game;
    onplay: (game: InstalledGame) => void;
  }
  let { library, gameId, game, onplay }: Props = $props();

  const installed = $derived(library.installed[gameId]);
  const transfer = $derived(library.transferFor(gameId));
  const state = $derived(game ? library.stateOf(game) : undefined);
  const title = $derived(game?.title ?? installed?.title ?? gameId);
</script>

{#if transfer?.state === "failed"}
  <p class="failed" role="alert">
    The download failed.{installed ? ` Version ${installed.version} still works.` : ""}
  </p>
{/if}
{#if transfer?.state === "running"}
  <ProgressBar {transfer} />
{/if}
<div class="actions">
  {#if game && (state === "available" || state === "update")}
    <button class="btn primary" onclick={() => library.install(game)}>
      {transfer?.state === "failed" ? "Try again" : state === "update" ? "Update" : "Install"}
      <span class="visually-hidden">{title}</span>
    </button>
  {/if}
  {#if installed && state !== "downloading"}
    <button class={["btn", { primary: state !== "update" }]} onclick={() => onplay(installed)}>
      Play <span class="visually-hidden">{title}</span>
    </button>
  {/if}
</div>

<style>
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .failed {
    margin: 0 0 8px;
    color: var(--red);
    font-size: 13px;
  }
</style>

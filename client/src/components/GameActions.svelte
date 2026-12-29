<script lang="ts">
  import type { Game } from "../api/hub";
  import { percent } from "../format";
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
  const decision = $derived(game ? library.decide(game) : undefined);
  const status = $derived(decision?.state);
  const title = $derived(game?.title ?? installed?.title ?? gameId);
  const installLabel = $derived(
    transfer?.state === "failed" ? "Try again" : status === "update" ? "Update" : status === "switch" ? "Switch version" : "Install",
  );
  let confirming = $state(false);

  function install() {
    if (!game) return;
    if (decision?.older && !confirming) {
      confirming = true;
      return;
    }
    confirming = false;
    void library.install(game);
  }
</script>

{#if transfer?.state === "running"}
  <ProgressBar label={`Downloading ${transfer.title}`} value={percent(transfer.received, transfer.size)} />
{:else if confirming}
  <div class="confirm" role="alert">
    <p>{decision?.offered?.version} is older than your version. Saved games may not work with it.</p>
    <div class="actions">
      <button class="btn main" onclick={install}>Continue</button>
      <button class="btn" onclick={() => (confirming = false)}>Cancel</button>
    </div>
  </div>
{:else}
  <div class="actions">
    {#if status === "available" || status === "update" || status === "switch"}
      <button class={["btn", { main: installed }]} onclick={install}>{installLabel} <span class="visually-hidden">{title}</span></button>
    {/if}
    {#if installed && status !== "switch"}
      <button class={["btn", { main: status !== "update" && !decision?.withdrawn }]} onclick={() => onplay(installed)}>
        Play{decision?.withdrawn ? " anyway" : ""} <span class="visually-hidden">{title}</span>
      </button>
    {/if}
  </div>
{/if}

<style>
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .confirm {
    display: grid;
    gap: 10px;
  }
</style>

<script lang="ts">
  import { describeError, releaseNotes, type Hub } from "../api/hub";
  import GameActions from "../components/GameActions.svelte";
  import StateBadge from "../components/StateBadge.svelte";
  import { formatDate, formatPlatform, formatSize, shortKey } from "../format";
  import type { InstalledGame, Library } from "../library.svelte";

  interface Props {
    hub: Hub;
    library: Library;
    gameId: string;
    onback: () => void;
    onplay: (game: InstalledGame) => void;
  }
  let { hub, library, gameId, onback, onplay }: Props = $props();

  let attempt = $state(0);
  const request = $derived.by(() => {
    void attempt; // "Try again" starts a new request.
    return hub.getGame(gameId).then((game) => {
      library.remember([game]);
      return game;
    });
  });
  const title = $derived(library.known[gameId]?.title ?? library.installed[gameId]?.title ?? gameId);
  const installed = $derived(library.installed[gameId]);
</script>

<button class="btn back" onclick={onback}>← Library</button>
<h1 class="page-title" tabindex="-1" {@attach (heading: HTMLElement) => heading.focus()}>{title}</h1>

{#await request}
  <p class="notice" role="status">Loading game…</p>
{:then game}
  {#if game.yanked_at}
    <p class="notice error">This game was withdrawn on {formatDate(game.yanked_at)}. New installs are not possible.</p>
  {/if}
  <div class="summary">
    <p><StateBadge state={library.stateOf(game)} /></p>
    <GameActions {library} {gameId} {game} {onplay} />
  </div>

  <p class="plain-text">{game.description_md || "No description."}</p>

  <h2 class="section-title">Details</h2>
  <dl>
    <dt>Published by</dt>
    <dd>{game.owner.nickname} {#if game.owner.active_pubkey}<span class="quiet">(key {shortKey(game.owner.active_pubkey)})</span>{/if}</dd>
    <dt>Game ID</dt>
    <dd>{game.game_id}</dd>
    {#if installed}
      <dt>Installed version</dt>
      <dd>{installed.version}</dd>
    {/if}
    {#if game.latest_release}
      <dt>Latest version</dt>
      <dd>{game.latest_release.version} <span class="quiet">from {formatDate(game.latest_release.published_at)}</span></dd>
      <dt>Available for</dt>
      <dd>
        {#each game.latest_release.targets as target (`${target.os}/${target.arch}`)}
          <div>{formatPlatform(target)} <span class="quiet">{formatSize(target.size)}</span></div>
        {/each}
      </dd>
    {/if}
    {#if game.tags.length > 0}
      <dt>Tags</dt>
      <dd>{game.tags.map((tag) => `#${tag}`).join(" ")}</dd>
    {/if}
  </dl>

  {#if game.latest_release}
    <h2 class="section-title">What's new in {game.latest_release.version}</h2>
    {#await hub.getRelease(game.latest_release.release_id)}
      <p role="status">Loading release notes…</p>
    {:then loaded}
      <p class="plain-text">{releaseNotes(loaded) || "No release notes."}</p>
    {:catch}
      <p>The release notes couldn't be loaded.</p>
    {/await}
  {:else}
    <p class="notice">There is no release to install yet.</p>
  {/if}
{:catch error}
  <div class="notice error" role="alert">
    <p>{describeError(error)}</p>
    {#if installed}<p>Version {installed.version} is installed and still works.</p>{/if}
    <button class="btn" onclick={() => attempt++}>Try again</button>
  </div>
  <GameActions {library} {gameId} {onplay} />
{/await}

<style>
  .back {
    margin-bottom: 16px;
  }
  .summary {
    margin-bottom: 20px;
  }
  .summary p {
    margin: 0 0 12px;
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 6px 20px;
    margin: 0;
  }
  dt {
    color: var(--muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .quiet {
    color: var(--muted);
  }
</style>

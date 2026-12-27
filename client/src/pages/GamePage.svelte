<script lang="ts">
  import { describeError, releaseNotes, type Hub } from "../api/hub";
  import GameActions from "../components/GameActions.svelte";
  import GameNote from "../components/GameNote.svelte";
  import Markdown from "../components/Markdown.svelte";
  import { formatDate, formatPlatform, formatSize, initials, shortKey } from "../format";
  import { offeredRelease, type InstalledGame, type Library } from "../library.svelte";

  interface Props {
    hub: Hub;
    library: Library;
    gameId: string;
    onback: () => void;
    ontag: (tag: string) => void;
    onplay: (game: InstalledGame) => void;
    onuninstall: (game: InstalledGame) => void;
  }
  let { hub, library, gameId, onback, ontag, onplay, onuninstall }: Props = $props();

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
  let removing = $state(false);
</script>

<button class="btn back" onclick={onback}>← Library</button>

<div class="hero">
  <span class="initials" aria-hidden="true">{initials(title)}</span>
  <div>
    <h1 tabindex="-1" {@attach (heading: HTMLElement) => heading.focus()}>{title}</h1>
    {#await request}
      <p class="quiet" role="status">Loading game…</p>
    {:then game}
      <GameNote {library} {gameId} {game} />
      <div class="about">{#if game.description_md}<Markdown text={game.description_md} />{:else}<p class="quiet">No description.</p>{/if}</div>
      <GameActions {library} {gameId} {game} {onplay} />
    {:catch}
      <GameNote {library} {gameId} />
      <div class="about"><GameActions {library} {gameId} {onplay} /></div>
    {/await}
  </div>
</div>

{#await request then game}
  {const release = $derived(offeredRelease(game))}
  {#if release}
    <h2 class="label">What's new in {release.version}</h2>
    {#await hub.getRelease(release.release_id)}
      <p role="status">Loading release notes…</p>
    {:then loaded}
      {const notes = $derived(releaseNotes(loaded))}
      {#if notes}<Markdown text={notes} />{:else}<p class="quiet">No release notes.</p>{/if}
    {:catch}
      <p>The release notes couldn't be loaded.</p>
    {/await}
  {/if}

  <h2 class="label">Details</h2>
  <dl>
    <dt>Published by</dt>
    <dd>{game.owner.nickname} {#if game.owner.active_pubkey}<span class="quiet">(key {shortKey(game.owner.active_pubkey)})</span>{/if}</dd>
    {#if installed}
      <dt>Installed</dt>
      <dd>{installed.version}</dd>
    {/if}
    {#if release}
      <dt>{game.selected_release ? "Chosen by an admin" : "Newest"}</dt>
      <dd>{release.version} <span class="quiet">from {formatDate(release.published_at)}</span></dd>
      <dt>Available for</dt>
      <dd>
        {#each release.targets as target (`${target.os}/${target.arch}`)}
          <div>{formatPlatform(target)} <span class="quiet">{formatSize(target.size)}</span></div>
        {/each}
      </dd>
    {/if}
    {#if game.tags.length > 0}
      <dt>Tags</dt>
      <dd class="tags">
        {#each game.tags as tag (tag)}<button class="open" onclick={() => ontag(tag)}><span class="visually-hidden">Show games tagged </span>#{tag}</button>{/each}
      </dd>
    {/if}
  </dl>
{:catch error}
  <div class="notice error" role="alert">
    <p>{describeError(error)}</p>
    {#if installed}<p>Version {installed.version} is installed and still works.</p>{/if}
    <button class="btn" onclick={() => attempt++}>Try again</button>
  </div>
{/await}

{#if installed && library.transferFor(gameId)?.state !== "running"}
  <h2 class="label">On this computer</h2>
  {#if removing}
    <div class="notice" role="alert">
      <p>Remove {installed.title} from this computer? Files that didn't come with the game, such as saved games, stay in its folder.</p>
      <div class="buttons">
        <button class="btn" onclick={() => { removing = false; onuninstall(installed); }}>Remove</button>
        <button class="btn" onclick={() => (removing = false)}>Keep</button>
      </div>
    </div>
  {:else}
    <button class="btn" onclick={() => (removing = true)}>Remove from this computer</button>
  {/if}
{/if}

<style>
  .back {
    margin-bottom: 20px;
  }
  .hero {
    display: grid;
    grid-template-columns: 72px minmax(0, 1fr);
    gap: 20px;
    margin-bottom: 28px;
  }
  .hero .initials {
    width: 72px;
    height: 72px;
    font-size: var(--title);
  }
  .about {
    margin: 12px 0 18px;
  }
  .label {
    margin: 28px 0 10px;
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 6px 20px;
  }
  dt {
    color: var(--muted);
  }
  dd {
    overflow-wrap: anywhere;
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 14px;
  }
  .tags button {
    color: var(--amber-soft);
  }
  @media (max-width: 720px) {
    .hero {
      grid-template-columns: 1fr;
    }
    .hero .initials {
      display: none;
    }
  }
</style>

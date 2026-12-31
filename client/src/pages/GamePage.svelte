<script lang="ts">
  import { describeError, type Hub } from "../api/hub";
  import GameActions from "../components/GameActions.svelte";
  import GameNote from "../components/GameNote.svelte";
  import Markdown from "../components/Markdown.svelte";
  import Screenshots from "../components/Screenshots.svelte";
  import Tags from "../components/Tags.svelte";
  import VersionHistory from "../components/VersionHistory.svelte";
  import { formatDate, formatPlatform, formatPlayers, formatSize, initials, shortKey } from "../format";
  import type { AuthIdentity } from "../frame";
  import { offeredRelease, type InstalledGame, type Library } from "../library.svelte";
  import { whenHubIsBack } from "../reconnect.svelte";
  import { ShownPicture } from "../shown.svelte";

  interface Props {
    hub: Hub;
    library: Library;
    gameId: string;
    onback: () => void;
    ontag: (tag: string) => void;
    onplay: (game: InstalledGame) => void;
    onuninstall: (game: InstalledGame) => void;
    onbrowse: (game: InstalledGame) => void;
    /** Missing where games can't be edited. */
    onedit?: () => void;
    /** The user, who may edit own games, and as an admin every game. */
    user: AuthIdentity;
  }
  let { hub, library, gameId, onback, ontag, onplay, onuninstall, onbrowse, onedit, user }: Props = $props();

  let attempt = $state(0);
  let failed = false;
  const request = $derived.by(() => {
    void attempt; // "Try again" starts a new request.
    failed = false;
    const asked = hub.getGame(gameId).then((game) => {
      library.remember([game]);
      return game;
    });
    asked.catch(() => (failed = true));
    return asked;
  });
  whenHubIsBack(() => {
    if (failed) attempt++;
  });
  const title = $derived(library.known[gameId]?.title ?? library.installed[gameId]?.title ?? gameId);
  const installed = $derived(library.installed[gameId]);
  let removing = $state(false);
  const shots = $derived(library.known[gameId]?.screenshots ?? []);
  const picture = new ShownPicture(() => hub, () => library.known[gameId]);
</script>

<button class="btn back" onclick={onback}>← Library</button>

<div class={["hero", picture.url && "pictured"]}>
  {#if picture.url}<img src={picture.url} alt="" />{:else}<span class="initials" aria-hidden="true">{initials(title)}</span>{/if}
  <div>
    <h1 tabindex="-1" {@attach (heading: HTMLElement) => heading.focus()}>{title}</h1>
    {#await request}
      <p class="quiet" role="status">Loading game…</p>
    {:then game}
      <GameNote {library} {gameId} {game} />
      <div class="buttons actions">
        <GameActions {library} {gameId} {game} {onplay} />
        {#if onedit && (user.role === "admin" || user.user_id === game.owner?.user_id)}<button class="btn" onclick={onedit}>Edit game</button>{/if}
      </div>
      {const release = $derived(offeredRelease(game))}
      <h2 class="visually-hidden">Details</h2>
      <dl>
        {#if game.players}
          <dt>Players</dt>
          <dd>{formatPlayers(game.players).replace(/ .*/, "")}</dd>
        {/if}
        <dt>Published by</dt>
        <dd>{game.owner?.nickname ?? "the hub"} {#if game.owner?.active_pubkey}<span class="quiet">(key {shortKey(game.owner.active_pubkey)})</span>{/if}</dd>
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
          <dd><Tags tags={game.tags} {ontag} /></dd>
        {/if}
      </dl>
    {:catch}
      <GameNote {library} {gameId} />
      <div class="actions"><GameActions {library} {gameId} {onplay} /></div>
    {/await}
  </div>
  {#if shots.length > 0}<div class="shots"><Screenshots {hub} {shots} /></div>{/if}
</div>

{#await request then game}
  <details open>
    <summary><h2 class="label">Description</h2></summary>
    {#if game.description_md}<Markdown text={game.description_md} />{:else}<p class="quiet">No description.</p>{/if}
  </details>
  {const release = $derived(offeredRelease(game))}
  {#if release}<VersionHistory {hub} {gameId} offered={release.release_id} />{/if}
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
    <div class="buttons">
      <button class="btn" onclick={() => onbrowse(installed)}>Browse local files</button>
      <button class="btn" onclick={() => (removing = true)}>Remove from this computer</button>
    </div>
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
  .hero.pictured {
    grid-template-columns: minmax(0, 360px) minmax(0, 1fr);
  }
  .hero > img {
    display: block;
    width: 100%;
    aspect-ratio: 16 / 9;
    border: 1px solid var(--edge);
    object-fit: cover;
  }
  .hero .initials {
    width: 72px;
    height: 72px;
    font-size: var(--title);
  }
  .shots {
    grid-column: 1 / -1;
  }
  .actions {
    margin: 14px 0 20px;
  }
  .label {
    margin: 28px 0 10px;
  }
  summary {
    width: fit-content;
    margin: 28px 0 10px;
    color: var(--muted);
    cursor: pointer;
  }
  summary:hover {
    color: var(--amber);
  }
  summary .label {
    display: inline;
    color: inherit;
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
    flex-wrap: wrap;
    align-items: start;
    gap: 8px;
  }
  @media (min-width: 1360px) {
    .hero:has(.shots) {
      grid-template-columns: 72px minmax(0, 1fr) minmax(0, 1fr);
    }
    .hero.pictured:has(.shots) {
      grid-template-columns: minmax(0, 360px) minmax(0, 1fr) minmax(0, 290px);
    }
    .shots {
      grid-column: auto;
    }
  }
  @media (max-width: 720px) {
    .hero,
    .hero.pictured {
      grid-template-columns: 1fr;
    }
    .hero .initials {
      display: none;
    }
  }
</style>

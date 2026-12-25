<script lang="ts">
  import type { AuthIdentity, View } from "../frame";
  import type { Library } from "../library.svelte";

  interface Props {
    user: AuthIdentity;
    library: Library;
    view: View;
    onnavigate: (view: View) => void;
  }
  let { user, library, view, onnavigate }: Props = $props();

  const installed = $derived(library.installedGames);

  const links = $derived([
    { page: "library" as const, icon: "▦", label: "Library", count: 0 },
    { page: "downloads" as const, icon: "▼", label: "Downloads", count: library.activeDownloads },
  ]);
</script>

<aside>
  <div class="user">
    <div class="avatar" aria-hidden="true">{Array.from(user.nickname).slice(0, 2).join("").toUpperCase()}</div>
    <div class="who"><b>{user.nickname}</b><small>{user.role}</small></div>
  </div>

  <nav aria-label="Main">
    {#each links as link (link.page)}
      <button class="link" aria-current={view.page === link.page ? "page" : undefined} onclick={() => onnavigate({ page: link.page })}>
        <span class="icon" aria-hidden="true">{link.icon}</span>
        <span class="label">{link.label}</span>
        {#if link.count > 0}
          <span class="count">{link.count}<span class="visually-hidden"> active</span></span>
        {/if}
      </button>
    {/each}
  </nav>

  <section aria-labelledby="installed-heading">
    <h2 id="installed-heading">Installed</h2>
    {#if installed.length === 0}
      <p>No games yet</p>
    {:else}
      <ul>
        {#each installed as game (game.gameId)}
          <li>
            <button
              class="game"
              aria-current={view.page === "game" && view.gameId === game.gameId ? "page" : undefined}
              onclick={() => onnavigate({ page: "game", gameId: game.gameId })}
            >
              <span class="title">{game.title}</span>
              {#if library.hasUpdate(game.gameId)}<span class="update">update</span>{/if}
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
</aside>

<style>
  aside {
    min-height: 0;
    padding: 18px 12px;
    overflow: auto;
    border-right: 1px solid var(--line);
    background: var(--side);
  }
  .user {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 16px;
    padding: 0 7px 18px;
    border-bottom: 1px dashed var(--line);
  }
  .avatar {
    display: grid;
    flex: none;
    place-items: center;
    width: 37px;
    height: 37px;
    border: 1px solid var(--cyan-dim);
    background: #07141c;
    color: var(--cyan);
  }
  .who {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  b {
    display: block;
    color: var(--amber-soft);
    font-weight: 400;
  }
  small {
    color: var(--muted);
    font-size: var(--small);
  }
  nav {
    display: grid;
    gap: 4px;
  }
  .link {
    display: flex;
    align-items: center;
    gap: 9px;
    width: 100%;
    padding: 8px;
    border: 1px solid transparent;
    background: transparent;
    color: var(--muted);
    text-align: left;
  }
  .link:hover,
  .game:hover {
    background: rgb(255 176 0 / 6%);
    color: var(--amber-soft);
  }
  .link[aria-current="page"] {
    border-color: var(--amber-soft);
    background: var(--amber);
    color: var(--on-amber);
  }
  .icon {
    width: 17px;
    color: var(--cyan);
  }
  [aria-current="page"] .icon {
    color: inherit;
  }
  .count {
    margin-left: auto;
    padding: 0 6px;
    border: 1px solid currentColor;
    font-size: var(--small);
  }
  h2 {
    margin: 22px 8px 7px;
    color: var(--amber-dim);
    font-size: var(--small);
    font-weight: 400;
    letter-spacing: 0.16em;
    text-transform: uppercase;
  }
  p,
  ul {
    margin: 0;
    padding: 0;
    color: var(--muted);
    font-size: 13px;
    list-style: none;
  }
  p {
    padding: 0 8px;
  }
  .game {
    display: flex;
    gap: 8px;
    width: 100%;
    padding: 5px 8px;
    border: 0;
    background: transparent;
    text-align: left;
  }
  .game[aria-current="page"] {
    color: var(--amber-soft);
    text-decoration: underline;
  }
  .title {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .update {
    margin-left: auto;
    color: var(--amber);
    font-size: var(--small);
  }
  @media (max-width: 720px) {
    aside {
      padding: 12px 6px;
    }
    .user {
      justify-content: center;
      padding: 0 0 12px;
    }
    .who,
    section {
      display: none;
    }
    .link {
      position: relative;
      justify-content: center;
      padding: 9px 4px;
    }
    .icon {
      width: auto;
    }
    .count {
      margin-left: 0;
      padding: 0 3px;
    }
    /* Hidden visually only, so the button keeps its name for screen readers. */
    .label {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }
  }
</style>

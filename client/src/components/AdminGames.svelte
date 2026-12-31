<script lang="ts">
  import type { Admin, ManagedGames } from "../admin.svelte";
  import { CLIENT_ID, describeError, type Game, type Hub } from "../api/hub";
  import { whenHubIsBack } from "../reconnect.svelte";

  interface Props {
    hub: Hub;
    admin: Admin;
    managed: ManagedGames;
    onchange: (game: Game) => void;
  }
  let { hub, admin, managed, onchange }: Props = $props();

  let problem = $state("");
  let busy = $state(false);
  /** The game whose withdrawal is being prepared. */
  let withdrawing = $state("");
  /** A release ID, or "game" for all of it. */
  let what = $state("");
  let reason = $state("");

  async function attempt(work: () => Promise<void>) {
    problem = "";
    busy = true;
    try {
      await work();
    } catch (error) {
      problem = describeError(error);
    } finally {
      busy = false;
    }
  }

  const load = () => attempt(() => managed.load(hub));
  void load();
  whenHubIsBack(() => {
    if (!managed.games && problem) void load();
  });

  const change = (work: () => Promise<Game>) =>
    attempt(async () => {
      const game = await work();
      managed.replace(game);
      onchange(game);
      withdrawing = "";
    });

  /** The releases that can be chosen. The hub tells only about the newest and the chosen one. */
  function releases(game: Game) {
    const { latest_release: latest, selected_release: selected } = game;
    return [latest, selected?.release_id === latest?.release_id ? null : selected].filter((release) => release !== null);
  }

  const rule = (game: Game) => (game.selected_release ? `${game.version_rule} ${game.selected_release.release_id}` : "newest");

  function choose(game: Game, select: HTMLSelectElement) {
    const [kind, releaseId] = select.value.split(" ");
    void change(() => admin.chooseVersion(game.game_id, releaseId ?? null, kind === "required")).then(() => {
      // After a problem, the menu must show what is really set.
      select.value = rule(managed.games?.find((other) => other.game_id === game.game_id) ?? game);
    });
  }

  function prepare(game: Game) {
    [withdrawing, what, reason] = [game.game_id, releases(game)[0]?.release_id ?? "game", ""];
  }

  const withdraw = (game: Game) =>
    change(() => (what === "game" ? admin.withdrawGame(game.game_id, reason.trim()) : admin.withdrawRelease(what, reason.trim())));
</script>

{#if problem}
  <div class="notice error" role="alert">
    <p>{problem}</p>
    {#if !managed.games}<button class="btn" onclick={load}>Try again</button>{/if}
  </div>
{/if}

{#if managed.games}
  <ul>
    {#each managed.games as game (game.game_id)}
      {const isClient = $derived(game.game_id === CLIENT_ID)}
      {const choices = $derived(releases(game))}
      <li aria-label={game.title}>
        <div class="row">
          <div class="name">
            <h2>{game.title}</h2>
            <span class="quiet">{game.latest_release ? `Newest: ${game.latest_release.version}` : "No version available"}{game.owner ? `, by ${game.owner.nickname}` : ""}</span>
          </div>
          {#if game.yanked_at}
            <button class="btn" disabled={busy} onclick={() => change(() => admin.withdrawGame(game.game_id, null))}>Bring back</button>
          {:else}
            {#if !isClient && choices.length > 0}
              <label>
                <span class="quiet">Version for everyone</span>
                <select disabled={busy} value={rule(game)} onchange={(event) => choose(game, event.currentTarget)}>
                  <option value="newest">Always the newest</option>
                  {#each choices as release (release.release_id)}
                    <option value={`recommended ${release.release_id}`}>{release.version} recommended</option>
                    <option value={`required ${release.release_id}`}>{release.version} required</option>
                  {/each}
                </select>
              </label>
            {/if}
            {#if !isClient || choices.length > 0}<button class="btn" disabled={busy} onclick={() => prepare(game)}>Withdraw…</button>{/if}
          {/if}
        </div>

        {#if game.yanked_at}<p class="wrong">Withdrawn: {game.yank_reason}</p>{/if}
        {#if withdrawing === game.game_id}
          <form class="form notice" onsubmit={(event) => { event.preventDefault(); void withdraw(game); }}>
            <label>
              Withdraw
              <select bind:value={what}>
                {#each choices as release (release.release_id)}<option value={release.release_id}>version {release.version}</option>{/each}
                {#if !isClient}<option value="game">the whole game</option>{/if}
              </select>
            </label>
            <label>Reason <span class="quiet">everyone can read it</span> <input bind:value={reason} required pattern=".*\S.*" maxlength="500" placeholder="Crashes when joining a server." /></label>
            <p class="quiet">
              {#if isClient}
                Nobody gets this version anymore. Clients that already have it keep it until the hub brings a newer one.
              {:else}
                Nobody can install it anymore. Where it is installed, it still works and shows your reason.
              {/if}
            </p>
            <div class="buttons">
              <button class="btn main" disabled={busy}>Withdraw</button>
              <button type="button" class="btn" onclick={() => (withdrawing = "")}>Cancel</button>
            </div>
          </form>
        {/if}
        {#each game.yanked_releases as release (release.release_id)}
          <div class="row">
            <p class="name"><span class="wrong">{release.version} withdrawn:</span> {release.yank_reason}</p>
            <button class="btn" disabled={busy} onclick={() => change(() => admin.withdrawRelease(release.release_id, null))}>Bring back <span class="visually-hidden">{release.version}</span></button>
          </div>
        {/each}
      </li>
    {:else}
      <li class="quiet">Nobody has published a game on this hub yet.</li>
    {/each}
  </ul>
{:else if !problem}
  <p role="status">Loading games…</p>
{/if}

<style>
  li {
    display: grid;
    gap: 12px;
    padding: 14px 0;
    border-top: 1px solid var(--edge);
  }
  .notice {
    margin-bottom: 16px;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 12px;
  }
  .name {
    flex: 1 1 220px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  h2 {
    font-size: var(--text);
  }
  .row select {
    display: block;
    max-width: 260px;
    margin-top: 3px;
    padding: 7px 28px 7px 12px;
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
</style>

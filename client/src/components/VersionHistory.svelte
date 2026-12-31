<script lang="ts">
  import { describeError, HubError, releaseNotes, type Hub, type ReleaseHistory } from "../api/hub";
  import { formatDate } from "../format";
  import { whenHubIsBack } from "../reconnect.svelte";
  import Markdown from "./Markdown.svelte";

  interface Props {
    hub: Hub;
    gameId: string;
    /** The release that players are offered. */
    offered: string;
  }
  let { hub, gameId, offered }: Props = $props();

  let releases = $state.raw<ReleaseHistory["releases"]>([]);
  let next = $state<number | null>();
  let busy = $state(false);
  let problem = $state("");

  /** A hub from before the version history only knows the notes of single releases. */
  async function onlyOffered(): Promise<ReleaseHistory> {
    const release = await hub.getRelease(offered);
    return { releases: [{ ...release, changelog_md: releaseNotes(release) ?? "" }], next_before: null };
  }

  async function load() {
    busy = true;
    problem = "";
    try {
      const page = await hub.listReleases(gameId, next ?? undefined).catch((error: unknown) => {
        if (error instanceof HubError && error.code === "not_found") return onlyOffered();
        throw error;
      });
      releases = [...releases, ...page.releases];
      next = page.next_before;
    } catch (error) {
      problem = describeError(error);
    } finally {
      busy = false;
    }
  }
  void load();
  whenHubIsBack(() => {
    if (problem) void load();
  });
</script>

<h2 class="label">What's new</h2>
{#each releases as release (release.release_id)}
  <article>
    <h3>{release.version} <span class="quiet">{formatDate(release.published_at)}</span></h3>
    {#if release.changelog_md}<Markdown text={release.changelog_md} />{:else}<p class="quiet">No release notes.</p>{/if}
  </article>
{/each}
{#if busy}
  <p role="status">Loading release notes…</p>
{:else if problem}
  <p>The release notes couldn't be loaded. {problem}</p>
  <button class="btn" onclick={load}>Try again</button>
{:else if next}
  <button class="btn" onclick={load}>Show older versions</button>
{/if}

<style>
  .label {
    margin: 28px 0 10px;
  }
  article {
    margin-bottom: 22px;
  }
  h3 {
    margin-bottom: 6px;
    font-size: inherit;
  }
</style>

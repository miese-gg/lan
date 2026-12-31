<script lang="ts">
  import type { Game, Hub } from "../api/hub";
  import { whenHubIsBack } from "../reconnect.svelte";

  let { hub, shots }: { hub: Hub; shots: NonNullable<Game["screenshots"]> } = $props();

  let attempt = $state(0);
  let failed = false;
  whenHubIsBack(() => {
    if (failed) attempt++;
  });

  /** A new attempt asks again; the hub object keeps the pictures that were loaded before. */
  function load(sha256: string, _attempt: number) {
    const loading = hub.getPicture(sha256);
    loading.catch(() => (failed = true));
    return loading;
  }

  /** The one that is shown large. */
  let large = $state<number | undefined>();
  let dialog = $state<HTMLDialogElement>();

  const step = (by: number) => (large = ((large ?? 0) + by + shots.length) % shots.length);

  function onkeydown(event: KeyboardEvent) {
    if (event.key === "ArrowRight") step(1);
    if (event.key === "ArrowLeft") step(-1);
  }
</script>

<ul aria-label="Screenshots">
  {#each shots as shot, index (shot.sha256)}
    <li>
      <button aria-label={`Screenshot ${index + 1}, show large`} onclick={() => (large = index)}>
        {#await load(shot.sha256, attempt) then url}<img src={url} alt="" />{:catch}<span class="quiet">not loaded</span>{/await}
      </button>
    </li>
  {/each}
</ul>

{#if large !== undefined}
  <dialog bind:this={dialog} aria-label="Screenshot" onclose={() => (large = undefined)} {onkeydown} {@attach (shown: HTMLDialogElement) => shown.showModal()}>
    {#await load(shots[large]!.sha256, attempt) then url}
      <img src={url} alt={`Screenshot ${large + 1} of ${shots.length}`} />
    {:catch}
      <p>This screenshot couldn't be loaded.</p>
    {/await}
    <div>
      {#if shots.length > 1}<button class="btn" onclick={() => step(-1)}>← Previous</button>{/if}
      <span class="quiet">{large + 1} of {shots.length}</span>
      {#if shots.length > 1}<button class="btn" onclick={() => step(1)}>Next →</button>{/if}
      <button class="btn" onclick={() => dialog?.close()}>Close</button>
    </div>
  </dialog>
{/if}

<style>
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(130px, 1fr));
    align-content: start;
    gap: 10px;
    padding: 0;
    list-style: none;
  }
  li button {
    display: grid;
    place-items: center;
    width: 100%;
    aspect-ratio: 16 / 9;
    padding: 0;
    border: 1px solid var(--edge);
    background: var(--raised);
    cursor: pointer;
  }
  li button:hover {
    border-color: var(--amber);
  }
  li img {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  dialog {
    max-width: none;
    margin: auto;
    padding: 16px;
    border: 1px solid var(--edge);
    background: var(--night);
    color: var(--ink);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 75%);
  }
  dialog img {
    display: block;
    width: min(1280px, 88vw, 78vh * 16 / 9);
    aspect-ratio: 16 / 9;
    object-fit: contain;
  }
  dialog div {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 14px;
    margin-top: 14px;
  }
</style>

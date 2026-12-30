<script lang="ts" module>
  /** A screenshot in the form. One that is already on the hub has a hash. */
  export interface Shot {
    url: string;
    sha256?: string;
  }
</script>

<script lang="ts">
  import { describeError } from "../api/hub";
  import { preparePicture } from "../picture";
  import { MAX_SCREENSHOTS } from "../publisher";

  let { shots = $bindable() }: { shots: Shot[] } = $props();

  let input: HTMLInputElement;
  let problem = $state("");
  const free = $derived(MAX_SCREENSHOTS - shots.length);

  async function choose() {
    const files = [...(input.files ?? [])];
    input.value = ""; // The same files can be chosen again.
    problem = files.length > free ? `Only ${MAX_SCREENSHOTS} screenshots are possible, so some were left out.` : "";
    for (const file of files.slice(0, free)) {
      try {
        const url = await preparePicture(file);
        if (!shots.some((shot) => shot.url === url)) shots = [...shots, { url }];
      } catch (error) {
        problem = `${file.name}: ${describeError(error)}`;
      }
    }
  }
</script>

<div role="group" aria-label="Screenshots">
  <span>Screenshots <span class="quiet">up to {MAX_SCREENSHOTS}, cut to 16:9</span></span>
  {#if shots.length > 0}
    <ul>
      {#each shots as shot, index (shot.sha256 ?? shot.url)}
        <li>
          {#if shot.url}<img src={shot.url} alt={`Screenshot ${index + 1}`} />{:else}<span class="missing quiet">not loaded</span>{/if}
          <button type="button" class="btn" aria-label={`Remove screenshot ${index + 1}`} onclick={() => (shots = shots.filter((other) => other !== shot))}>Remove</button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if problem}<p class="wrong" role="alert">{problem}</p>{/if}
  {#if free > 0}<button type="button" class="btn" onclick={() => input.click()}>Add screenshots</button>{/if}
  <input bind:this={input} type="file" multiple accept="image/png,image/jpeg,image/webp" aria-label="Screenshot files" hidden onchange={choose} />
</div>

<style>
  div {
    display: grid;
    gap: 8px;
    justify-items: start;
    width: 100%;
  }
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(170px, 1fr));
    gap: 12px;
    width: 100%;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    gap: 6px;
    justify-items: start;
  }
  img,
  .missing {
    display: grid;
    place-items: center;
    width: 100%;
    aspect-ratio: 16 / 9;
    border: 1px solid var(--edge);
    object-fit: cover;
  }
</style>

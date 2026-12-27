<script lang="ts">
  import { describeError } from "../api/hub";
  import { preparePicture } from "../picture";

  interface Props {
    /** What is shown: a data URL, or empty for no picture. */
    picture: string;
  }
  let { picture = $bindable() }: Props = $props();

  let input: HTMLInputElement;
  let problem = $state("");

  async function choose() {
    const file = input.files?.[0];
    input.value = ""; // The same file can be chosen again.
    if (!file) return;
    problem = "";
    try {
      picture = await preparePicture(file);
    } catch (error) {
      problem = describeError(error);
    }
  }
</script>

<div role="group" aria-label="Picture">
  <span>Picture <span class="quiet">cut to 16:9</span></span>
  {#if picture}<img src={picture} alt="How the game will look" />{/if}
  {#if problem}<p class="wrong" role="alert">{problem}</p>{/if}
  <div class="buttons">
    <button type="button" class="btn" onclick={() => input.click()}>{picture ? "Choose another picture" : "Choose picture"}</button>
    {#if picture}<button type="button" class="btn" onclick={() => (picture = "")}>Remove picture</button>{/if}
  </div>
  <input bind:this={input} type="file" accept="image/png,image/jpeg,image/webp" aria-label="Picture file" hidden onchange={choose} />
</div>

<style>
  div[role="group"] {
    display: grid;
    gap: 8px;
    justify-items: start;
    width: 100%;
  }
  img {
    width: min(360px, 100%);
    aspect-ratio: 16 / 9;
    border: 1px solid var(--edge);
    object-fit: cover;
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
</style>

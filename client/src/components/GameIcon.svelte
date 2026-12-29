<script lang="ts">
  import type { Game, Hub } from "../api/hub";
  import { initials } from "../format";
  import { ShownPicture } from "../shown.svelte";

  interface Props {
    hub: Hub;
    /** Missing while the hub can't be reached. */
    game?: Game;
    title: string;
    onclick: () => void;
  }
  let { hub, game, title, onclick }: Props = $props();

  const picture = new ShownPicture(() => hub, () => game);
</script>

<!-- The title beside it opens the same page for keyboards and screen readers. -->
<button class="initials" tabindex="-1" aria-hidden="true" {onclick}>
  {#if picture.url}<img src={picture.url} alt="" />{:else}{initials(title)}{/if}
</button>

<style>
  img {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
</style>

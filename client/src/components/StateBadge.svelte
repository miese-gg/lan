<script lang="ts">
  import type { GameState } from "../library.svelte";

  let { state }: { state: GameState } = $props();

  const labels: Record<GameState, string> = {
    "no-release": "no release yet",
    withdrawn: "withdrawn",
    unsupported: "not for your system",
    available: "available",
    downloading: "downloading",
    update: "update available",
    installed: "installed",
  };
</script>

<span class={["badge", state]}>{labels[state]}</span>

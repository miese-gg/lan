<script lang="ts">
  import type { Players } from "../api/hub";

  /** Numbers that are not entered yet are missing. */
  let { players = $bindable() }: { players: Partial<Players> } = $props();

  const reversed = $derived(players.min !== undefined && players.max !== undefined && players.min > players.max);
</script>

<div role="group" aria-label="Players">
  <span>Players <span class="quiet">how many can play together</span></span>
  <div>
    <label>from <input type="number" min="1" max="999" required bind:value={() => players.min, (min) => (players = { ...players, min: min ?? undefined })} /></label>
    <label>
      to
      <input
        type="number"
        min="1"
        max="999"
        required
        bind:value={() => players.max, (max) => (players = { ...players, max: max ?? undefined })}
        {@attach (field: HTMLInputElement) => field.setCustomValidity(reversed ? "This must not be lower than the first number." : "")}
      />
    </label>
  </div>
</div>

<style>
  div > div {
    display: flex;
    gap: 16px;
  }
  label {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  div input {
    width: 90px;
    padding-right: 8px;
  }
</style>

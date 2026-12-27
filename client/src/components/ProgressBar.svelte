<script lang="ts">
  import { percent } from "../format";
  import type { Transfer } from "../library.svelte";

  let { transfer }: { transfer: Transfer } = $props();
  const value = $derived(percent(transfer.received, transfer.size));
</script>

<div role="progressbar" aria-label={`Downloading ${transfer.title}`} aria-valuemin="0" aria-valuemax="100" aria-valuenow={value}>
  <i style:width={`${value}%`}></i>
</div>

<style>
  div {
    width: 100%;
    height: 8px;
    background: var(--edge);
  }
  i {
    display: block;
    height: 100%;
    background: repeating-linear-gradient(90deg, var(--cyan) 0 8px, transparent 8px 10px);
  }
</style>

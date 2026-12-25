<script lang="ts">
  import { formatSize, percent } from "../format";
  import type { Transfer } from "../library.svelte";

  let { transfer }: { transfer: Transfer } = $props();
  const value = $derived(percent(transfer.received, transfer.size));
</script>

<div class="progress">
  <div class="numbers">
    <span>{formatSize(transfer.received)} of {formatSize(transfer.size)}</span><span>{value}%</span>
  </div>
  <div class="bar" role="progressbar" aria-label={`Downloading ${transfer.title}`} aria-valuemin="0" aria-valuemax="100" aria-valuenow={value}>
    <i style:width={`${value}%`}></i>
  </div>
</div>

<style>
  .progress {
    width: 100%;
  }
  .numbers {
    display: flex;
    justify-content: space-between;
    margin-bottom: 4px;
    color: var(--cyan);
    font-size: var(--small);
  }
  .bar {
    height: 10px;
    padding: 1px;
    border: 1px solid var(--amber-dim);
  }
  i {
    display: block;
    height: 100%;
    background: repeating-linear-gradient(90deg, var(--amber) 0 7px, transparent 7px 9px);
  }
</style>

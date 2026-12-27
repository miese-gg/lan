<script lang="ts">
  /** `busy` is for work whose end nobody can foresee; the bar then moves instead of growing. */
  let { label, value, busy = false }: { label: string; value: number; busy?: boolean } = $props();
</script>

<div role="progressbar" aria-label={label} aria-valuemin="0" aria-valuemax="100" aria-valuenow={busy ? undefined : value}>
  <i class={{ busy }} style:width={`${value}%`}></i>
</div>

<style>
  div {
    width: 100%;
    height: 10px;
    border: 1px solid var(--cyan);
    padding: 1px;
  }
  i {
    display: block;
    height: 100%;
    background: repeating-linear-gradient(90deg, var(--cyan) 0 8px, transparent 8px 10px);
  }
  .busy {
    animation: move 0.5s linear infinite;
  }
  @keyframes move {
    to {
      background-position-x: 10px;
    }
  }
</style>

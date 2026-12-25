<script lang="ts">
  import Clock from "./Clock.svelte";

  let { hubOnline }: { hubOnline: boolean } = $props();
</script>

<header>
  <span class="brand"><span aria-hidden="true">▓</span> miese.gg</span>
  <span class="extra">lan client</span>
  <span class="sample">sample data</span>
  <span class={["hub", { offline: !hubOnline }]}>
    <i aria-hidden="true"></i>{hubOnline ? "hub connected" : "hub offline"}
  </span>
  <span class="extra"><Clock /></span>
</header>

<style>
  header {
    display: flex;
    align-items: center;
    gap: 18px;
    padding: 7px 12px;
    background: var(--amber);
    color: var(--on-amber);
    font-size: var(--small);
    letter-spacing: 0.1em;
    text-transform: uppercase;
    white-space: nowrap;
  }
  .brand {
    font-weight: 800;
    letter-spacing: 0.18em;
  }
  .sample {
    padding: 0 7px;
    background: var(--on-amber);
    color: var(--amber-soft);
  }
  .hub {
    margin-left: auto;
  }
  i {
    display: inline-block;
    width: 8px;
    height: 8px;
    margin-right: 7px;
    background: #005c2e;
  }
  .offline i {
    background: transparent;
    border: 2px solid #8a0000;
  }
  @media (max-width: 720px) {
    header {
      gap: 9px;
    }
    .extra {
      display: none;
    }
  }
</style>

<script lang="ts">
  import type { About } from "../desktop";

  let { about }: { about: About } = $props();
</script>

<footer class="quiet">
  {#await about.version() then version}<span>Version {version}</span>{:catch}<span>Unknown version</span>{/await}
  <button class="open" title="Open github.com/miese-gg/lan in your browser" onclick={() => void about.openSource().catch(() => {})}>GitHub</button>
</footer>

<style>
  footer {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 14px;
  }
  button {
    color: var(--amber-soft);
  }
</style>

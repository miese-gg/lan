<script lang="ts">
  import Logo from "./Logo.svelte";

  let { online, address }: { online: boolean; address: string } = $props();
</script>

<header>
  <span class="logo"><Logo small /></span>
  <b>miese.gg</b>
  <span class={["hub", { online }]} title={address}><i aria-hidden="true"></i>{online ? "hub online" : "hub offline"}</span>
</header>

<style>
  header {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 36px;
    padding-left: 12px;
    background: repeating-linear-gradient(rgb(27 14 0 / 10%) 0 1px, transparent 1px 3px), var(--amber);
    color: var(--on-amber);
    font-size: var(--small);
    letter-spacing: 0.12em;
    text-transform: uppercase;
    white-space: nowrap;
    user-select: none;
  }
  .logo {
    height: 17px;
  }
  .hub {
    margin-left: auto;
    padding-right: 14px;
  }
  i {
    display: inline-block;
    width: 9px;
    height: 9px;
    margin-right: 7px;
    border: 2px solid currentColor;
  }
  .online i {
    background: currentColor;
  }
</style>

<script lang="ts">
  import { isTauri } from "@tauri-apps/api/core";
  import { getCurrentWindow } from "@tauri-apps/api/window";
  import Logo from "./Logo.svelte";

  /** Without an address there is no hub yet. */
  let { online = false, address }: { online?: boolean; address?: string } = $props();
</script>

<!-- This is the app window's own title bar. In a browser it is only decoration. -->
<header data-tauri-drag-region>
  <span class="logo"><Logo small /></span>
  <b>miese.gg</b>
  {#if address}
    <span class={["hub", { online }]} title={address} data-tauri-drag-region><i aria-hidden="true"></i>{online ? "hub online" : "hub offline"}</span>
  {/if}
  {#if isTauri()}
    <div class="window">
      <button aria-label="Minimize" onclick={() => getCurrentWindow().minimize()}><svg viewBox="0 0 10 10"><path d="M0 5h10" /></svg></button>
      <button aria-label="Maximize or restore" onclick={() => getCurrentWindow().toggleMaximize()}><svg viewBox="0 0 10 10"><path d="M.5.5h9v9h-9z" /></svg></button>
      <button aria-label="Close" onclick={() => getCurrentWindow().close()}><svg viewBox="0 0 10 10"><path d="M0 0l10 10M10 0L0 10" /></svg></button>
    </div>
  {/if}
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
  /* Clicks reach the bar behind them, so that the window can be dragged there too. */
  .logo,
  b,
  i {
    pointer-events: none;
  }
  .window {
    display: flex;
    align-self: stretch;
  }
  .window button {
    width: 44px;
    padding: 0;
    border: 0;
    background: none;
  }
  .window button:hover {
    background: var(--on-amber);
    color: var(--amber);
  }
  .window button:focus-visible {
    outline-color: var(--on-amber);
    outline-offset: -4px;
  }
  .window svg {
    width: 10px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.2;
  }
  .hub,
  .window:nth-child(3) {
    margin-left: auto;
  }
  .hub {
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

<script lang="ts">
  import "./theme.css";
  import HubPanel from "./components/HubPanel.svelte";
  import Sidebar from "./components/Sidebar.svelte";
  import StatusBar from "./components/StatusBar.svelte";
  import TitleBar from "./components/TitleBar.svelte";
  import type { FrameData, View } from "./frame";
  import { sampleFrame } from "./sample/frame";

  let { data = sampleFrame }: { data?: FrameData } = $props();
  let view = $state<View>("library");

  const pages: Record<View, { title: string; note: string }> = {
    library: { title: "Game library", note: "The game list follows in the next step." },
    downloads: { title: "Downloads", note: "The download list follows in the next step." },
  };
</script>

<div class="scanlines" aria-hidden="true"></div>
<div class="app">
  <TitleBar hubOnline={data.hub.online} />
  <div class="workspace">
    <Sidebar
      user={data.user}
      installed={data.installed}
      activeDownloads={data.activeDownloads}
      {view}
      onnavigate={(next) => (view = next)}
    />
    <main>
      <h1>{pages[view].title}</h1>
      <p class="placeholder">{pages[view].note}</p>
    </main>
    <HubPanel hub={data.hub} />
  </div>
  <StatusBar {data} />
</div>

<style>
  .scanlines {
    position: fixed;
    inset: 0;
    z-index: 20;
    background: repeating-linear-gradient(to bottom, transparent 0 2px, rgb(0 0 0 / 19%) 2px 3px);
    opacity: 0.55;
    pointer-events: none;
  }
  .app {
    display: grid;
    grid-template-rows: auto minmax(0, 1fr) auto;
    width: min(1500px, 100% - 36px);
    height: calc(100vh - 36px);
    min-height: 480px;
    margin: 18px auto;
    overflow: hidden;
    border: 3px double var(--amber);
    background: var(--screen);
    box-shadow:
      0 0 70px rgb(255 176 0 / 10%),
      10px 10px 0 rgb(0 0 0 / 45%);
  }
  .workspace {
    display: grid;
    grid-template-columns: 215px minmax(0, 1fr) 255px;
    min-height: 0;
  }
  main {
    min-width: 0;
    min-height: 0;
    padding: 22px 24px 28px;
    overflow: auto;
  }
  h1 {
    margin: 0 0 18px;
    padding-bottom: 13px;
    border-bottom: 1px dashed var(--line);
    color: var(--amber);
    font-size: 25px;
    font-weight: 400;
    letter-spacing: 0.12em;
    line-height: 1.1;
    text-shadow: 0 0 18px rgb(255 176 0 / 25%);
    text-transform: uppercase;
  }
  .placeholder {
    padding: 35px;
    border: 1px dashed var(--line);
    color: var(--muted);
    text-align: center;
  }
  @media (max-width: 1150px) {
    .workspace {
      grid-template-columns: 200px minmax(0, 1fr);
    }
  }
  @media (max-width: 720px) {
    .app {
      width: calc(100% - 14px);
      height: calc(100vh - 14px);
      margin: 7px auto;
    }
    .workspace {
      grid-template-columns: 61px minmax(0, 1fr);
    }
    main {
      padding: 17px 13px;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .scanlines {
      display: none;
    }
  }
</style>

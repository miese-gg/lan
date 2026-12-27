<script lang="ts">
  import { isTauri } from "@tauri-apps/api/core";
  import { untrack } from "svelte";
  import DesktopApp from "./DesktopApp.svelte";
  import SampleApp from "./SampleApp.svelte";
  import { desktop, type Desktop } from "./desktop";
  import type { Scenario } from "./sample";
  import "./theme.css";

  interface Props {
    /** The desktop app, or nothing in a browser, which only shows sample data. */
    backend?: Desktop;
    initialScenario?: Scenario;
    speed?: { delay?: number; tick?: number };
  }
  let { backend, initialScenario, speed }: Props = $props();
  const real = untrack(() => backend) ?? (isTauri() ? desktop : undefined);
</script>

{#if real}
  <DesktopApp desktop={real} />
{:else}
  <SampleApp {initialScenario} {speed} />
{/if}

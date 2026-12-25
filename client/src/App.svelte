<script lang="ts">
  import { untrack } from "svelte";
  import Shell from "./Shell.svelte";
  import { createSample, type Scenario } from "./sample";
  import "./theme.css";

  interface Props {
    initialScenario?: Scenario;
    speed?: { delay?: number; tick?: number };
  }
  let { initialScenario = "normal", speed = {} }: Props = $props();

  let scenario = $state(untrack(() => initialScenario));
  let sample = $state.raw(untrack(() => createSample(initialScenario, speed)));

  function choose(next: Scenario) {
    scenario = next;
    sample = createSample(next, speed);
  }
</script>

{#key sample}
  <Shell {...sample} {scenario} onscenario={choose} />
{/key}

import { untrack } from "svelte";

/** Counts how often the hub could be reached again. */
const back = $state({ count: 0 });

export function hubIsBack(): void {
  back.count++;
}

/** Does something every time the hub can be reached again, such as loading what failed before. */
export function whenHubIsBack(work: () => void): void {
  let seen = untrack(() => back.count);
  $effect(() => {
    if (back.count === seen) return;
    seen = back.count;
    untrack(work);
  });
}

import type { Game, Hub } from "./api/hub";
import { whenHubIsBack } from "./reconnect.svelte";

/** The picture of a game once it has been loaded. Until then, or without one, `url` is empty. */
export class ShownPicture {
  url = $state("");

  constructor(hub: () => Hub, game: () => Game | undefined) {
    const hash = $derived(game()?.picture?.sha256);
    let attempt = $state(0);
    let failed = false;
    whenHubIsBack(() => { if (failed) attempt++; });
    $effect(() => {
      void attempt;
      failed = false;
      let current = true;
      this.url = "";
      if (hash) {
        hub()
          .getPicture(hash)
          .then((url) => { if (current) this.url = url; })
          .catch(() => { if (current) failed = true; }); // The initials stay.
      }
      return () => (current = false);
    });
  }
}

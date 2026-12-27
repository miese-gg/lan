import type { Game, Hub } from "./api/hub";

/** The picture of a game once it has been loaded. Until then, or without one, `url` is empty. */
export class ShownPicture {
  url = $state("");

  constructor(hub: () => Hub, game: () => Game | undefined) {
    const hash = $derived(game()?.picture?.sha256);
    $effect(() => {
      let current = true;
      this.url = "";
      if (hash) {
        hub()
          .getPicture(hash)
          .then((url) => { if (current) this.url = url; })
          .catch(() => {}); // The initials stay.
      }
      return () => (current = false);
    });
  }
}

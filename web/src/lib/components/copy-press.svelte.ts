import { announce } from '#lib/announcer.svelte.js';
import { COPIED_VALUE } from '#lib/copy/deck.js';

const COPIED_MS = 2_000;

/**
 * The press behind a copy control. `copied` stays true for two seconds
 * after a copy, and the copy is announced. Call it while a component
 * initializes: it owns an effect.
 */
export function createCopyPress() {
  // Each copy stamps a new press, so a second copy within two seconds
  // restarts the timer rather than inheriting the first one's.
  let press = $state(0);

  $effect(() => {
    if (press === 0) return;
    const timer = setTimeout(() => (press = 0), COPIED_MS);
    return () => clearTimeout(timer);
  });

  return {
    get copied(): boolean {
      return press > 0;
    },
    /** Where the browser refuses the clipboard, `select` runs instead, so the reader can copy by hand. */
    async copy(text: string, select: () => void): Promise<void> {
      try {
        await navigator.clipboard.writeText(text);
      } catch {
        select();
        return;
      }
      press += 1;
      announce(COPIED_VALUE, 'polite');
    }
  };
}

/**
 * The theme a member chooses in the header: the cookie that carries it
 * to the server, the `data-theme` stamp on `<html>`, and the
 * `theme-color` meta. The server stamps the first page from the
 * cookie, and a page with no cookie carries the system stamp, which
 * follows the device's light or dark preference.
 */
import { MediaQuery } from 'svelte/reactivity';

const THEME_COOKIE = '__Host-dubplate_theme';

// The stamp a page without a theme cookie carries: the composed
// "dubplate-system" name resolves through the device's preference,
// since neither cookie palette applies.
const SYSTEM_STAMP = 'dubplate-system';
const NIGHT_STAMP = 'dubplate-label-night';

/** The header's theme toggle: whether the night palette shows, and the choice that changes it. */
export interface ThemeToggle {
  /** True while the page shows the night palette, the device's preference included under the system stamp. */
  readonly night: boolean;
  /** Writes the cookie, restamps `<html>`, and updates the `theme-color` meta. */
  choose(night: boolean): void;
}

/**
 * Leaves exactly one `theme-color` meta, without `media`, at the
 * computed `--color-neutral`: the shape the server stamps when a theme
 * cookie is present, since a chosen palette no longer follows the
 * device. A document with none (a branding neutral that is not a
 * `#rgb` or `#rrggbb` value) is left with none.
 */
function restampThemeColorMeta(): void {
  const metas = document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]');
  if (metas.length === 0) return;
  const neutral = getComputedStyle(document.documentElement).getPropertyValue('--color-neutral').trim();
  metas.forEach((meta, i) => {
    if (i === 0) {
      meta.removeAttribute('media');
      meta.content = neutral;
    } else {
      meta.remove();
    }
  });
}

/** Call during a component's initialization: the preference query subscribes for as long as it reads. */
export function createThemeToggle(): ThemeToggle {
  const prefersDark = new MediaQuery('(prefers-color-scheme: dark)');
  let stamp = $state(document.documentElement.dataset.theme);

  return {
    get night() {
      return stamp === NIGHT_STAMP || (stamp === SYSTEM_STAMP && prefersDark.current);
    },
    choose(night) {
      const palette = night ? 'label-night' : 'label';
      document.cookie = `${THEME_COOKIE}=${palette}; Path=/; Secure; SameSite=Lax; Max-Age=31536000`;
      stamp = `dubplate-${palette}`;
      document.documentElement.dataset.theme = stamp;
      restampThemeColorMeta();
    }
  };
}

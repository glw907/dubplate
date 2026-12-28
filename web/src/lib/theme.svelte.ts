/**
 * The theme a member chooses in the header: the cookie that carries it
 * to the server, the `data-theme` stamp on `<html>`, and the
 * `theme-color` metas. The server stamps the first page from the
 * cookie. A page with no cookie carries the server's default palette.
 */
import { MediaQuery } from 'svelte/reactivity';

const THEME_COOKIE = '__Host-dubplate_theme';

/** A choice, by the name the cookie holds for it. `system` follows the device's light or dark preference. */
export type Palette = 'label' | 'label-night' | 'system';

const stampOf = (palette: Palette): string => `dubplate-${palette}`;

/** The theme on the page, and the choice that changes it. */
export interface Theme {
  /** The choice in force, read from the page's stamp, so a member who never chose sees the server's default. */
  readonly palette: Palette;
  /** True while the page shows the night palette, the device's preference included under `system`. */
  readonly night: boolean;
  /** Writes the cookie, restamps `<html>`, and updates the `theme-color` metas. */
  choose(palette: Palette): void;
}

const neutralOf = (element: Element): string => getComputedStyle(element).getPropertyValue('--color-neutral').trim();

/** The `--color-neutral` a palette declares, whichever one the page wears. */
function paletteNeutral(palette: Palette): string {
  const probe = document.createElement('div');
  probe.hidden = true;
  probe.dataset.theme = stampOf(palette);
  document.body.append(probe);
  const neutral = neutralOf(probe);
  probe.remove();
  return neutral;
}

function themeColorMeta(content: string, scheme?: 'light' | 'dark'): HTMLMetaElement {
  const meta = document.createElement('meta');
  meta.name = 'theme-color';
  if (scheme) meta.media = `(prefers-color-scheme: ${scheme})`;
  meta.content = content;
  return meta;
}

/**
 * Leaves the `theme-color` metas a first visit under `palette` gets
 * from the server: one without `media` for a chosen palette, and a
 * light and dark pair for `system`. A branding neutral is declared on
 * `:root` alone and holds in both schemes, so where the page's neutral
 * isn't the palette's, `system` gets one too. A document with none (a
 * branding neutral that is not a `#rgb` or `#rrggbb` value) is left
 * with none.
 */
function restampThemeColorMetas(palette: Palette): void {
  const [first, ...rest] = document.querySelectorAll('meta[name="theme-color"]');
  if (!first) return;
  const neutral = neutralOf(document.documentElement);
  const follows = palette === 'system' && neutral === paletteNeutral('system');
  first.replaceWith(
    ...(follows
      ? [themeColorMeta(paletteNeutral('label'), 'light'), themeColorMeta(paletteNeutral('label-night'), 'dark')]
      : [themeColorMeta(neutral)])
  );
  for (const meta of rest) meta.remove();
}

/** Call during a component's initialization: the preference query subscribes for as long as it reads. */
export function createTheme(): Theme {
  const prefersDark = new MediaQuery('(prefers-color-scheme: dark)');
  const stamp = document.documentElement.dataset.theme;
  let current = $state<Palette>((['label', 'label-night'] as const).find((palette) => stamp === stampOf(palette)) ?? 'system');

  return {
    get palette() {
      return current;
    },
    get night() {
      return current === 'label-night' || (current === 'system' && prefersDark.current);
    },
    choose(palette) {
      // `system` is written, never cleared: a page with no cookie takes `DUBPLATE_THEME_PALETTE`, which may be another.
      document.cookie = `${THEME_COOKIE}=${palette}; Path=/; Secure; SameSite=Lax; Max-Age=31536000`;
      current = palette;
      document.documentElement.dataset.theme = stampOf(palette);
      restampThemeColorMetas(palette);
    }
  };
}

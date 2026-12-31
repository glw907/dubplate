<!--
@component
The signed-in header (visual identity spec, "Themes"): a neutral bar, a stock
daisyUI `navbar`. It carries the mark and wordmark as a link to the upload
page, every member's landing, then the three pages a member works in, the
theme menu, and the member's name. From the `bar` breakpoint (60rem) that is
one row. Below it the three pages take a second row, in the same place in the
Tab order. The name opens a list of links: the member's app passwords, the
page that reports a problem, the admin pages under a title for an admin, and
Sign out. For an admin the server
counts what waits for, "Waiting on you" leads the list with the count beside
it, and the name carries the count too. At 0 both counts go and the link stays.

The current page's place stands on black over a red line, and so does the
name when the page is one of its menu's. The setup pages count as the admin's,
though the menu does not list them. In the menu, `aria-current` marks the page
and daisyUI paints it.

`get_me` says who the reader is (`#lib/api/me.svelte.ts`), and each page's
header asks it again. Until it answers, and when it can't, the button says
"Account" and the menu holds no admin page. The links only lead: the server
gates each admin page and its data. A name can run to 200 bytes, so it is cut
on screen, while the button's accessible name keeps all of it.

Every foreground on the bar reads `--color-neutral-content`, since
`base-content` measures 1.00:1 on the `label` bar. The wordmark stops at the
20px (`text-xl`) step, because the identity spec never sets Alfa Slab One
below h2 size, and the mark steps down to 24px below `xs` (480px).
The header and `main` share one measure and gutter, so their edges line up,
until the bar is one row: that row needs more than a page's 40rem, so it
takes 60rem, centered over the page. The theme menu's button shows the theme
on the page, and `#lib/theme.svelte.ts` carries out the choice.

Sign-out leaves for the login page's signed-out state only when the
server answers 2xx with `signed_out`. Any other answer leaves the
member here, still signed in, and announces why through the layout's
live region.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import Icon from './Icon.svelte';
  import Mark from './Mark.svelte';
  import PopoverMenu from './PopoverMenu.svelte';
  import { endSession, me, readMe } from '#lib/api/me.svelte.js';
  import { announceFeedback, failureFeedback } from '#lib/feedback.js';
  import { createTheme, type Palette } from '#lib/theme.svelte.js';
  import { SIGN_OUT_CONTROL } from '#lib/copy/deck.js';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';

  interface Place {
    href: string;
    label: string;
  }

  const PLACES: Place[] = [
    { href: resolve('upload'), label: MEMBER_STATE.nav_add },
    { href: resolve('albums'), label: MEMBER_STATE.nav_albums },
    { href: resolve('playlists'), label: MEMBER_STATE.nav_playlists }
  ];

  const WAITING_ON_YOU: Place = { href: resolve('waiting'), label: MEMBER_STATE.nav_waiting };
  const APP_PASSWORDS: Place = { href: resolve('app-passwords'), label: MEMBER_STATE.nav_apps };
  const REPORT: Place = { href: resolve('report'), label: MEMBER_STATE.nav_report };

  const ADMIN_PLACES: Place[] = [
    { href: resolve('members'), label: MEMBER_STATE.nav_members },
    { href: resolve('server-settings'), label: MEMBER_STATE.nav_settings },
    { href: resolve('covers-and-photos'), label: MEMBER_STATE.nav_art },
    { href: resolve('listening-volume'), label: MEMBER_STATE.nav_volume },
    { href: resolve('app-passwords/admin'), label: MEMBER_STATE.nav_all_apps }
  ];

  const THEMES: { palette: Palette; label: string }[] = [
    { palette: 'label', label: MEMBER_STATE.theme_light },
    { palette: 'label-night', label: MEMBER_STATE.theme_dark },
    { palette: 'system', label: MEMBER_STATE.theme_device }
  ];

  const theme = createTheme();

  const isCurrent = (href: string): boolean => page.url.pathname === href;
  const seesWaiting = $derived(me.admin && me.decides);
  const inNameMenu = $derived(
    isCurrent(APP_PASSWORDS.href) ||
      isCurrent(REPORT.href) ||
      (seesWaiting && isCurrent(WAITING_ON_YOU.href)) ||
      (me.admin && [resolve('set-up'), ...ADMIN_PLACES.map(({ href }) => href)].some(isCurrent))
  );
  const count = $derived(seesWaiting && me.waiting > 0 ? me.waiting.toLocaleString('en-US') : '');

  onMount(readMe);

  // The in-flight guard is a plain flag rather than `disabled`, which
  // would drop the focused control's focus to <body> mid-request.
  let signingOut = false;

  async function signOut(): Promise<void> {
    if (signingOut) return;
    signingOut = true;
    try {
      const result = await endSession();
      if (result.kind === 'ok') {
        await goto(resolve('login'), { state: { signedOut: true } });
        return;
      }
      announceFeedback(failureFeedback(result));
    } finally {
      signingOut = false;
    }
  }
</script>

{#snippet menuPlace({ href, label }: Place, mark = '')}
  <li role="listitem">
    <a {href} aria-current={isCurrent(href) ? 'page' : undefined}>
      {label}{#if mark !== ''}{' '}<span class="badge badge-sm nav-count ms-auto">{mark}</span>{/if}
    </a>
  </li>
{/snippet}

<header class="site-header bg-neutral text-neutral-content">
  <div class="navbar content-measure flex-wrap gap-x-2 py-0 bar:flex-nowrap bar:gap-x-7 bar:[--content-measure:60rem]">
    <div class="navbar-start h-16 w-auto shrink-0">
      <a href={resolve('upload')} class="flex min-h-11 items-center gap-1 text-neutral-content xs:gap-2">
        <Mark size={32} class="size-6 xs:size-8" />
        <span class="display text-xl xs:text-2xl">dubplate</span>
      </a>
    </div>
    <nav aria-label={MEMBER_STATE.nav_label} class="order-last basis-full bar:order-none bar:shrink-0 bar:basis-auto">
      <ul class="place-bar">
        {#each PLACES as { href, label } (href)}
          <li><a {href} class="nav-place" aria-current={isCurrent(href) ? 'page' : undefined}>{label}</a></li>
        {/each}
      </ul>
    </nav>
    <!-- A zero basis, so a long name is cut short where its full width would wrap the row. -->
    <div class="navbar-end w-auto min-w-0 flex-1 xs:gap-2">
      <PopoverMenu id="theme-menu" kind="choices" label={MEMBER_STATE.nav_theme} panelClass="supports-[position-area:bottom]:mt-4">
        {#snippet trigger()}<Icon name={theme.night ? 'moon' : 'sun'} />{/snippet}
        {#snippet items(close)}
          {#each THEMES as { palette, label } (palette)}
            <li role="none">
              <button
                type="button"
                role="menuitemradio"
                tabindex="-1"
                aria-checked={theme.palette === palette}
                onclick={() => {
                  theme.choose(palette);
                  close();
                }}
              >
                {label}
                {#if theme.palette === palette}<span class="ms-auto"><Icon name="check" size={20} /></span>{/if}
              </button>
            </li>
          {/each}
        {/snippet}
      </PopoverMenu>
      <!-- The name's padding hangs past the content's edge, so its text and its panel both end there. -->
      <nav aria-label={MEMBER_STATE.nav_account} class="-me-3 flex min-w-0">
        <PopoverMenu id="name-menu" kind="links" current={inNameMenu} triggerClass="nav-place group max-w-64 min-w-0 gap-1.5" panelClass="supports-[position-area:bottom]:me-3 supports-[position-area:bottom]:mt-1.5">
          {#snippet trigger()}
            <span class="truncate">{me.name || MEMBER_STATE.nav_account}</span>
            {#if count !== ''}
              <span class="badge badge-sm nav-count" aria-hidden="true">{count}</span>
              <span class="sr-only">{MEMBER_STATE.nav_name_count(me.waiting)}</span>
            {/if}
            <span class="shrink-0 group-has-[+:popover-open]:hidden"><Icon name="caret-down" size={16} /></span>
            <span class="hidden shrink-0 group-has-[+:popover-open]:inline"><Icon name="caret-up" size={16} /></span>
          {/snippet}
          {#snippet items()}
            {#if seesWaiting}
              <li role="listitem" class="menu-title">{MEMBER_STATE.nav_music}</li>
              {@render menuPlace(WAITING_ON_YOU, count)}
              <li role="listitem" class="menu-title">{MEMBER_STATE.nav_own_settings}</li>
            {/if}
            {@render menuPlace(APP_PASSWORDS)}
            {@render menuPlace(REPORT)}
            {#if me.admin}
              <li role="listitem" class="menu-title">{MEMBER_STATE.nav_run}</li>
              {#each ADMIN_PLACES as place (place.href)}{@render menuPlace(place)}{/each}
            {/if}
            <li role="listitem" class="mt-1 border-t border-base-300 pt-1">
              <!-- The menu stays up until the answer: closed, a refused sign-out would look done. -->
              <button type="button" onclick={signOut}>{SIGN_OUT_CONTROL}</button>
            </li>
          {/snippet}
        </PopoverMenu>
      </nav>
    </div>
  </div>
</header>

<!--
@component
The signed-in header (visual identity spec, "Themes"; the member-state
mockup's `COMPOSITION.md`, "The header"): a neutral bar whose first row, a
stock DaisyUI `navbar` at a pinned height, carries the mark and wordmark as
a link to the upload page, every member's landing, then sign-out and the
theme menu. From `sm` (640px) a second row lists the member's four pages,
and an admin's row ends in Admin, a menu of the admin pages. Below `sm` the
labels don't fit beside each other, so every destination and sign-out move
into one Menu. The two navigations share a landmark name because only one
shows at a time.

The current page carries the 4px primary bar: under its place in the row,
at the start of its item in a menu, and under Admin on any admin page, the
setup pages the menu does not list included.

`get_me` says whether the reader is an admin (`#lib/api/me.svelte.ts`), and
each page's header asks it again. Until it answers, and when it can't, the
header shows the member's pages alone. The links only lead: the server gates
each admin page and its data.

Every foreground on the bar reads `--color-neutral-content`, since
`base-content` measures 1.00:1 on the `label` bar. The wordmark stops at the
20px (`text-xl`) step, because the identity spec never sets Alfa Slab One
below h2 size, and the mark steps down to 24px below `xs` (480px).
`--content-gutter` stays put: the header and `main` share it, so their edges
line up. The theme menu's button shows the theme on the page, and
`#lib/theme.svelte.ts` carries out the choice.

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
  import Menu from './Menu.svelte';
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
    { href: resolve('playlists'), label: MEMBER_STATE.nav_playlists },
    { href: resolve('app-passwords'), label: MEMBER_STATE.nav_apps }
  ];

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
  const onAdminPage = $derived(isCurrent(resolve('set-up')) || ADMIN_PLACES.some((place) => isCurrent(place.href)));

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

{#snippet menuPlaces(places: Place[])}
  {#each places as { href, label } (href)}
    <li role="listitem">
      <!-- The current item gives up 4px of padding to its bar, so every label keeps one edge. -->
      <a
        {href}
        class="aria-[current=page]:rounded-s-none aria-[current=page]:border-s-4 aria-[current=page]:border-primary aria-[current=page]:ps-2 aria-[current=page]:bg-primary/10 aria-[current=page]:bg-none aria-[current=page]:font-semibold aria-[current=page]:text-base-content aria-[current=page]:shadow-none"
        aria-current={isCurrent(href) ? 'page' : undefined}>{label}</a
      >
    </li>
  {/each}
{/snippet}

<header class="site-header bg-neutral text-neutral-content">
  <div class="navbar content-measure relative h-16 gap-2">
    <div class="navbar-start w-auto flex-1">
      <a href={resolve('upload')} class="flex min-h-11 shrink-0 items-center gap-1 text-neutral-content xs:gap-2">
        <Mark size={32} class="size-6 xs:size-8" />
        <span class="display text-xl xs:text-2xl">dubplate</span>
      </a>
    </div>
    <div class="navbar-end ms-auto w-auto gap-1 xs:gap-2">
      <button type="button" class="btn btn-ghost px-3 max-sm:hidden" onclick={signOut}>{SIGN_OUT_CONTROL}</button>
      <nav aria-label={MEMBER_STATE.nav_label} class="sm:hidden">
        <!-- The panel hangs from the bar rather than the button, so it has the bar's whole width to fit in. -->
        <Menu
          id="site-menu"
          class="static"
          triggerClass="btn btn-ghost gap-2 px-3 text-neutral-content"
          panelClass="end-0 top-full mt-1.5 w-64 p-1.5"
        >
          {#snippet trigger()}<Icon name="list" size={20} />{MEMBER_STATE.nav_menu}{/snippet}
          {#snippet items()}
            {@render menuPlaces(PLACES)}
            {#if me.admin}
              <li role="listitem" class="menu-title">{MEMBER_STATE.nav_admin}</li>
              {@render menuPlaces(ADMIN_PLACES)}
            {/if}
            <li role="listitem" class="mt-1 border-t border-base-300 pt-1">
              <!-- The menu stays up until the answer: closed, a refused sign-out would look done. -->
              <button type="button" onclick={signOut}>{SIGN_OUT_CONTROL}</button>
            </li>
          {/snippet}
        </Menu>
      </nav>
      <!-- The margin puts the panel's top edge level with the Menu panel's beside it. -->
      <PopoverMenu id="theme-menu" kind="choices" label={MEMBER_STATE.nav_theme} panelClass="mt-4 p-1.5">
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
    </div>
  </div>
  <nav aria-label={MEMBER_STATE.nav_label} class="content-measure max-sm:hidden">
    <ul class="place-bar">
      {#each PLACES as { href, label } (href)}
        <li><a {href} class="nav-place" aria-current={isCurrent(href) ? 'page' : undefined}>{label}</a></li>
      {/each}
      {#if me.admin}
        <li class="ms-auto flex">
          <Menu
            id="admin-menu"
            current={onAdminPage}
            triggerClass="nav-place group gap-1.5"
            panelClass="top-full mt-1.5 p-1.5"
          >
            {#snippet trigger()}
              {MEMBER_STATE.nav_admin}
              <span class="group-aria-expanded:hidden"><Icon name="caret-down" size={16} /></span>
              <span class="hidden group-aria-expanded:inline"><Icon name="caret-up" size={16} /></span>
            {/snippet}
            {#snippet items()}{@render menuPlaces(ADMIN_PLACES)}{/snippet}
          </Menu>
        </li>
      {/if}
    </ul>
  </nav>
</header>

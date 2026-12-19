<!--
@component
The signed-in header (visual identity spec, "Themes"): a neutral bar,
a stock DaisyUI `navbar` at a pinned height, carrying the mark and
wordmark as a link to the upload page, every member's landing, and the
link to every member's app passwords, inside the `nav` landmark, then
the sign-out control and the theme toggle. Every header
foreground reads `--color-neutral-content`, since `base-content` measures 1.00:1 on the
`label` bar. The toggle is a stock DaisyUI `swap`, driven only by its
hidden checkbox, and `#lib/theme.svelte.ts` carries out the choice.

Below the `xs` breakpoint (480px) every gap steps down. Below `sm`
(640px) the wordmark is read but not painted, so the app passwords link
fits beside the mark: the identity spec kept the phone wordmark only
until navigation arrived. The
wordmark stops at the 20px (`text-xl`) step, because the identity spec
never sets Alfa Slab One below h2 size. The mark steps down to 24px,
the bottom of the 21-55px band whose asset `size={32}` selects.
`--content-gutter` stays put: the header and `main` share it, and
the header's edges stay in line with the page below.

An admin also sees the listening volume link. No answer the app reads
on every page says who is an admin, so the header goes by a hint this
browser keeps. Any admin document the server served sets it, since the
server answers a non-admin there with a page that loads no app, and so
does an admin read that goes through ({@link noteAdmin}); a `forbidden`
answer there or a sign-out clears it. The hint only shows a link; the
server gates the page and its data. With the third control the admin's
bar keeps every gap and padding at its narrow step so the wordmark still
fits from `sm`. Below `sm` no row holds three text controls at the
pinned height, so the link shows from `sm` only; the admin list links
to the volume view at every width.

Sign-out leaves for the login page's signed-out state only when the
server answers 2xx with `signed_out`. Any other answer leaves the
member here, still signed in, and announces why through the layout's
live region.
-->
<script lang="ts" module>
  import { resolve } from '$app/paths';

  const ADMIN_HINT_KEY = 'dubplate-admin';

  /** The documents the server answers only behind its admin gate. */
  const ADMIN_DOCUMENTS: string[] = [
    resolve('members'),
    resolve('server-settings'),
    resolve('covers-and-photos'),
    resolve('set-up'),
    resolve('listening-volume'),
    resolve('app-passwords/admin')
  ];

  /**
   * Whether the server answered this browser's document load with an
   * admin document. The server answers a non-admin there with its own
   * not-found page, which loads no app, so an app that booted on one of
   * these paths was served to an admin.
   */
  function servedAsAdmin(): boolean {
    try {
      const entry = globalThis.performance?.getEntriesByType('navigation')[0];
      return entry !== undefined && ADMIN_DOCUMENTS.includes(new URL(entry.name).pathname);
    } catch {
      return false;
    }
  }

  function readAdminHint(): boolean {
    try {
      return globalThis.localStorage?.getItem(ADMIN_HINT_KEY) === '1';
    } catch {
      return false;
    }
  }

  let adminHint = $state(readAdminHint());

  /**
   * Records whether this browser's member is an admin, as an admin page
   * learned it from the server, so the header shows or drops the
   * listening volume link on every page from now on.
   */
  export function noteAdmin(admin: boolean): void {
    adminHint = admin;
    try {
      if (admin) globalThis.localStorage?.setItem(ADMIN_HINT_KEY, '1');
      else globalThis.localStorage?.removeItem(ADMIN_HINT_KEY);
    } catch {
      // A browser that refuses storage keeps the hint for this page only.
    }
  }

  if (servedAsAdmin()) noteAdmin(true);
</script>

<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import Icon from './Icon.svelte';
  import Mark from './Mark.svelte';
  import { signOut as endSession } from '#lib/api/auth.js';
  import { announceFeedback, failureFeedback } from '#lib/feedback.js';
  import { createThemeToggle } from '#lib/theme.svelte.js';
  import { SIGN_OUT_CONTROL, THEME_TOGGLE_LABEL } from '#lib/copy/deck.js';
  import { APP_PASSWORDS_TITLE, LISTENING_VOLUME_TITLE } from '#lib/copy/playback.js';

  const theme = createThemeToggle();

  // The in-flight guard is a plain flag rather than `disabled`, which
  // would drop the focused control's focus to <body> mid-request.
  let signingOut = false;

  async function signOut(): Promise<void> {
    if (signingOut) return;
    signingOut = true;
    try {
      const result = await endSession();
      if (result.kind === 'ok') {
        noteAdmin(false);
        await goto(resolve('login'), { state: { signedOut: true } });
        return;
      }
      announceFeedback(failureFeedback(result));
    } finally {
      signingOut = false;
    }
  }
</script>

<header class="site-header bg-neutral text-neutral-content">
  <div class={['navbar content-measure h-16', adminHint ? 'gap-1' : 'gap-2 xs:gap-4']}>
    <nav class={['navbar-start w-auto flex-1', adminHint ? 'gap-1' : 'gap-1 xs:gap-4']}>
      <a href={resolve('upload')} class="flex min-h-11 shrink-0 items-center gap-1 text-neutral-content xs:gap-2">
        <Mark size={32} class="size-6 xs:size-8" />
        <span class="display sr-only text-xl xs:text-2xl sm:not-sr-only">dubplate</span>
      </a>
      <a
        href={resolve('app-passwords')}
        class={['btn btn-ghost px-2 text-neutral-content', !adminHint && 'xs:px-4']}
        aria-current={page.url.pathname === resolve('app-passwords') ? 'page' : undefined}>{APP_PASSWORDS_TITLE}</a
      >
      {#if adminHint}
        <a
          href={resolve('listening-volume')}
          class="btn btn-ghost px-2 text-neutral-content max-sm:hidden"
          aria-current={page.url.pathname === resolve('listening-volume') ? 'page' : undefined}>{LISTENING_VOLUME_TITLE}</a
        >
      {/if}
    </nav>
    <div class="navbar-end ms-auto w-auto gap-1 xs:gap-2">
      <button type="button" class={['btn btn-ghost px-2 text-neutral-content', !adminHint && 'xs:px-4']} onclick={signOut}>{SIGN_OUT_CONTROL}</button>
      <label class="swap h-11 w-11">
        <input
          type="checkbox"
          aria-label={THEME_TOGGLE_LABEL}
          checked={theme.night}
          onchange={(event) => theme.choose(event.currentTarget.checked)}
        />
        <span class="swap-off text-neutral-content"><Icon name="sun" /></span>
        <span class="swap-on text-neutral-content"><Icon name="moon" /></span>
      </label>
    </div>
  </div>
</header>

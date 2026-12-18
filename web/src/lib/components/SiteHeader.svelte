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

Sign-out leaves for the login page's signed-out state only when the
server answers 2xx with `signed_out`. Any other answer leaves the
member here, still signed in, and announces why through the layout's
live region.
-->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import Icon from './Icon.svelte';
  import Mark from './Mark.svelte';
  import { signOut as endSession } from '#lib/api/auth.js';
  import { announceFeedback, failureFeedback } from '#lib/feedback.js';
  import { createThemeToggle } from '#lib/theme.svelte.js';
  import { SIGN_OUT_CONTROL, THEME_TOGGLE_LABEL } from '#lib/copy/deck.js';
  import { APP_PASSWORDS_TITLE } from '#lib/copy/playback.js';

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
  <div class="navbar content-measure h-16 gap-2 xs:gap-4">
    <nav class="navbar-start w-auto flex-1 gap-1 xs:gap-4">
      <a href={resolve('upload')} class="flex min-h-11 shrink-0 items-center gap-1 text-neutral-content xs:gap-2">
        <Mark size={32} class="size-6 xs:size-8" />
        <span class="display sr-only text-xl xs:text-2xl sm:not-sr-only">dubplate</span>
      </a>
      <a
        href={resolve('app-passwords')}
        class="btn btn-ghost px-2 text-neutral-content xs:px-4"
        aria-current={page.url.pathname === resolve('app-passwords') ? 'page' : undefined}>{APP_PASSWORDS_TITLE}</a
      >
    </nav>
    <div class="navbar-end w-auto gap-1 xs:gap-2">
      <button type="button" class="btn btn-ghost px-2 text-neutral-content xs:px-4" onclick={signOut}>{SIGN_OUT_CONTROL}</button>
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

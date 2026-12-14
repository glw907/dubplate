/**
 * The setup pages' strings: one page for each picture source that needs
 * an account, "Set up <service>" (the mockup's `COMPOSITION.md`, "Setup
 * pages"), word for word from the uploader mockup's deck
 * (`docs/research/2026-12-09-uploader-mockup/copy.js`). It follows
 * `deck.ts`'s rules, and `deck-coverage.ts` checks every export.
 *
 * A step's text keeps the deck's emphasis as three marks, since no copy
 * string may carry markup: `**bold**` for a label on the service's own
 * screen, `_italic_` for an example, and `[text]` for the step's one link
 * out of dubplate. `#lib/setup/marks.ts` reads them.
 */

/**
 * Each setup page's title and `h1` (deck `su_discogs_title` and
 * `su_spotify_title`), keyed by the `service` value the page's address
 * carries.
 */
export const SETUP_TITLES = {
  discogs: 'Set up Discogs',
  spotify: 'Set up Spotify'
} as const;

/** What dubplate does with each service, then what it takes (deck `su_discogs_purpose` and `su_spotify_purpose`). */
export const SETUP_PURPOSES = {
  discogs: 'dubplate looks up album covers and artist photos on Discogs with a personal token from your Discogs account.',
  spotify:
    'dubplate looks up album covers and artist photos on Spotify by signing in as a Spotify app of your own. Making the app takes a Spotify account with Premium.'
} as const;

/** The back link's text, after a left caret (deck `su_back`), and its landmark's name (the mockup's markup). */
export const SETUP_BACK = 'Covers and photos';
export const SETUP_BACK_NAV = 'Breadcrumb';

/** The steps' heading (deck `su_steps_head_token` and `su_steps_head`), by service. */
export const STEPS_HEADINGS = {
  discogs: 'Get the token',
  spotify: 'Make the app'
} as const;

/** The fields' heading, the save, and the way back (deck `su_connect_head`, `su_save`, and `su_cancel`). */
export const CONNECT_HEADING = 'Connect it';
export const SAVE_AND_CHECK = 'Save and check';
export const SETUP_CANCEL = 'Cancel';

/** The control that clears a saved token (the spec's `as_remove_token`). */
export const REMOVE_TOKEN = 'Remove token';

/**
 * The copy control beside a read-only value, and its text for two
 * seconds after a copy (deck `su_copy` and `su_copied`). Its accessible
 * name adds what it copies.
 */
export const COPY_VALUE = 'Copy';
export const COPIED_VALUE = 'Copied';

/** What the redirect address's field and its copy control name (the mockup's `copyValue` label). */
export const REDIRECT_ADDRESS = 'the redirect address';

/** The sign-in check's alert (deck `su_fresh_head` and `su_fresh_body`). */
export const FRESH_HEAD = 'Sign in again first';
export const FRESH_BODY =
  'To save a token, you need a recent sign-in. Sign in again, and you’ll come back to this page.';

/**
 * Every step, its side notes, and its warnings, keyed by the deck's id
 * (`su_sp_*` for Spotify, `su_dc_*` for Discogs), in the marks the module
 * comment names.
 */
export const SETUP_STEPS = {
  su_sp_1: 'Open the [Spotify developer dashboard] and sign in with your Premium account.',
  su_sp_2: 'Select **Create app**.',
  su_sp_3:
    'In **App name**, enter **dubplate**. In **App description**, enter what it’s for, such as _Album covers and artist photos for our music library_. Leave **Website** empty.',
  su_sp_4: 'In **Redirect URIs**, enter this address, then select **Add**:',
  su_sp_4_note: 'dubplate never uses this address, but Spotify won’t save the app without one.',
  su_sp_5:
    'Select **I understand and agree with Spotify’s Developer Terms of Service and Design Guidelines**, then select **Save**.',
  su_sp_6: 'On the app’s **Basic Information** page, under **Credentials**, copy the **Client ID** and paste it below.',
  su_sp_6_note: 'The page also lists **App scopes**. dubplate needs none of them, so leave them as they are.',
  su_sp_7: 'Reveal the **Client secret**, then copy it and paste it below.',
  su_sp_7_warn: 'The secret shows as dots until you reveal it. Copying the dots won’t work.',
  su_dc_1: 'Open your [Discogs developer settings] and sign in.',
  su_dc_2: 'If the page shows a token, copy it. If it doesn’t, select **Generate new token**, then copy the token.',
  su_dc_2_warn:
    'Generating a new token stops the old one working. If another app already uses your token, copy the one shown instead.',
  su_dc_3: 'Paste the token below.'
} as const;

/** Each field's label, keyed by the value name `set_source_token` takes (deck `su_client_id`, `su_client_secret`, and `su_token`). */
export const FIELD_LABELS = {
  client_id: 'Client ID',
  client_secret: 'Client secret',
  token: 'Token'
} as const;

/**
 * Each field's expected shape, shown under it and, for a value of the
 * wrong shape, as its error (deck `su_client_id_hint`,
 * `su_client_secret_hint`, and `su_token_hint`).
 */
export const FIELD_HINTS = {
  client_id: '32 letters and digits',
  client_secret: '32 letters and digits, once you reveal it',
  token: '40 letters and digits'
} as const;

/** A secret pasted as the dots a hidden field shows (deck `su_dots_error`). */
export const DOTS_ERROR =
  'Those are the hidden dots, not the secret. In Spotify, reveal the Client secret, then copy and paste it again.';

/**
 * The error alert when the service refuses the values (deck
 * `su_refused_head` and `su_refused_body` for Spotify). The deck has no
 * Discogs pair, so Discogs' takes the same head with its name and names
 * its one likeliest cause.
 */
export const REFUSED_HEADS = {
  discogs: 'Discogs didn’t accept this token',
  spotify: 'Spotify didn’t accept these credentials'
} as const;
export const REFUSED_BODIES = {
  discogs: 'Check that you copied the whole token from your Discogs developer settings, then paste it again.',
  spotify: 'Check that the Client ID matches the one in Spotify, then reveal and copy the Client secret again.'
} as const;

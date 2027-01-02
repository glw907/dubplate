/**
 * The string deck: every user-facing string of the login, consumption,
 * members, and server settings pages, the error page, and the signed-in
 * header, as named constants and outcome-keyed tables.
 *
 * This module has two readers: the pages, through `#lib/copy/deck.js`,
 * and the rendered harness's `run.ts`, through a relative import
 * under Node's type-stripping loader. So it imports nothing and uses
 * only erasable TypeScript syntax (no `enum`, no `#lib` import): both
 * fail under `node`'s strip-only mode. The keyed tables are `as const`,
 * so a misspelled key fails the type check; `#lib/feedback.ts` checks
 * each table against the wire union it answers.
 *
 * Every value is plain text. No value carries `<`, `>`, `&`, or a
 * straight apostrophe (U+0027); every apostrophe is the curly U+2019,
 * so no page needs Svelte's raw-HTML tag to render one. `deck-coverage.ts` checks
 * both rules against every string this module exports.
 */

/**
 * The consumption page's link onward once the member is signed in, to
 * the upload page, every member's landing. The mockup's deck has no line
 * for it; the string comes from BACKLOG #57's Continue link.
 */
export const CONTINUE_LINK = 'Continue';

/** The login page's subline, under the group's name heading. */
export const LOGIN_SUBLINE = 'Sign in with your email. We’ll send you a link.';

/** The email address field's label, on the login form and the add-member form. */
export const EMAIL_ADDRESS_LABEL = 'Email address';

/**
 * The line a member sees for `unknown` when the roster carries no
 * admin: the request-link answer's nil `admin_contact` case.
 */
export const UNKNOWN_ADDRESS_NO_ADMIN =
  'We don’t recognize that address. Check the spelling, or ask whoever runs this server to add you.';

/**
 * The `refused` outcome's line, structured so a page can wrap
 * `linkText` in an anchor without ever restating the sentence around
 * it. `AUTH_OUTCOMES.refused` composes the same three parts, so the
 * two can never drift apart.
 */
export const REFUSED_LINK = {
  before: 'That sign-in link doesn’t work anymore. Each link works only once and expires after a short time. Get a new one from ',
  linkText: 'the sign-in page',
  after: '.'
};

/**
 * The line shown when the server faulted or its answer could not be
 * read, for any `/api/v1` call and for the sign-in outcome `failed`.
 */
export const GENERIC_FAILURE = 'Something went wrong on our end. Try again in a few minutes.';

/**
 * Every outcome `internal/auth/handlers.go` answers with, one line
 * each, keyed by the outcome value. Covers both the request-link and
 * the consumption flow, since a status like `rate_limited` answers
 * both. `unknown`'s line is the nil-contact case;
 * `unknownAddressLine` below is the form a page renders once it has
 * an admin contact.
 */
export const AUTH_OUTCOMES = {
  sent: 'A sign-in link is on its way to your inbox.',
  requested: 'If that address belongs to a member, we’ll send it a sign-in link.',
  unknown: UNKNOWN_ADDRESS_NO_ADMIN,
  rate_limited: 'Too many requests. Wait a while and try again.',
  invalid_address: 'That doesn’t look like an email address. Check it and try again.',
  too_large: 'That was too much to send. Check what you entered and try again.',
  malformed: 'Something went wrong sending that. Reload the page and try again.',
  failed: GENERIC_FAILURE,
  signed_in: 'You’re signed in.',
  refused: `${REFUSED_LINK.before}${REFUSED_LINK.linkText}${REFUSED_LINK.after}`,
  // Never claims revocation: sign-out clears only this browser's
  // cookie and revokes no session.
  signed_out: 'You’re signed out in this browser.'
} as const;

/**
 * The `unknown` outcome's line, given the roster's admin contact
 * (`internal/auth/handlers.go`'s `answer.AdminContact`, `omitempty`,
 * carrying both `display_name` and `address`). A nil contact renders
 * `UNKNOWN_ADDRESS_NO_ADMIN` instead.
 */
export function unknownAddressLine(adminContact: { displayName: string; address: string } | null): string {
  return adminContact
    ? `We don’t recognize that address. Check the spelling, or ask ${adminContact.displayName} (${adminContact.address}) to add you.`
    : UNKNOWN_ADDRESS_NO_ADMIN;
}

/** The cross-origin refusal a request-link submission can meet. */
export const CROSS_ORIGIN_REFUSED =
  'We couldn’t accept that from another site. Go to this site’s address directly and try again.';

/** A request that never reached the server at all (a network failure). */
export const NETWORK_FAILURE = 'We couldn’t reach the server. Check your connection and try again.';

/** The sent moment's escape hatch back to the request-link form. */
export const SENT_ESCAPE_HATCH = 'Use a different address';

/** The consumption interstitial's statement, before its one control. */
export const INTERSTITIAL_STATEMENT = 'To finish signing in, select Sign in.';

/**
 * The consumption interstitial's one control. Mail scanners open links
 * on their own, so the token is spent only when a person selects it.
 */
export const INTERSTITIAL_CONTROL = 'Sign in';

/**
 * The consumption page's line when it loaded with no token at all (a
 * reload, or a copied address missing its query): nothing was spent,
 * so the mailed link itself still works.
 */
export const LINK_TOKEN_MISSING = 'Open the link from your email again.';

/** The signed-in header's sign-out control. */
export const SIGN_OUT_CONTROL = 'Sign out';

/** The root layout's skip link, ahead of every page's content (W3.6). */
export const SKIP_LINK = 'Skip to content';

/** The add-member form's name and username labels; the address field reads {@link EMAIL_ADDRESS_LABEL}. */
export const ADD_MEMBER_LABELS = {
  displayName: 'Name',
  username: 'Username'
};

/** The add-member form's legend. */
export const ADD_MEMBER_LEGEND = 'Add a member';

/** The add-member form's submit control. */
export const ADD_MEMBER_SUBMIT = 'Add member';

/** The badge on an admin's row in the member list. */
export const ADMIN_BADGE_LABEL = 'Admin';

/**
 * The retry control an admin page offers when its read could not be
 * reached, and a write notice's retry: shown beside
 * {@link NETWORK_FAILURE} or {@link GENERIC_FAILURE}.
 */
export const RETRY_CONTROL = 'Try again';

/**
 * Shown beside the list when the read that follows a write that went
 * through fails: the write stands, so the line never invites a repeat.
 */
export const LIST_REFRESH_FAILED = 'The change went through, but the list couldn’t be refreshed and may be out of date. Reload the page.';

/**
 * The add-member form's field hints. `username` states the
 * write path's own shape (`internal/auth/roster.go`'s
 * `usernamePattern`): an alphanumeric first character, then any run of
 * letters, numbers, periods, underscores, hyphens, plus signs, or `@`,
 * up to 64 characters (the field is ASCII-only, so bytes and characters
 * agree).
 */
export const ADD_MEMBER_HINTS = {
  username:
    'The name the member types into a music app. Starts with a letter or number, then any mix of letters, numbers, periods, underscores, hyphens, plus signs, and @. Up to 64 characters.'
};

/** The add-member write's success line, naming the member it added. */
export function addedMemberLine(displayName: string): string {
  return `Added ${displayName}.`;
}

/**
 * What a refused `/api/v1` call says, keyed by its wire code
 * (`internal/ops/errors.go`'s codes). A code with an `error.detail` reads
 * {@link API_DETAILS} first. Member-facing lines never say "roster".
 */
export const API_REFUSALS = {
  unauthenticated: 'You’re signed out. Sign in again to continue.',
  reauthentication_required:
    'This change needs a recent sign-in. Sign in again in this browser, then try it again.',
  forbidden: 'Your account can’t make this change.',
  not_found: 'That member is no longer in the group. Reload the page.',
  conflict: 'That doesn’t match what the group has now. Reload the page and try again.',
  invalid_request: 'The server didn’t accept that. Reload the page and try again.',
  unavailable: 'That didn’t go through. Try again.',
  canceled: 'That didn’t go through. Try again.',
  internal: GENERIC_FAILURE
} as const;

/**
 * The finer `error.detail` lines, keyed by the value
 * `internal/ops/details.go` declares. `deck-coverage.ts` reads that file
 * and fails on a detail with no line here. The page that writes a note puts
 * the note's length in place of `{n}` in `note_too_long`.
 */
export const API_DETAILS = {
  duplicate_address: 'That email address already belongs to a member.',
  duplicate_username: 'That username is already taken. Choose a different one.',
  duplicate_principal: 'That username is another member’s email address. Choose a different one.',
  invalid_address: 'That doesn’t look like an email address. Check it and try again.',
  invalid_display_name: 'That name is too long, or it has characters it can’t use, such as tabs or line breaks.',
  blank_display_name: 'Enter a name.',
  invalid_username:
    'Start the username with a letter or number, and use only letters, numbers, periods, underscores, hyphens, plus signs, or @.',
  missing_username: 'Enter a username.',
  last_admin: 'The group needs at least one admin, so that member can’t be removed or demoted.',
  environment_sets: 'The server’s environment file sets this, so it can’t be changed here.',
  busy: 'That didn’t go through. Try again.',
  store_url: 'That link doesn’t look right. Use the full address of the page where you got the music, starting with https://.',
  extra: 'Separate tracks take music files only. Leave out the scans and other files, or upload the whole album instead.',
  manifest: 'The list of files has a mistake: a file is listed twice, one has a size that can’t be right, or the names are too long. Pick the files again.',
  blank_entered_artist: 'Enter the artist’s name as it appears on the album.',
  long_entered_artist: 'That artist name is too long. Use the name as it appears on the album.',
  invalid_entered_artist: 'That artist name has characters it can’t use, such as tabs or line breaks.',
  blank_entered_album: 'Enter the album’s title as it appears on the cover.',
  long_entered_album: 'That title is too long. Use the title as it appears on the cover.',
  invalid_entered_album: 'That title has characters it can’t use, such as tabs or line breaks.',
  blank_entered_title: 'Enter the track’s title.',
  long_entered_title: 'That title is too long.',
  invalid_entered_title: 'That title has characters it can’t use, such as tabs or line breaks.',
  entered_year: 'Enter the year the album came out, such as 1977. If you’re not sure, leave it blank.',
  picture_format: 'Use a JPEG, PNG, or WebP image.',
  picture_too_large: 'That image is too big. Use one under 10 MB.',
  picture_too_complex: 'That image is too large to process. Try a smaller copy of it.',
  picture_too_small: 'That image is too small. Use one at least 500 × 500 pixels.',
  app_password_cap: 'You have the most app passwords this library allows. Remove one to make another.',
  unknown_member: 'That member isn’t in this library.',
  note_too_long: 'This note is {n} characters. Shorten it to 500 or fewer.',
  not_a_release_link:
    'That isn’t a MusicBrainz release address. Copy it from the release’s page. It starts with https://musicbrainz.org/release/.',
  no_such_release: 'MusicBrainz has no release at that address. Check that you copied all of it.',
  release_weak:
    'That release doesn’t match your files closely enough to add them under it. Check that it’s the same edition, or ask an admin.',
  release_held: 'That release is already in this library.',
  musicbrainz_unreachable: 'dubplate can’t reach MusicBrainz right now. Try again in a few minutes.',
  not_waiting: 'This upload isn’t waiting anymore. Reload the page to see where it is.',
  album_busy: 'dubplate is still updating this album’s files. Try again when it finishes.',
  needs_release: 'An album needs a MusicBrainz release to go in Library. Change its release instead.',
  album_gone: 'That album isn’t in this library anymore. Search again.',
  already_reported: 'You already reported this problem on this album. The answer appears under Your reports.',
  invalid_genre_name: 'That name can’t be used.',
  genre_list_full: 'The list is full.'
} as const;

/** The sign-in link a refusal that needs a fresh sign-in offers. */
export const REAUTH_SIGN_IN = 'Sign in again';

/** The screen-reader note on {@link REAUTH_SIGN_IN}, which opens in a new tab so the page keeps what was typed. */
export const OPENS_IN_NEW_TAB = '(opens in a new tab)';

/**
 * The copy control beside a value, and its text for two seconds after a
 * copy (deck `su_copy` and `su_copied`). Its accessible name adds what
 * it copies.
 */
export const COPY_VALUE = 'Copy';
export const COPIED_VALUE = 'Copied';

/** The link to the sign-in page that a signed-out admin page and the not-found page offer. */
export const SIGN_IN_PAGE_LINK = 'Go to the sign-in page';

/** The status line an admin page shows while its first read is in flight. */
export const LOADING = 'Loading';

/** The member row's remove control; its accessible name is {@link removeControlLabel}. */
export const REMOVE_CONTROL = 'Remove';

/** The member row's demote control; its accessible name is {@link demoteControlLabel}. */
export const DEMOTE_CONTROL = 'Demote';

/** The confirm step's remove control. */
export const CONFIRM_REMOVE = 'Remove member';

/** The confirm step's demote control. */
export const CONFIRM_DEMOTE = 'Demote member';

/** The confirm step's cancel control. */
export const CONFIRM_CANCEL = 'Cancel';

/** The member row's remove control, named for the member it removes. */
export function removeControlLabel(displayName: string): string {
  return `Remove ${displayName}`;
}

/** The member row's demote control, named for the member it demotes. */
export function demoteControlLabel(displayName: string): string {
  return `Demote ${displayName}`;
}

/** The confirm step's question before a removal. A destructive confirm is plain and never playful. */
export function confirmRemoveLine(displayName: string): string {
  return `Remove ${displayName} from the group? They’ll be signed out right away.`;
}

/** The confirm step's question before a demotion. */
export function confirmDemoteLine(displayName: string): string {
  return `Demote ${displayName}? They’ll stay in the group without admin rights.`;
}

/** The success line for a removal. */
export function removedMemberLine(displayName: string): string {
  return `Removed ${displayName}.`;
}

/** The success line for a demotion. */
export function demotedMemberLine(displayName: string): string {
  return `${displayName} is no longer an admin.`;
}

/** The members page's one link to the server settings page. */
export const SERVER_SETTINGS_LINK = 'Server settings';

/** The server settings page's lead. */
export const SETTINGS_INTRO =
  'What the server does, and how. A change takes effect when its line says so. Keys set in the server’s environment file are listed beneath, and change only there.';

/** The heading over the keys an admin can change. */
export const SETTINGS_EDITABLE_HEADING = 'Settings you can change';

/** The heading over the keys only the environment file sets. */
export const SETTINGS_ENVIRONMENT_HEADING = 'Changed only in the environment file';

/**
 * What a refused value says on the settings page: the server answers
 * `invalid_request` with no detail for a value that does not parse, falls
 * outside its bounds, or breaks a rule between settings, and reloading
 * the page cannot help.
 */
export const SETTING_INVALID_VALUE = 'That value isn’t one this setting takes. Check its description and try again.';

/** A settings row's save control; its accessible name is {@link saveSettingLabel}. */
export const SETTING_SAVE = 'Save';

/** A settings row's reset control; its accessible name is {@link resetSettingLabel}. */
export const SETTING_RESET = 'Reset to default';

/** A key's sensitivity, as the badge on its row reads it. */
export const SETTING_SENSITIVITIES = {
  sensitive: 'Sensitive',
  not_sensitive: 'Not sensitive'
} as const;

/** When a write takes effect, keyed by the apply mode the server answers with. */
export const SETTING_APPLY = {
  immediately: 'Takes effect right away.',
  next_operation: 'Takes effect from the next request.',
  restart: 'Takes effect at the next server start.'
} as const;

/**
 * Where a stored value came from, keyed by the source the server answers
 * with. An `environment` source never reaches an editable row, so it has
 * no line here.
 */
export const SETTING_SOURCES = {
  admin: 'Changed here.',
  env_seed: 'Taken from the environment file at first start.',
  default: 'The default.'
} as const;

/** A key only the environment file sets, with no value shown. */
export const ENVIRONMENT_ONLY_LINE = 'Only the server’s environment file sets this. Change it there and restart the server.';

/** A key whose value the environment file sets, so it cannot be edited or reset here. */
export function environmentValueLine(value: string): string {
  return `Set to ${value} in the server’s environment file. Change it there and restart the server.`;
}

/** What a restart-applied key's stored value means: it is the one the next start applies. */
export function nextStartLine(value: string): string {
  return `The stored value ${value} applies at the next server start.`;
}

/** The success line for a save, naming the key and when it takes effect. */
export function settingSavedLine(key: string, applyLine: string): string {
  return `Saved ${key}. ${applyLine}`;
}

/** The success line for a reset, naming the key and when it takes effect. */
export function settingResetLine(key: string, applyLine: string): string {
  return `Reset ${key} to its default. ${applyLine}`;
}

/** The save control's accessible name, naming the key its row holds. */
export function saveSettingLabel(key: string): string {
  return `Save ${key}`;
}

/** The reset control's accessible name, naming the key its row holds. */
export function resetSettingLabel(key: string): string {
  return `Reset to default: ${key}`;
}

/** The member list's empty state (no members yet). */
export const MEMBERS_EMPTY_STATE = 'No members yet.';

/** The member list's plural-aware member count. */
export function memberCountLine(count: number): string {
  return count === 1 ? '1 member' : `${count} members`;
}

/** The body line under a not-found heading ({@link TITLES}' `notFound`). */
export const NOT_FOUND_BODY = 'That page doesn’t exist.';

/**
 * The theme toggle's accessible name. The toggle is icon-only, so this
 * name is all a screen reader hears of it.
 */
export const THEME_TOGGLE_LABEL = 'Dark theme';

/**
 * Every page `<title>`'s state string, one per page and state where
 * the state changes it (W7.14). `title.ts` composes each of these with
 * the served site name, and a page's `h1` reads the same string.
 */
export const TITLES = {
  login: 'Sign in',
  loginSent: 'Check your email',
  loginLink: 'Confirm sign-in',
  loginLinkSignedIn: 'Signed in',
  loginLinkRefused: 'That link didn’t work',
  members: 'Members',
  serverSettings: 'Server settings',
  signedOut: 'Signed out',
  notFound: 'Page not found',
  error: 'Something went wrong'
} as const;

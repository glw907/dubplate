/**
 * The member-state pages' strings and the header's navigation, word for
 * word from the mockup's deck
 * (`docs/research/2026-12-19-member-state-mockup/copy.js`) and keyed as
 * it is, so the two compare key by key. A line that names an album, a
 * playlist, a member, or a count is a function. It follows `deck.ts`'s rules,
 * imports nothing, and `deck-coverage.ts` checks every export.
 */

/** Joins names as a sentence lists them: "Ana and Rob", "Ana, Mara, and Rob". */
const NAMES = new Intl.ListFormat('en-US', { type: 'conjunction' });

export const MEMBER_STATE = {
  /*
   * The header's navigation. Each destination's label repeats its page's
   * title, and the rendered `site-header/name-menu` row holds the two equal.
   */
  nav_label: 'Main',
  nav_add: 'Add music',
  nav_albums: 'Your albums',
  nav_playlists: 'Playlists',
  nav_apps: 'App passwords',
  nav_report: 'Report a problem',
  nav_members: 'Members',
  nav_settings: 'Server settings',
  nav_art: 'Covers and photos',
  nav_volume: 'Listening volume',
  nav_all_apps: 'Members’ app passwords',
  nav_sign_out: 'Sign out',

  nav_waiting: 'Waiting on you',

  /*
   * The name menu: its button until the member's name is read, what a
   * screen reader hears after the name when something waits, and the
   * titles over an admin's links, which are the library mockup's
   * (`nav.js`).
   */
  nav_account: 'Account',
  nav_name_count: (n: number): string => `, ${n.toLocaleString('en-US')} waiting on you`,
  nav_music: 'Music',
  nav_own_settings: 'Settings',
  nav_run: 'Run the server',

  /* The header's theme menu, from the library mockup (`docs/research/2026-12-24-library-mockup/nav.js`). */
  nav_theme: 'Theme',
  theme_light: 'Light',
  theme_dark: 'Dark',
  theme_device: 'Match device',

  /* Your albums. */
  al_title: 'Your albums',
  al_lead: 'Albums you added to this library. A note you add appears with the album in music apps that show album notes.',
  al_tab_mine: 'Added by you',
  al_tab_all: 'All albums',
  al_tabs_label: 'Albums to show',
  al_find: 'Find an album by artist or title',
  al_count: (n: number): string => (n === 1 ? '1 album' : `${n.toLocaleString('en-US')} albums`),
  al_more: 'Show more',
  al_shown: (n: number, total: number): string => `Showing ${n} of ${total.toLocaleString('en-US')}`,
  /**
   * When an album came in and where from. `who` added it, null for the
   * reader, whom `byYou` names in a list that holds other members' albums.
   */
  al_meta: (when: string, src: string, who: string | null, byYou = false): string => {
    const whose = who === null ? 'your' : `${who}’s`;
    const things: Record<string, string | undefined> = { cd: 'CD', vinyl: 'vinyl', bought: 'download', own_recording: 'own recording' };
    const thing = things[src];
    const added = who === null && byYou ? 'Added by you' : 'Added';
    if (thing !== undefined) return `${added} ${when}, from ${whose} ${thing}`;
    return who === null ? `${added} ${when}` : `Added by ${who} on ${when}`;
  },
  al_write: 'Add note',
  al_edit: 'Edit note',
  al_note_label: 'Note',
  al_note_hint: (line: string): string => `Music apps show your note with the album, followed by “${line}”`,
  al_note_hint_admin: (who: string, line: string): string => `${who} added this album. Music apps show the note followed by “${line}”`,
  /** The line music apps show after a note, which `internal/subsonic/albuminfo.go` writes. */
  al_line: (src: string, who: string): string => {
    const lines: Record<string, string | undefined> = {
      cd: `From ${who}’s CD.`,
      vinyl: `From ${who}’s vinyl.`,
      bought: `From ${who}’s download.`,
      own_recording: `${who}’s own recording.`
    };
    return lines[src] ?? `Added by ${who}.`;
  },
  al_note_count: (n: number): string => `${n} of 500 characters`,
  al_save: 'Save',
  al_cancel: 'Cancel',
  al_remove: 'Remove note',
  al_saved: (album: string): string => `Saved the note on ${album}.`,
  al_removed: (album: string): string => `Removed the note from ${album}.`,
  al_too_long: (n: number): string => `This note is ${n} characters. Shorten it to 500 or fewer.`,
  al_empty: 'No albums yet.',
  al_empty_link: 'Add music',
  al_none_found: (q: string): string => `No albums match “${q}”.`,

  /* Playlists. */
  pl_title: 'Playlists',
  pl_lead: 'Make playlists and add songs in your music app. On this page, choose who else can edit the playlists you own.',
  pl_mine: 'Your playlists',
  pl_shared: 'Shared with you',
  pl_meta: (songs: number, time: string): string => `${songs === 1 ? '1 song' : `${songs} songs`}, ${time}`,
  pl_only_you: 'Only you can edit this playlist.',
  pl_editors: (names: readonly string[]): string => `${NAMES.format(names)} can also edit this playlist.`,
  pl_owner: (who: string): string => `${who}’s playlist. You can edit it.`,
  pl_who: 'Who can edit',
  pl_who_named: (name: string): string => `Who can edit ${name}`,
  pl_panel_head: (name: string): string => `Who can edit ${name}`,
  pl_panel_hint:
    'Editors can add, remove, and reorder songs in their music app. Only you can rename or delete the playlist or change who can edit it.',
  pl_save: 'Save',
  pl_cancel: 'Cancel',
  /** What a save did; `names` is every editor the playlist now has. */
  pl_saved: (name: string, names: readonly string[]): string =>
    names.length > 0 ? `${NAMES.format(names)} can now edit ${name}.` : `Only you can edit ${name} now.`,
  pl_leave: 'Leave',
  pl_leave_q: (name: string, who: string): string => `Leave ${name}? You can’t edit it again unless ${who} adds you.`,
  pl_leave_confirm: 'Leave playlist',
  pl_keep: 'Cancel',
  pl_leave_named: (name: string): string => `Leave ${name}`,
  pl_left: (name: string): string => `You left ${name}.`,
  pl_no_members: 'There are no other members yet.',
  pl_empty: 'You don’t have any playlists yet.',
  pl_empty_next: 'Playlists you make in a music app appear here.',
  pl_shared_empty: 'No one has shared a playlist with you yet.'
} as const;

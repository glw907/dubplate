// The copy deck for the member-state mockup: every string app.html renders.
// Plain and warm (visual identity spec, "Copy"), Microsoft editor standard, sentence case,
// curly quotes. Record 0071: "dubplate" for the software, the site name for the library's rules.
const SITE = 'Wright Family';
const ME = 'Geoff';
const C = {
  // The header's navigation. Each label is its page's title (web/src/lib/copy).
  nav_label: 'Main',
  nav_add: 'Add music',
  nav_albums: 'Your albums',
  nav_playlists: 'Playlists',
  nav_apps: 'App passwords',
  nav_admin: 'Admin',
  nav_members: 'Members',
  nav_settings: 'Server settings',
  nav_art: 'Covers and photos',
  nav_volume: 'Listening volume',
  nav_all_apps: 'Members’ app passwords',
  nav_menu: 'Menu',
  nav_sign_out: 'Sign out',
  nav_dark: 'Dark theme',

  // Your albums.
  al_title: 'Your albums',
  al_lead: 'Albums you added to this library. A note you add appears with the album in music apps that show album notes.',
  al_tab_mine: 'Added by you',
  al_tab_all: 'All albums',
  al_tabs_label: 'Albums to show',
  al_find: 'Find an album by artist or title',
  al_count: n => n === 1 ? '1 album' : `${n.toLocaleString('en-US')} albums`,
  al_more: 'Show more',
  al_shown: (n, total) => `Showing ${n} of ${total.toLocaleString('en-US')}`,
  // The meta line under an album's names: when, then where it came from, in the words music apps use
  // (the spec's getAlbumInfo2 source line). `who` is null on the member's own rows.
  al_meta: (when, src, who) => {
    const whose = who ? `${who}’s` : 'your';
    const from = { cd: `from ${whose} CD`, vinyl: `from ${whose} vinyl`, bought: `from ${whose} download`,
      own_recording: `from ${whose} own recording` }[src];
    if (from) return `Added ${when}, ${from}`;
    return who ? `Added by ${who} on ${when}` : `Added ${when}`;
  },
  al_write: 'Add note',
  al_edit: 'Edit note',
  al_note_label: 'Note',
  al_note_hint: line => `Music apps show your note with the album, followed by “${line}”`,
  al_note_hint_admin: (who, line) => `${who} added this album. Music apps show the note followed by “${line}”`,
  al_line: (src, who) => ({ cd: `From ${who}’s CD.`, vinyl: `From ${who}’s vinyl.`, bought: `From ${who}’s download.`,
    own_recording: `${who}’s own recording.` })[src] || `Added by ${who}.`,
  al_note_count: n => `${n} of 500 characters`,
  al_save: 'Save',
  al_cancel: 'Cancel',
  al_remove: 'Remove note',
  al_saved: album => `Saved the note on ${album}.`,
  al_removed: album => `Removed the note from ${album}.`,
  al_too_long: n => `This note is ${n} characters. Shorten it to 500 or fewer.`,
  al_empty: 'No albums yet.',
  al_empty_link: 'Add music',
  al_none_found: q => `No albums match “${q}”.`,

  // Playlists.
  pl_title: 'Playlists',
  pl_lead: 'Make playlists and add songs in your music app. On this page, choose who else can edit the playlists you own.',
  pl_mine: 'Your playlists',
  pl_shared: 'Shared with you',
  pl_meta: (songs, time) => `${songs === 1 ? '1 song' : `${songs} songs`}, ${time}`,
  pl_only_you: 'Only you can edit this playlist.',
  pl_editors: names => `${listOf(names)} can also edit this playlist.`,
  pl_owner: who => `${who}’s playlist. You can edit it.`,
  pl_who: 'Who can edit',
  pl_who_named: name => `Who can edit ${name}`,
  pl_panel_head: name => `Who can edit ${name}`,
  pl_panel_hint: 'Editors can add, remove, and reorder songs in their music app. Only you can rename or delete the playlist or change who can edit it.',
  pl_save: 'Save',
  pl_cancel: 'Cancel',
  pl_saved: (name, names) => names.length ? `${listOf(names)} can now edit ${name}.` : `Only you can edit ${name} now.`,
  pl_leave: 'Leave',
  pl_leave_q: (name, who) => `Leave ${name}? You can’t edit it again unless ${who} adds you.`,
  pl_leave_confirm: 'Leave playlist',
  pl_keep: 'Cancel',
  pl_leave_named: name => `Leave ${name}`,
  pl_left: name => `You left ${name}.`,
  pl_no_members: 'There are no other members yet.',
  pl_empty: 'You don’t have any playlists yet.',
  pl_empty_next: 'Playlists you make in a music app appear here.',
  pl_shared_empty: 'No one has shared a playlist with you yet.',
};
function listOf(names) {
  if (names.length <= 1) return names.join('');
  if (names.length === 2) return `${names[0]} and ${names[1]}`;
  return `${names.slice(0, -1).join(', ')}, and ${names[names.length - 1]}`;
}

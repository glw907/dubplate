/**
 * The member-state pages' strings and the header's navigation, word for
 * word from the mockup's deck
 * (`docs/research/2026-12-19-member-state-mockup/copy.js`) and keyed as
 * it is, so the two compare key by key. It follows `deck.ts`'s rules,
 * imports nothing, and `deck-coverage.ts` checks every export.
 */
export const MEMBER_STATE = {
  /*
   * The header's navigation. Each destination's label is its page's
   * title, held in that page's own copy module.
   */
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
  nav_dark: 'Dark theme'
} as const;

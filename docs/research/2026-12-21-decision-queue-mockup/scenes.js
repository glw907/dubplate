// The scene list the switcher (index.html) and the capture script (capture.mjs) share. Each scene is
// [id, title, what it shows, notes, params for both frames, phone-only params, desktop-only params].
// Switcher prose, not app copy: the pages' strings are all in copy.js.
const GROUPS = [
  ['Naming (not settled)', [
    ['names', 'Names for “Albums to settle”', 'Six candidates in place: the admin’s header and its menu, the phone menu, the page’s title and intro, and the ask email’s subject. Each intro and subject is reworded for its name.', ['A throwaway comparison: the strings are in names.js, not copy.js, until Geoff picks one.'], { admin: '1' }],
  ]],
  ['The header', [
    ['header-admin', 'An admin’s header, with the count', 'Desktop: Admin carries the count of open asks and reports, and its menu opens on “Albums to settle” with the same count. Phone: Menu carries the count, and the admin pages follow the member’s under “Admin”.', ['“Report a problem” sits beside Sign out on a wide screen and in Menu on a phone. It is not a fifth place in the second row, which has room for four.'], { admin: '1' }, { menu: 'open' }, { adminmenu: 'open' }],
    ['header-member', 'A member’s header', 'A member sees no count and no Admin. “Report a problem” is current on its own page.', [], {}, { menu: 'open' }, {}],
  ]],
  ['Add music: a pushed-back album', [
    ['up-pushed', 'Not found, with the new choices', 'The panel keeps Add as unlisted music and It’s a published album, and gains Ask an admin. A new line says when the upload expires.', ['The rest of the page, above “Your uploads”, is unchanged and left out.']],
    ['up-name', 'Naming the release', 'It’s a published album opens on the release field: paste a MusicBrainz release link or ID, and dubplate checks only that release.', []],
    ['up-name-busy', 'Checking the named release', 'The button shows that it’s working (W7.3) while the server checks.', []],
    ['up-checking', 'The row checks it', 'Once sent, the row reads “Checking the release you named”, with the busy bar every check uses.', []],
    ['up-holds', 'A release that holds', 'The album is found, takes the release’s cover, and the panel names the release.', []],
    ['up-nohold', 'A release that doesn’t hold', 'The field keeps the link, and the server’s reason sits above it: the track counts differ.', []],
    ['up-ask', 'Asking an admin', 'The panel turns into the ask, the same way Add as unlisted music opens its form. The note is optional.', []],
    ['up-waiting', 'Waiting for an admin', 'The row says who it waits on, and that the upload no longer expires. The member can still cancel.', []],
    ['up-back', 'Handed back', 'The admin’s note, the new date the upload expires, and every choice again, Ask an admin included.', []],
    ['up-rejected', 'Not added', 'The admin’s note, and Dismiss, the way a refused upload ends.', []],
    ['up-settled', 'Settled by an admin', 'One album an admin matched to a release, and one an admin added to Unlisted music.', []],
    ['up-extras', 'Files not kept (#373)', 'An admitted album lists each file dubplate dropped, and says what the library keeps.', []],
    ['up-errors', 'Every refusal', 'A link that isn’t a release, no such release, a release already in this library, MusicBrainz not answering, and an ask that arrives after the upload ended.', ['A release that doesn’t match the files is the scene before this group’s fifth.']],
  ]],
  ['The email', [
    ['email', 'One email per ask', 'Every admin gets one plain-text email for each ask: who asked, the album, the uploader’s note, and a link to the ask.', ['The mail client is a stand-in. dubplate sends plain text (internal/notify).']],
  ]],
  ['Albums to settle (admin)', [
    ['settle', 'Asks and reports', 'One list, oldest first. Each row is an open item an admin decides, so each carries the warning edge (W7.11) and says who asked or reported, and when.', []],
    ['settle-empty', 'Nothing to settle', 'A quiet line (W7.12) that says what will appear here.', []],
    ['settle-release', 'Settle: name the release', 'The four moves are one choice group. Naming the release shows the field and a search link that opens MusicBrainz.', []],
    ['settle-release-busy', 'Settle: checking the release', 'The button shows that it’s working while the server checks.', []],
    ['settle-unlisted', 'Settle: add to Unlisted music', 'The names come from the uploader’s files, in the same form the uploader has.', []],
    ['settle-back', 'Settle: hand it back', 'A note the uploader sees. The hint says how long the uploader gets.', []],
    ['settle-reject', 'Settle: don’t add it', 'A note the uploader sees, and the files are deleted.', []],
    ['settle-reject-confirm', 'Confirming it', 'Deleting an upload’s files is destructive, so the confirm dialog asks once (W7.7).', []],
    ['settle-done', 'Settled', 'The item leaves the list, the count drops, and an alert names what the member sees.', []],
    ['settle-outcomes', 'Every success alert', 'A sheet of the alert each move and fix ends with, one per outcome. On the page only one shows at a time, above the list.', []],
    ['settle-report', 'Answering a report', 'The two fixes first, then an answer the reporter sees, or a dismissal.', []],
    ['settle-search', 'Fix an album: search', 'Any album in the library, found by name.', []],
    ['settle-fix-release', 'Fix: change the release (from a report)', 'Opened from Mara’s report on Super Ape, so it returns there.', []],
    ['settle-fix-move', 'Fix: move to another collection (from search)', 'A choice between the two fixes, then where to move it. Library and Unlisted music are the only collections today.', []],
    ['settle-fix-running', 'Fix: the files update', 'After a release change, the row counts the files dubplate is rewriting, tags and the new cover together. That is all an admin sees of the cover rewrite.', []],
    ['settle-errors', 'Refusals: settling', 'A release that doesn’t match the files, an answer left out, another admin who settled the album first, and a blank name.', []],
    ['settle-errors-more', 'Refusals: notes and fixes', 'A sign-in that’s too old for the change, a note left out when handing back and when not adding, files still updating from the last fix, and an unlisted album moved to Library without a release.', []],
  ]],
  ['Report a problem', [
    ['report', 'Find the album', 'Search, then Report on the album. Your reports, below, show each outcome.', []],
    ['report-form', 'The report', 'What’s wrong, as one choice group; where, the whole album or one track; and an optional note.', []],
    ['report-sent', 'Sent', 'An alert, and the new report waiting at the top of Your reports.', []],
    ['report-empty', 'Nothing yet', 'No search and no reports.', []],
    ['report-none', 'No match', 'The search finds nothing.', []],
    ['report-errors', 'Every refusal', 'No kind chosen, the same problem reported twice, and an album that left the library meanwhile.', []],
  ]],
];
if (typeof module !== 'undefined') module.exports = { GROUPS };

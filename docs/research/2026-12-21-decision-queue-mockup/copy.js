// The copy deck for the decision-queue mockup: every string app.html renders, accessible names and screen-reader
// text included. Plain and warm (visual identity spec, "Copy"), the Microsoft editor standard, sentence case, curly
// quotes, no em dash. Record 0071: "dubplate" for the software, "the Wright Family library" for the library's own
// rules, "this library" for the place. A string the live app already ships is copied from its module, named in its
// comment, so the page tasks reuse it rather than write a second one.
const SITE = 'Wright Family';
const HOLD_DAYS = 7; // DUBPLATE_INTAKE_HOLD, 168h by default (internal/intake/config.go); a setting, so a parameter here.
// A count and its noun, singular at one: “1 track”, “12 tracks”.
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const C = {
  // ---------------------------------------------------------------- the header (member-state's, plus the count)
  nav_label: 'Main',
  nav_add: 'Add music',
  nav_albums: 'Your albums',
  nav_playlists: 'Playlists',
  nav_apps: 'App passwords',
  nav_report: 'Report a problem',
  nav_admin: 'Admin',
  nav_settle: 'Waiting on you', // Geoff, 2026-12-21: “Waiting on you works best.”
  nav_members: 'Members',
  nav_settings: 'Server settings',
  nav_art: 'Covers and photos',
  nav_volume: 'Listening volume',
  nav_all_apps: 'Members’ app passwords',
  nav_menu: 'Menu',
  nav_sign_out: 'Sign out',
  nav_dark: 'Dark theme',
  // The count after “Waiting on you”, and after Admin and Menu, which hide that link until opened.
  nav_count_item: n => n === 1 ? ' item' : ' items',
  nav_count_button: () => ' waiting on you',

  // ---------------------------------------------------------------- shared
  skip: 'Skip to content', // deck.ts SKIP_LINK
  save_cancel: 'Cancel',
  back: 'Back',
  new_tab: '(opens in a new tab)', // deck.ts OPENS_IN_NEW_TAB, without its parentheses' leading space
  optional: '(optional)', // upload.ts SOURCE.optional
  find: 'Find an album by artist or title', // member-state's search label, word for word
  none_found: q => `No albums match “${q}”.`, // member-state al_none_found
  checking: 'Checking…',
  mb_field: 'MusicBrainz release',
  mb_hint: 'Paste the address of the release’s page on MusicBrainz, or its ID.',
  mb_search: 'Search MusicBrainz for this album',
  artist: 'Artist', album: 'Album', year: 'Year', // upload.ts NAMES
  reauth: 'This change needs a recent sign-in. Sign in again in this browser, then try it again.', // deck.ts API_REFUSALS
  reauth_link: 'Sign in again', // deck.ts REAUTH_SIGN_IN

  // ---------------------------------------------------------------- Add music, the pushed-back row
  up_title: 'Add music', // upload.ts UPLOAD_TITLE
  up_intro_lead: 'The ', up_intro_accepts: ' library accepts ', up_intro_format: 'lossless FLAC',
  up_intro_middle: ' files, CD quality or better. Upload whole albums as a folder, a .zip file, or individual files, up to ',
  up_intro_size: '4 GB', up_intro_tail: ' each. dubplate looks for a cover for each album.', // upload.ts INTRO
  up_list: 'Your uploads', // upload.ts LIST.heading
  drop_heading: 'Drop albums anywhere on this page', drop_or: 'or', drop_files: 'Choose files', drop_folder: 'Choose a folder',
  drop_hint: 'Each folder or .zip file becomes one album. Individual files you choose together also become one album.', // upload.ts DROP
  // Status lines (upload.ts STATUS_LINES where it has one).
  st_pushed: 'Not found on MusicBrainz',
  st_found: 'Found. It’s being added to this library.',
  st_unlisted: 'Being added to Unlisted music',
  st_in: 'In this library', // upload.ts EARLIER.accepted
  st_checking_named: 'Checking the release you named',
  st_waiting_admin: 'Waiting for an admin',
  st_handed_back: 'Handed back to you',
  st_not_added: 'Not added',
  // The panel (upload.ts NO_MATCH, with the new lines after it).
  nm_more: 'dubplate uses MusicBrainz, a free music database, to name and organize albums. MusicBrainz couldn’t find this one. If it’s a home recording, a bootleg, or something else MusicBrainz won’t list, add it as unlisted music.',
  nm_expires: date => `If nothing changes by ${date}, dubplate deletes the upload.`,
  nm_add_unlisted: 'Add as unlisted music',
  nm_published: 'It’s a published album',
  nm_ask: 'Ask an admin',
  nm_ask_lead: 'If neither fits, or you’re not sure what this album is, ask an admin for help. Your upload doesn’t expire while it waits.',
  nm_name_lead: 'If the album is on MusicBrainz, paste the address of its release page, and dubplate checks that release against your files.',
  nm_check: 'Check this release',
  nm_published_more: 'If you can’t find it there, check the artist and album names in your files, fix any typos, and upload it again. MusicBrainz may not have the album yet. Anyone can add it there with a free account, and then you can look it up again here.',
  nm_fix_names: 'Fix the names and upload again',
  nm_look_again: 'Look it up again', // upload.ts WAITING.lookAgain
  nm_add_mb: 'Add it to MusicBrainz',
  nm_cancel_upload: 'Cancel the upload', // upload.ts WAITING.cancelUpload
  // Asking an admin.
  ask_head: 'Ask an admin',
  ask_what: 'An admin can name the release, add the album to Unlisted music, or hand it back to you with a note. Your upload doesn’t expire while it waits.',
  ask_note: 'Note for the admin',
  ask_hint: 'Anything that helps, such as where the album came from or how your copy differs from the one on MusicBrainz.',
  ask_send: 'Send to an admin',
  ask_sent: date => `You asked an admin on ${date}. Your upload doesn’t expire while it waits.`,
  your_note: 'Your note',
  // What the uploader sees after an admin acts. `who` is the admin who acted.
  admin_note: who => `${who}’s note`,
  back_more: (who, date) => `${who} handed this album back. If nothing changes by ${date}, dubplate deletes the upload.`,
  rejected_more: who => `${who} decided not to add this album, and dubplate deleted the uploaded files.`,
  dismiss: 'Dismiss', // upload.ts REFUSED.dismiss
  settled_release: (who, rel) => `${who} named the release: ${rel}.`,
  settled_unlisted: who => `${who} added it to Unlisted music under the names in your files.`,
  named_holds: rel => `It’s the release you named: ${rel}.`,
  // The verdict on extra files (#373).
  extras_head: n => n === 1 ? '1 file not kept' : `${n} files not kept`,
  extras_rule: site => `The ${site} library keeps music, pictures, rip logs, and PDF booklets. dubplate put the pictures in an Artwork folder beside the music.`,
  // Refusals a named release meets, as the server's detail lines would read.
  err_not_link: 'That isn’t a MusicBrainz release address. Copy it from the release’s page. It starts with https://musicbrainz.org/release/.',
  err_no_release: 'MusicBrainz has no release at that address. Check that you copied all of it.',
  err_no_match: (theirs, ours, whose) => `That release doesn’t match ${whose}. It has ${plural(theirs, 'track', 'tracks')}, and the upload has ${ours}.`,
  // An uploader's named release is scored like any lookup (Geoff, 2026-12-21, “2”): this is its refusal when the score
  // falls short, apart from the track count above.
  err_named_weak: 'That release doesn’t match your files closely enough to add them under it. Check that it’s the same edition, or ask an admin.',
  // A named release that passed its check but that the lookup then couldn’t use: the album is back where it was.
  named_dropped: 'The release you named didn’t go through, so the album is back here. Try another release, or ask an admin.',
  err_twin: 'That release is already in this library.',
  err_mb_down: 'dubplate can’t reach MusicBrainz right now. Try again in a few minutes.',
  err_ask_gone: 'This upload isn’t waiting anymore. Reload the page to see where it is.',
  your_files: 'your files',
  whose_files: who => `${who}’s files`,

  // ---------------------------------------------------------------- the email to each admin
  em_from: 'dubplate',
  em_to: 'To',
  em_from_label: 'From',
  em_subject_label: 'Subject',
  em_subject: (who, album) => `${album} is waiting on you: ${who} asked for help`,
  em_body: ({ who, artist, album, tracks, note, link }) =>
`${who} uploaded an album that MusicBrainz didn’t find, and asked an admin for help with it:

${artist}, ${album}
${plural(tracks, 'track', 'tracks')}

${who}’s note: “${note}”

It’s waiting on you here:

${link}

Every admin gets this message. When one of you decides what happens to the album, it leaves the list for everyone.
`,

  // ---------------------------------------------------------------- Waiting on you (admin)
  set_title: 'Waiting on you',
  set_lead: 'Uploads members couldn’t match, and problems they reported, waiting for an admin to decide. The member sees what you decide.',
  set_waiting: 'Asks and reports',
  set_count: (asks, reports) => {
    const a = asks === 1 ? '1 ask' : `${asks} asks`;
    const r = reports === 1 ? '1 report' : `${reports} reports`;
    if (!reports) return `${a}, oldest first`;
    if (!asks) return `${r}, oldest first`;
    return `${a} and ${r}, oldest first`;
  },
  set_empty: 'Nothing is waiting on you.',
  set_empty_next: 'When a member asks an admin about an upload, or reports a problem with an album, it appears here. Each admin gets an email when a member asks.',
  // Row lines.
  ask_meta: (who, date) => `Asked by ${who} on ${date}`,
  rep_meta: (who, date, kind, track) => `Reported by ${who} on ${date}: ${kind}${track ? ` on track ${track}` : ''}`,
  rep_kind: { names: 'wrong names', audio: 'bad audio', cover: 'wrong cover', grouping: 'tracks in the wrong album', other: 'something else' },
  settle: 'Decide',
  answer: 'Answer',
  fix: 'Fix',
  // The ask's panel.
  ask_because: n => `MusicBrainz didn’t find a release that matches ${n === 1 ? 'this track' : `these ${n} tracks`}. The upload doesn’t expire while it waits here.`,
  // An admin's named release that the lookup couldn't use: the ask waits again. `who` is “you” or the admin's name.
  ask_dropped: who => `The release ${who} named didn’t go through. Name another, or decide another way.`,
  move_legend: 'What should happen to it?',
  move_release: 'Name the release',
  move_unlisted: 'Add to Unlisted music',
  move_back: who => `Hand it back to ${who}`,
  move_reject: 'Don’t add it',
  use_release: 'Use this release',
  unlisted_filled: who => `These names come from ${who}’s files. Correct any that are wrong.`,
  note_for: who => `Note for ${who}`,
  back_hint: (who, days) => `${who} sees this note on Add music and has ${plural(days, 'more day', 'more days')} to act on it.`,
  back_send: who => `Hand back to ${who}`,
  reject_hint: who => `${who} sees this note on Add music. dubplate deletes the uploaded files.`,
  reject_send: 'Don’t add the album',
  // The reject confirmation (the confirm dialog of member-state).
  reject_q: (album, who) => `Don’t add ${album}? dubplate deletes the uploaded files, and ${who} sees your note.`,
  reject_keep: 'Cancel',
  // After a move. Each alert names the album and what the member sees.
  done_release: (album, who) => `${album} is being added to this library under the release you named. ${who} sees it on Add music.`,
  done_unlisted: (album, who) => `${album} is being added to Unlisted music. ${who} sees it on Add music.`,
  done_back: (album, who) => `Handed ${album} back to ${who}.`,
  done_reject: (album, who) => `${album} wasn’t added. ${who} sees your note on Add music.`,
  // Refusals on this page.
  err_blank_artist: 'Enter the artist’s name as it appears on the album.', // deck.ts API_DETAILS.blank_entered_artist
  err_back_note: who => `Write a note so ${who} knows what to change.`,
  err_reject_note: who => `Write a note so ${who} knows why.`,
  err_taken: (who, what) => `${who} decided on this album first: ${what}. It has left the list.`,
  err_taken_what: 'it went to Unlisted music',
  err_taken_release: 'it was matched to a release',
  err_taken_back: 'it went back to the uploader',
  err_taken_reject: 'it wasn’t added',
  err_taken_answered: 'it was answered',
  err_taken_dismissed: 'it was dismissed',
  // An ask that closed with no admin acting: the uploader cancelled it, or its files are gone.
  err_cancelled: who => `${who} cancelled this upload, so it isn’t waiting on you anymore. It has left the list.`,
  err_files_gone: 'dubplate no longer has this upload’s files, so there’s nothing to decide. It has left the list.',
  err_answer_note: who => `Write an answer for ${who}, or dismiss the report.`,
  err_busy_files: 'dubplate is still updating this album’s files. Try again when it finishes.',
  err_move_release: 'An album needs a MusicBrainz release to go in Library. Change its release instead.',
  // The report's panel.
  rep_note_label: who => `Answer for ${who}`,
  rep_note_hint: who => `${who} sees your answer on Report a problem. It’s needed to answer, and optional when you dismiss.`,
  rep_send: 'Send the answer',
  rep_dismiss: 'Dismiss the report',
  rep_fix_lead: 'If the album needs a fix, make it here first.',
  done_answer: (who, album) => `Sent your answer to ${who} about ${album}.`,
  done_dismiss: album => `Dismissed the report on ${album}.`,
  // Fix an album.
  fix_head: 'Fix an album',
  fix_lead: 'Change an album’s release, or move it to another collection.',
  fix_meta: (coll, who, date) => `In ${coll}, added by ${who} on ${date}`,
  fix_legend: 'What do you want to change?',
  fix_release: 'Change the release',
  fix_move: 'Move to another collection',
  fix_now: rel => `It matches this release now: ${rel}.`,
  fix_new: 'New MusicBrainz release',
  fix_release_hint: 'dubplate updates the names, the track titles, and the cover in the album’s files to match it.',
  fix_where: coll => `It’s in ${coll} now.`,
  fix_to: 'Move to',
  fix_move_hint: 'dubplate moves the album’s files into the collection you choose.',
  fix_move_send: 'Move the album',
  fix_back: 'Back to the report',
  fix_updating: (done, n) => `Updating the files, ${done} of ${n}`,
  done_fix_release: album => `Changed the release of ${album}. dubplate is updating its files.`,
  done_fix_move: (album, coll) => `Moved ${album} to ${coll}.`,

  // ---------------------------------------------------------------- Report a problem (member)
  rp_title: 'Report a problem',
  rp_lead: 'Tell an admin about a problem with an album in this library, such as wrong names, a bad track, or the wrong cover. The answer appears on this page.',
  rp_find_head: 'Find the album',
  rp_meta: (tracks, year) => `${plural(tracks, 'track', 'tracks')}, ${year}`,
  rp_report: 'Report',
  rp_kind_legend: 'What’s wrong?',
  rp_kinds: { names: 'The names are wrong', audio: 'The audio is bad', cover: 'The cover is wrong', grouping: 'Tracks are in the wrong album', other: 'Something else' },
  rp_where: 'Where is it?',
  rp_whole: 'The whole album',
  rp_track: (n, title) => `Track ${n}, ${title}`,
  rp_note: 'Note',
  rp_note_hint: 'Say what you noticed, such as where in the track it happens.',
  rp_send: 'Send the report',
  rp_sent: album => `Sent your report on ${album}. An admin’s answer appears under Your reports.`,
  rp_yours: 'Your reports',
  rp_your_meta: (kind, track, date) => `${kind}${track ? `, track ${track}` : ''}, sent ${date}`,
  rp_your_kind: { names: 'Wrong names', audio: 'Bad audio', cover: 'Wrong cover', grouping: 'Tracks in the wrong album', other: 'Something else' },
  rp_open: 'Waiting for an admin',
  rp_answered: (who, date) => `Answered by ${who} on ${date}`,
  rp_dismissed: (who, date) => `Dismissed by ${who} on ${date}`,
  rp_none: 'You haven’t reported any problems.',
  rp_search_first: 'Search for the album that has the problem.',
  // Refusals.
  rp_err_kind: 'Choose what’s wrong.',
  rp_err_gone: 'That album isn’t in this library anymore. Search again.',
  rp_err_twice: 'You already reported this problem on this album. The answer appears under Your reports.',
};

# One interface: the rules every page follows

Geoff, 2026-12-24: "make sure the the UI/UX is truely unified." These rules hold for every page, old or new. A page that breaks one is wrong, or the rule is; either way one of them changes. `checks/audit.mjs` checks the ones a script can.

## Words
One name for each thing, everywhere: library, album, song, playlist, member, admin, connection (a music app's), upload, report, shared link. A *track* is a numbered place on an album ("track 4", "20 of 24 tracks"). A *song* is the music you star or put in a playlist. "The group" is the people. Not used: collection, unlisted music, app password, listening volume, session, intake.
A button keeps its verb through the flow: Approve gives "Approved". A name is written the same in the menu, the page title, and the link to it.
The interface never tours the product and never sells it (Geoff, 2026-12-24: "We *definitely* don't want anything to read like a product tour or marketing copy."). No line introduces a page, says what dubplate does for you, or reassures you. The line that prompted this, now deleted: "Playlists you make here also appear in your music app." An empty place says it is empty and offers the action, nothing more.
dubplate never suggests or recommends music (Geoff, 2026-12-24: "If it's some kind of suggestions engine, we don't want that."). A list is what someone asked for or the library itself.

## Pages
1. **A place** (a library, Genres, every page in the name menu): title, the double rule, then the body. A sentence goes under the rule only when it tells you something you need and can’t see on the page. Most places have none. The page's one action stands at the right end of the title line.
2. **A thing** (album, artist, playlist, shared album): its picture, its name, its facts, its actions, its contents.
3. **A task away from its place** (setting up a source): a way back, then as 1.
4. **The door** (sign-in, finish signing in, a dead link): the mark, title, one sentence, one action. No bar.
Lists of things to look at run wide. Lists to act on and forms run narrow.
Body order: what needs you, what there is, make another, then reference facts.
**Sections of a library.** Where a page shows several kinds of music at once, each kind's heading sits on a pale tinted strip with no outline and no shadow. The discs of one album do the same. A page showing one kind has no strip, in one library or across all of them; its tools stand at the right end of the heading.
A library with no music says so and offers Add music, or music from another library. It never reads as a search that found nothing.

Shelves fill the full width of every row, whatever order they come in. The last one in a row widens to its end.

## A library's index
Overview, Everything, Playlists, Albums, then the other kinds. A row is a kind of music, never a format: a cassette goes under its kind, and the format filter finds it. Arrange, at the foot, sets the order below Overview and Everything and the page the library opens on. Both belong to one person and one library. An index over every library uses the default order.

## Playlists
A playlist belongs to one library and holds only that library's songs. Everyone who uses the library can add, remove, and reorder its songs, or change a smart playlist's rules. Whoever started it and the library's owner can also rename or delete it. Anyone can make a copy in the same library. The library decides who is in, with one exception: a person can keep a playlist to themselves (Geoff, 2026-12-24). A playlist starts shared. "Who can see it" is in Edit details: everyone in the group, or only you. An "Only you" playlist carries a lock where "Started by" stands, and nobody else can see it, an admin and the library's owner included. Its address tells them "Not found". A copy keeps the setting. The choice isn't offered in a library only you can see. If the library is deleted, or the person leaves the group, that dialog mentions their private playlists. A song names who added it only when that isn't the person who started the playlist.
On a shelf a playlist is a tape with a handwritten label, and its icon is a tape.

## Rows
One row shape: picture (cover, name mark, or icon) at 4rem or 2.75rem, name in semibold, one muted line of facts split by commas, one plain line saying what is happening, a note in curly quotes, and the actions at the right end (under the words on a phone). The picture and the name both open the thing.
A row that needs you has a 4px amber left edge. A row that failed has a red one. Nothing else gets an edge.
Two actions at most. With three or more, all of them go in the row's menu (three dots).
A choice about a row opens in a panel under that row, on the recessed surface. An edit to the thing the page is about opens in a dialog.

## Putting songs in order
Playlists and favorite songs work the same way: drag a row by its handle, use Move up and Move down in its menu, or press Alt with an arrow key. A song added with the plus goes to the end of a playlist. A dragged song goes where it is dropped. Nothing else decides where a song lands. A star belongs to one library, whether it is on an artist, an album, or a song. A page inside a library shows and changes that library's star only, and a page across libraries names the library beside each item. A newly starred song goes first in favorites, and that order belongs to one member. Favorite albums have no order of their own: they are a grid, and the sort menu sorts them.

## Buttons
Solid red: the one thing this page, panel, or dialog is for. Never two in one panel, and never one per row.
Outlined: a real action beside it, or a row's main action.
Ghost: Cancel, Remove, and other quiet actions.
Something that goes to a page is a link; something that acts is a button. A link out has the arrow icon and opens a new tab, and its name for a screen reader ends "(opens in a new tab)".
In a dialog: Cancel, then the action, at the right. On a page: the action, then Cancel, at the left.

## Changing something
- It can be undone: do it at once, and the notice offers Undo. No question first. A notice with Undo stays until someone closes it or makes the next change. Any other notice leaves by itself.
- It can't be undone: a dialog that names the thing and what is lost, Cancel first, then a red-outlined button with the verb.
- A switch acts at once. A field has a Save button that appears when the value changes. A form saves whole.
- Admin changes that need a recent sign-in say so in the same amber alert everywhere.

## What the app says back
- **At the field**: what is wrong with this value, under it, in red ink, field outlined.
- **In the row**: what is happening to this thing.
- **At the top, in an alert**: something about this page that stays true until you act. Amber needs you, red failed, blue is for information.
- **The notice at the foot**: what just happened, with Undo and Close, or a link to where it went.
An empty place says so in one sentence and offers the next step when there is one.

## Choosing
Two to six choices you should read: the choice group. More, or only names: a select. On or off: a switch if it acts at once, a checkbox inside a form. Picking a library is the same control everywhere, and always says who approves.
Formats are one list everywhere (`FORMAT` and `formatsIn` in `nav.js`), showing only the formats that library holds.

## People
A person is a round mark with their initial, then their name. You are "you" in a sentence and "(you)" in a list. Every outcome names who did it. In the top bar your own mark is only an outline, and the number waiting on you sits on its corner in red. In the bar, red means where you are or what needs you, and nothing else. Where you are is a black rectangle the full height of the bar, with a red line along its bottom edge, a bolder name, and the other names dimmer. On the pages your name menu holds, your name carries it. In a menu, and in the library's index, where you are is a filled row, ink and paper swapped. A red left edge always means something failed.

## Where things live
A setting is on the thing it changes: a library's in Library settings, a playlist's on the playlist, a cover's on the album. The server's are in the name menu. The one exception is a person's order and start page for a library: Library settings are the owner's, so these open from the index.
Everything waiting for a decision from you is on one page, Waiting on you, whether you own the library or run the server. Music you asked to put in someone's library is there too, under Sent by you. An upload's or a report's answer is on the page you sent it from.

## What moves
Geoff, 2026-12-24: "If we're going to have animations for one icon type, we need animations for all of them." Then: "we don't want to over-animate, so consider carefully when the mouseover animations should occur, and when a more subltle effect would be better."

- **Only a thing you can open moves.** That is a cover on a shelf, in a list of covers, or on a playlist. Every type does it, by pointer and by keyboard.
- **Icons never move.** Every icon in the index, a menu, or a heading stays still. The row's tint and the link's underline are the answer there.
- **One part moves.** Where a cover shows several records, such as a stack of songs or a compilation, only the front one slides. (Geoff: "all three records coming out at the same time is too much.")
- **The pointer has to rest.** Movement starts 120 ms after the pointer arrives, so crossing a shelf sets nothing off. It goes back at once.
- **Small, and one length.** A record in a sleeve slides out 4px. A bare record turns 20 degrees, and a tape's hubs turn 45. The amp's light comes on. All take 300 ms, and nothing loops.
- **Reduced motion:** nothing moves. The amp's light still changes color.

## The stylesheet
Geoff, 2026-12-24: "The CSS should refect this." There are two files. `system.css` has one class for each part above, in the same order. `library.css` holds what only a music library has: the masthead, the index, shelves and the strip, album and artist pages, the drawn records and tapes, playlists, and Arrange. The markup helpers in `parts.js` are the only code that writes them: `page` and `sect`, `rows` and `row`, `panel`, `form` and `field`, `copyRow`, `alertBox`. A page adds no font size, gap, border, or background of its own. Every page loads both files, and no page has a stylesheet of its own. In the app these classes belong in the shared layer, over daisyUI's `list`, `alert`, `input`, `btn`, `modal`, and `table`.

**A long explanation goes full width.** When a row explains something in more than about 80 characters and has two actions, the actions go under the words, at the left, as they do on a phone. `row()` in `parts.js` decides this, never a page. (Added 2026-12-24.)

## When a change fails, or takes a moment (added 2026-12-24)

- A change that fails says so where the change was made, keeps what was typed, and leaves the same button to try again.
- A page that is loading shows one line, "Loading". There are no gray placeholder shapes.
- A button that needs a moment keeps its words and gains a spinner. It can't be selected twice.
- Work on files shows a count, "Updating the files, 7 of 31", over a progress bar. An upload shows megabytes.
- When the action itself is Cancel, the quiet button beside it is "Keep it".
- Every rare message is on the mockup's "Every message" page, in the place it appears.

## Keyboard and screen readers (added in round 2)

- In every menu, the arrow keys, Home, and End move between items. Escape closes it.
- Closing a box puts focus back on the control that opened it.
- One status region stays on the page and speaks each notice. While a dialog or sheet is open, the notice is spoken inside it.
- A field's error clears when the field changes.
- A table that stacks on a phone keeps its table roles.
- The focus ring is light in the dark bar and dark on paper.

## Two counts with two names (added in round 2)

"3 to approve" on a library's line counts that library's requests. "Waiting on you" in the bar counts everything you have to decide, from every library and the server.

An artist page with one kind of music has no strip, like a kind page.

## Added after round 2 (Geoff, 2026-12-24)

- **One way back.** A page for one kind of music has no link back to Overview, because the index holds it. A page off the index (an album, a playlist, connecting an app) keeps its link.
- **The index stays put.** A library's description and its links ("3 to approve", "Connect a music app", "Library settings") stand above the shelves, in the column beside the index.
- **Rows line up on the first line.** When a title wraps, its number, length, star, and plus stay level with its first line.
- **A shared playlist says who can change it:** "Started by Ana. Anyone in Wright Family can change it."
- **A loose song names its album** after the artist whenever its tags carry one, and that name is never cut short. On the Overview shelf the artist and album take a second line at every width.
- **Each library gives its app details.** "Connect a music app" on a library opens that library's page: server address, username, and a new connection that makes a password.
- **A shared album has one player,** the browser's, fixed at the foot of the page. Each song has a play button, the next song starts when one ends, and the music stops after the last. A shared single song keeps its one player with no play button.
- **Theme** is a menu under the sun or moon icon, on every page: Light, Dark, Match device. Everyone starts on Match device.
- **Icons come from a professional set,** Phosphor first, and are never drawn for the job. One from another set is fitted to Phosphor bold: about 216 of 256 units wide, lines at 24, rounded corners. Beside the store logos it also covers 43 to 46 percent of its square. The record store is Remix Icon's `store-2-fill` (free to use, credit optional).
- **What each kind of upload means is explained once, on Add music.** "What are you adding?" says it: "Albums, EPs, and singles", "Something that wasn't published", and "Loose songs". The library's pages never repeat it. The name is "Loose songs" everywhere, never "Separate songs" or "Separate tracks". The first choice says whether part of an album can go in, and follows the server's setting.
- **Copy reads limits from the settings.** Format, lowest quality, largest album, and most files are an admin's to set, so every page that states one works it out from the setting and never fixes it in the words. Say what the server accepts, and never list what it doesn't. At 16-bit, 44.1 kHz the words are "CD quality or better"; above that they give the figures ("at 24-bit, 96 kHz or better").
- **Music is "added" to a library.** It never "goes in" or "goes into" one. The three choices read "Added right away", "June approves it first", and "Only Tomas can add music".

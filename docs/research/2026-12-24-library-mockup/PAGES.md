# Every page and state

Each address goes after `http://127.0.0.1:8744/pages.html`, except the ones that start with `builder.html`. The same
list is clickable at `pages.html#map`. A build task names the rows it builds, and its reviewer compares each one with
the app at phone and desktop widths, by day and at night.

"Spec" is a first sorting by Claude for the brainstorm to change. "Not placed" means none of the three named specs
(groundwork, library pages, playlists) clearly owns the page. Many of those pages are shipped already, and the mockup
shows them in the new design.

## Getting in

| Address | What it shows | In the app today | Spec |
|---|---|---|---|
| `#login` | Sign in | Shipped, `/login` | Not placed |
| `#login?s=sent` | Link sent | Shipped, `/login` | Not placed |
| `#login?s=requested` | Link sent, when the server doesn’t say who is a member | Shipped, `/login` | Not placed |
| `#login?s=unknown` | Address not recognized, when the setting says to tell them | Shipped, `/login` | Not placed |
| `#login?s=invalid` | Not an email address | Shipped, `/login` | Not placed |
| `#login?s=limited` | Too many tries | Shipped, `/login` | Not placed |
| `#login?s=failed` | Server trouble | Shipped, `/login` | Not placed |
| `#login?s=offline` | No connection | Shipped, `/login` | Not placed |
| `#login?s=out` | After signing out | Shipped, `/login` | Not placed |
| `#confirm` | Finish signing in | Shipped, `/login/link` | Not placed |
| `#confirm?s=used` | The link didn’t work | Shipped, `/login/link` | Not placed |
| `#confirm?s=missing` | The link is cut short | Shipped, `/login/link` | Not placed |
| `#confirm?s=other` | Someone else is signed in here | Shipped, `/login/link` | Not placed |
| `#confirm?s=offline` | No connection | Shipped, `/login/link` | Not placed |
| `#connect` | Connect a music app | Shipped, `/app-passwords`; choosing a library is new | Library pages |
| `#connect?s=made` | A new password | Shipped, `/app-passwords`; choosing a library is new | Library pages |
| `#connect?s=none` | No connections yet | Shipped, `/app-passwords`; choosing a library is new | Library pages |
| `#connect?s=cap` | At the limit | Shipped, `/app-passwords`; choosing a library is new | Library pages |
| `#connect?s=name` | A name is missing | Shipped, `/app-passwords`; choosing a library is new | Library pages |
| `#connect?s=restored` | After a restore | Shipped, `/app-passwords`; choosing a library is new | Library pages |
| `#connect?s=fresh` | Needs a recent sign-in | Shipped, `/app-passwords`; choosing a library is new | Library pages |
| `#connect?lib=cabin` | Connect a music app to one library | Shipped, `/app-passwords`; choosing a library is new | Library pages |

## Music

| Address | What it shows | In the app today | Spec |
|---|---|---|---|
| `#library` | Library | New | Library pages |
| `#library?s=new` | First visit, no music app connected | New | Library pages |
| `#library?s=empty` | A new library with no music | New | Library pages |
| `#library?s=offline` | No connection | New | Library pages |
| `#library?s=out` | Signed out while the page was open | New | Library pages |
| `#library?s=stale` | Someone else changed its settings first | New | Library pages |
| `#library/all` | Everything in a library | Shipped in part, `/albums` | Library pages |
| `#album/65e38d7e` | Album | New | Library pages |
| `#artist/Gorillaz` | Artist | New | Library pages |
| `#artist/Gorillaz?s=looking` | Still looking for a photo | New | Library pages |
| `#library/playlists` | Playlists | Shipped in part, `/playlists` | Playlists |
| `#smart/loud` | Smart playlist | New | Playlists |
| `#smart/new` | New smart playlist | New | Playlists |
| `builder.html?p=homer` | Playlist | Shipped in part, `/playlists` | Playlists |
| `builder.html?p=lovers` | A playlist another member started | Shipped in part, `/playlists` | Playlists |
| `builder.html?p=homer&stale=1` | Playlist, when someone else changed it first | Shipped in part, `/playlists` | Playlists |
| `builder.html?empty=1` | New playlist | Shipped in part, `/playlists` | Playlists |

## Adding and deciding

| Address | What it shows | In the app today | Spec |
|---|---|---|---|
| `#add` | Add music | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=over` | Dragging albums over the page | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=wrong` | Files that aren’t FLAC | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=ready` | Ready to upload | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=names` | Something that wasn’t published | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=sending` | Several albums on their way | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=stopped` | The connection dropped | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=paused` | Back after closing the page | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=checking` | Being checked and looked up | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=nomatch` | Not found on MusicBrainz | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=asked` | You asked an admin | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=back` | Handed back, and turned down | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=refused` | Refused | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=trouble` | The server had trouble | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=picture` | Choosing a cover and a photo | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=approval` | Waiting for a library’s owner | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=done` | Everything finished | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=nothing` | The whole upload didn’t start | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=nostart` | One album didn’t start | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=mismatch` | The wrong files, when finishing an upload | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=songs` | Loose songs | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=badname` | Names that can’t be used | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=refusedmore` | Refused, the rarer reasons (this server turns away part of an album) | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=named` | The release you named | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=newartist` | Photos for artists new to the library | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=history` | Everything an earlier upload can say | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=phone` | On an iPhone or iPad | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=out` | Signed out during an upload | Shipped, `/upload`; choosing a library is new | Not placed |
| `#add?s=full` | The server is out of space | Shipped, `/upload`; choosing a library is new | Not placed |
| `#waiting` | Waiting on you | New | Not placed (the decision-queue draft) |
| `#waiting?s=gone` | Someone else decided first | New | Not placed (the decision-queue draft) |
| `#waiting?s=offer` | Someone wants to give you a library | New | Not placed (the decision-queue draft) |
| `#waiting?s=stuck` | An album stopped partway in | New | Not placed (the decision-queue draft) |
| `#waiting?s=open` | Opened from an email | New | Not placed (the decision-queue draft) |
| `#waiting?s=dropped` | The release an admin named didn’t go through | New | Not placed (the decision-queue draft) |
| `#waiting?s=fresh` | Needs a recent sign-in | New | Not placed (the decision-queue draft) |
| `#waiting?s=closed` | The upload was canceled | New | Not placed (the decision-queue draft) |
| `#waiting?s=none` | Nothing waiting | New | Not placed (the decision-queue draft) |
| `#waiting?s=offline` | No connection | New | Not placed (the decision-queue draft) |
| `#report` | Report a problem | New | Not placed |
| `#report?s=none` | No reports yet | New | Not placed |

## Sharing outside the group

| Address | What it shows | In the app today | Spec |
|---|---|---|---|
| `#shares` | Shared links | New | Not placed |
| `#shares?s=none` | No links yet | New | Not placed |
| `#shares?s=older` | After the server’s key was replaced | New | Not placed |
| `#shared/p1` | What someone sees who opens a link | Shipped, `/listen`; one player is new | Not placed |
| `#shared/p1?s=song` | Shared song | Shipped, `/listen`; one player is new | Not placed |
| `#shared/p1?s=notready` | One track isn’t ready | Shipped, `/listen`; one player is new | Not placed |
| `#shared/p1?s=busy` | Too many people listening | Shipped, `/listen`; one player is new | Not placed |
| `#shared/p1?s=paused` | Paused | Shipped, `/listen`; one player is new | Not placed |
| `#shared/p1?s=expired` | Expired | Shipped, `/listen`; one player is new | Not placed |
| `#shared/p1?s=offline` | No connection | Shipped, `/listen`; one player is new | Not placed |

## Running the server

| Address | What it shows | In the app today | Spec |
|---|---|---|---|
| `#members` | Members | Shipped, `/members` | Not placed |
| `#members?s=taken` | Username taken | Shipped, `/members` | Not placed |
| `#members?s=full` | No room for another member | Shipped, `/members` | Not placed |
| `#members?s=fresh` | Needs a recent sign-in | Shipped, `/members` | Not placed |
| `#members?s=last` | The last admin | Shipped, `/members` | Not placed |
| `#members?s=one` | Only you so far | Shipped, `/members` | Not placed |
| `#genres` | Genres | New | Groundwork |
| `#covers` | Covers and photos | Shipped, `/covers-and-photos` | Not placed |
| `#covers?s=updating` | Updating files | Shipped, `/covers-and-photos` | Not placed |
| `#setup/discogs` | Set up Discogs | Shipped, `/set-up` | Not placed |
| `#setup/discogs?s=dots` | Pasted the hidden dots | Shipped, `/set-up` | Not placed |
| `#setup/discogs?s=shape` | Not the right kind of value | Shipped, `/set-up` | Not placed |
| `#setup/discogs?s=refused` | The service said no | Shipped, `/set-up` | Not placed |
| `#setup/discogs?s=connected` | Already connected | Shipped, `/set-up` | Not placed |
| `#setup/discogs?s=fresh` | Needs a recent sign-in | Shipped, `/set-up` | Not placed |
| `#setup/spotify` | Set up Spotify | Shipped, `/set-up` | Not placed |
| `#setup/spotify?s=dots` | Pasted the hidden dots | Shipped, `/set-up` | Not placed |
| `#setup/spotify?s=shape` | Not the right kind of value | Shipped, `/set-up` | Not placed |
| `#setup/spotify?s=refused` | The service said no | Shipped, `/set-up` | Not placed |
| `#setup/spotify?s=connected` | Already connected | Shipped, `/set-up` | Not placed |
| `#setup/spotify?s=fresh` | Needs a recent sign-in | Shipped, `/set-up` | Not placed |
| `#streaming` | Streaming | Shipped, `/listening-volume` | Not placed |
| `#streaming?s=quiet` | Nothing streamed | Shipped, `/listening-volume` | Not placed |
| `#streaming?s=env` | The alert is set in the environment file | Shipped, `/listening-volume` | Not placed |
| `#settings` | Server settings | Shipped, `/server-settings` | Not placed |
| `#settings?s=bad` | A value was refused | Shipped, `/server-settings` | Not placed |
| `#settings?s=fresh` | Needs a recent sign-in | Shipped, `/server-settings` | Not placed |
| `#settings?s=stale` | Someone else changed it first | Shipped, `/server-settings` | Not placed |

## The rest

| Address | What it shows | In the app today | Spec |
|---|---|---|---|
| `#mail` | Emails | Shipped in part | Each spec takes the emails it sends |
| `#error` | When something is wrong | Shipped | Not placed |
| `#error?s=notfound` | Page not found | Shipped | Not placed |
| `#error?s=member` | A page only admins can open | Shipped | Not placed |
| `#error?s=offline` | No connection | Shipped | Not placed |
| `#error?s=out` | Signed out | Shipped | Not placed |
| `#messages` | Every message | In part | Each spec takes the messages it causes |
| `?as=member#map` | See it as a member who isn’t an admin | Mockup only | None |
| `#map` | All pages | Mockup only | None |

Add these before the `#` to see another version of any page: `?theme=night` or `?theme=day`, `?as=member` (someone who
isn't an admin), and `?libs=10` (many libraries).

Dialogs and menus have no address: Library settings, Create a library, Arrange, Edit details, Add to a library, the
"I bought this" menu, and the theme menu. Open them from the pages above.

## What the mockup fakes

- Nothing is saved. A reload puts everything back, and no request reaches a server.
- The albums, artists, songs, and covers are real. Genres, the dates music was added, play counts, stars, playlists,
  owners, buyers, members, and most edition notes are made up.
- Uploads, lookups, and progress are timed scenes.
- Songs on a shared page play silence, for as long as the real song lasts.
- Record stores added by an admin are samples, and "Yesterday & Today" has a placeholder address.
- A few controls only show a notice that says so.
- States appear because the address asks for them. The spec has to say what causes each one.

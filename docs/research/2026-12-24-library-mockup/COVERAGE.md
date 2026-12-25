# Coverage of the full mockup

Checked 2026-12-24 against the shipped web app (246 items) and the backlog, records, and specs. The first check found 131 items missing or unclear. All were graded again after the gap work: 112 are drawn and 19 are not. The two raw checklists stayed in the working folder. "Still not drawn after round 2", at the end, is the current list of what is missing.

## Not drawn

- S 23 Choosing disabled: still partly -- only the general busy-button rule in SYSTEM.md; the choose buttons are never shown off
- S 31 More albums held: still missing -- screen-reader line; searched "ready to upload" in app-more.js
- S 32 Album ready: still partly -- #add?s=ready has no .zip row; "a .zip file" shows only at #add?s=checking
- S 84 Refused, reason not here yet: still missing -- no refused row without a reason at #add?s=refused or ?s=refusedmore
- S 92 Compilation, still looking: still missing -- #add?s=newartist shows looking for one artist, never for several
- S 127 A chosen member left: still missing -- D.API_DETAILS.unknown_member is never rendered; searched app-more.js, app-pages.js, pages.js, builder.js
- S 155 Note failed after its row went: still missing -- no such notice; notes now live on the album page, so there is no list row to lose
- B spec Sign-in answer names an admin: still contradicts -- #login?s=sent and ?s=requested name no admin; #login?s=unknown names Geoff but says "We don’t recognize that address", when a setting is on
- B #60/#85 Include and exclude, query line, saved views: still partly -- #library/all Filters: one choice per filter, with chips for what is on; "is not" and saving exist only in smart playlists
- B #85 Catalog-number column in the list: still partly -- pages.js:112 index(): column heads, no catalog number; the number shows only on #album
- B #331 Admin searches the catalog and moves an album: still partly -- "Fix this album" and "Add to a library" on an album found by library search; no catalog search, and no move
- B #329 Stores ruled out are offered: still contradicts -- pages.js:177 HOWS and :211 list iTunes (and Amazon, which #329 does not name) as buy links and "How did you buy it?" choices
- B #428 Unstar an album no longer visible: still missing -- searched "favorite", "no longer", "unstar" in pages.js and app-more.js
- B #83 Unsupported FLAC at 176.4 kHz or above 768 kHz: still missing -- #add?s=refusedmore covers only below CD quality; searched kHz and sample rate
- B #248 Corrected key and albums that gave up: still missing -- #setup/discogs?s=connected says only to turn it on; searched "gave up", "without a cover"
- B #334 Per-member exceptions: still missing -- app-more.js:270 libDialog offers everyone or only the owner
- B #334 Retire a library: still missing -- libDialog has delete and change owner only
- B 0075 Replace decision for a better copy: still missing -- #add?s=refused says only "Already in this library"; searched replace, better copy, fuller
- B #120/#99 Curated photographs and credits link on error pages: still missing -- app-pages.js error(): text and buttons only (checked live at #error)

## Shipped app, item by item

1. Page loading. now drawn -- #messages "Loading"; SYSTEM.md loading rule
2. Page not found. drawn: #error?s=notfound; pages.js missing()
3. Page signed out. drawn: #error?s=out
4. Page unreachable. drawn: #error?s=offline, #error, #library?s=offline
5. List refresh failed. now drawn -- #messages "The change went through, but the list couldn’t be refreshed"
6. Recent sign-in needed. drawn: parts.js freshBox
7. Refused, forbidden. folded: #error?s=member (admin-only page); no write-refusal notice
8. Refused, not_found. folded: pages.js missing() "Not found"
9. Refused, conflict. folded: parts.js staleBox "Your change wasn't saved"
10. Refused, invalid_request. folded: field errors and staleBox
11. Refused, unavailable. now drawn -- #messages "A change that didn’t go through"; SYSTEM.md failed-change rule
12. Member, 640 px and up. drawn: nav.js member header
13. Admin, 640 px and up. drawn: nav.js name menu; #streaming for members' connections
14. Phone. drawn: nav.js phone menu
15. Current page. drawn: nav.js aria-current
16. Theme. drawn: nav.js "Dark theme" toggle
17. Account not known. folded: shows as member header
18. Sign-out failed. now drawn -- #messages, Sign out under "A change that didn’t go through"
19. Intro. drawn: #add intro and "What you can upload"
20. Intro, iPhone and iPad. drawn: #add?s=phone
21. Drop target. drawn: #add drop target
22. Choose, iPhone and iPad. drawn: #add?s=phone
23. Choosing disabled. still partly -- only the general busy-button rule in SYSTEM.md; the choose buttons are never shown off
24. Drag cover. drawn: #add?s=over
25. Empty. folded: #add with drop target and facts, no "No albums yet"
26. Signed out mid-page. drawn: #add?s=out
27. Nothing uploaded, not FLAC. drawn: #add?s=wrong
28. Nothing uploaded, other reason. now drawn -- #add?s=nothing; #messages "Choosing files"
29. One album failed to start. now drawn -- #add?s=nostart
30. The run failed. now drawn -- #add?s=nothing
31. More albums held. still missing -- screen-reader line; searched "ready to upload" in app-more.js
32. Album ready. still partly -- #add?s=ready has no .zip row; "a .zip file" shows only at #add?s=checking
33. Loose files ready. folded: #add?s=ready "Loose songs" card, always offered
34. Row menu. now drawn -- #add?s=ready row menu (app-more.js APP_MENUS.up)
35. Source question. drawn: #add?s=ready
36. Own source for one album. now drawn -- #add?s=ready row menu, source for one album (form source1)
37. Source, Paid download. drawn: #add?s=ready bought -> store field
38. Source, Other. now drawn -- #add?s=ready with "Something else": Note, "Say where the music came from." (checked live)
39. Source missing. drawn: #add?s=ready submit error
40. Bad store link. now drawn -- #messages "Saying where music came from"
41. Unlisted music names. drawn: #add?s=names
42. Separate track names. now drawn -- #add?s=songs: a row of names per track, "Upload 3 songs"
43. Artist error. now drawn -- #add?s=badname; #messages (too long and bad characters)
44. Album error. now drawn -- #messages
45. Track title error. now drawn -- #messages "Naming an album or a song": blank and bad characters; the too-long line is not shown, but the artist’s is
46. Year error. now drawn -- #add?s=badname; #messages
47. Actions. now drawn -- #add?s=songs: a row of names per track, "Upload 3 songs"
48. Starting. now drawn -- SYSTEM.md busy-button rule; #messages "When something takes a moment"
49. Overall, sending. now drawn -- #add?s=sending
50. Overall, done. drawn: #add?s=done
51. Several need you. folded: "Needs you" section replaces the alert
52. Keep awake. drawn: #add?s=sending
53. Earlier fold. folded: "Earlier" list, no count
54. Earlier, in the library. drawn: #add Earlier rows; "with n of m" not on row (album page)
55. Earlier, cancelled. now drawn -- #add?s=history
56. Earlier, expired. now drawn -- #add?s=history
57. Earlier, refused. now drawn -- #add?s=history
58. Uploading. drawn: #add?s=sending
59. Waiting to send. drawn: #add?s=sending
60. Stopped. drawn: #add?s=stopped
61. Paused. drawn: #add?s=paused (no total MB)
62. Paused, wrong files. now drawn -- #add?s=mismatch
63. Checking. drawn: #add?s=checking
64. Checking a .zip. folded: #add?s=checking "a .zip file / Checking the files"
65. Check unfinished. drawn: #add?s=trouble
66. Matching. drawn: #add?s=checking
67. Slow. drawn: #add?s=trouble
68. Lookup unavailable. drawn: #add?s=trouble
69. Not found. drawn: #add?s=nomatch + Decide dialog
70. Not found, fold open. now drawn -- #add?s=nomatch: fix-the-names advice and "Look it up again"
71. Unlisted form. drawn: Decide -> isn't published (app-more.js moves)
72. Unlisted form error. now drawn -- #add?s=nomatch form; #messages "Naming an album or a song"
73. Row action failed. now drawn -- SYSTEM.md failed-change rule; #messages
74. Found. drawn: #add?s=checking
75. Found, incomplete. drawn: #add?s=checking
76. Unlisted, going in. folded: "{album} is being added." notice / "Being added to {library}"
77. In the library. drawn: #add?s=done
78. In the library, incomplete. folded: album page "18 of 20 songs"; row itself says only "In library"
79. Missing tracks. folded: album page shows "Missing" track rows
80. Refused, some tracks. drawn: #add?s=refused
81. Refused, tracks shown. drawn: #add?s=refused details
82. Refused, whole upload. drawn: #add?s=refused, ?s=full
83. Duplicate. drawn: #add?s=refused
84. Refused, reason not here yet. still missing -- no refused row without a reason at #add?s=refused or ?s=refusedmore
85. No names yet. now drawn -- #add?s=checking "Reading the names from the files"
86. Looking. now drawn -- #add?s=newartist "Looking for a photo of Gorillaz, who are new to this library."
87. Photo found. now drawn -- #add?s=newartist
88. Unlisted music. folded: #add?s=picture "No photo of" panel
89. No photo, cover stands in. drawn: #add?s=picture "No photo of"
90. No photo, no cover. now drawn -- #add?s=newartist, Shed Demos: no cover or photo yet, Add a cover, Add a photo (shown for unpublished music only)
91. Compilation. now drawn -- #add?s=newartist "3 artists on this album are new to this library"
92. Compilation, still looking. still missing -- #add?s=newartist shows looking for one artist, never for several
93. Compilation, some without. now drawn -- #add?s=newartist, open panel "No photo of Vince Taylor"
94. Change cover. drawn: album page Change the cover (app-more.js picDialog)
95. No panel. folded: row without panel
96. Photo picker. drawn: picDialog / picPanel
97. Cover picker. drawn: #add?s=picture, picDialog
98. Choices. now drawn -- #album cover dialog, #add?s=picture
99. In use. now drawn -- "In use now" in the picture dialog, #artist/Gorillaz (checked live)
100. Still searching. now drawn -- #artist/Gorillaz?s=looking
101. Nothing found. now drawn -- picture dialog "dubplate found no pictures"; #add?s=picture "No photo of Kíla". Cancel stands in for "Keep the album cover"
102. Upload your own. now drawn -- #add?s=picture and the picture dialog: formats and 500 × 500
103. Own picture refused, wrong format. now drawn -- #messages "Choosing a picture"
104. Own picture refused, over 10 MB. now drawn -- #messages "Choosing a picture"
105. Own picture refused, too complex. now drawn -- #messages "Choosing a picture"
106. Own picture refused, under 500 × 500. now drawn -- #messages "Choosing a picture"
107. Choice failed. now drawn -- SYSTEM.md failed-change rule; #messages "A change that didn’t go through"
108. Saving. now drawn -- SYSTEM.md busy-button rule; #messages "When something takes a moment"
109. Set up Discogs. drawn: #setup/discogs
110. Set up Spotify. drawn: #setup/spotify
111. Copy the address. drawn: #setup/spotify copy, "Copied."
112. Token already saved. drawn: #setup/*?s=connected Remove token / Disconnect
113. Old sign-in. drawn: #setup/*?s=fresh
114. Refused by discogs. drawn: #setup/discogs?s=refused
115. Refused by spotify. drawn: #setup/spotify?s=refused
116. Dots pasted. drawn: #setup/*?s=dots
117. Wrong shape. drawn: #setup/*?s=shape
118. Save failed. now drawn -- SYSTEM.md failed-change rule; #messages "A change that didn’t go through"
119. Saving. now drawn -- SYSTEM.md busy-button rule; #messages "When something takes a moment"
120. Connected. drawn: app-more.js "{name} is connected." and sources turned on
121. Page. drawn: #playlists
122. Own playlist, only you. drawn: #playlists "Only you can see it"; Share on playlist page
123. Own playlist, with editors. drawn: #playlists
124. Editors panel. drawn: builder.js/pages.js Share panel
125. Saving editors. now drawn -- SYSTEM.md busy-button rule; #messages "When something takes a moment"
126. Save failed. now drawn -- #messages, Save a playlist and "Signed out partway through"
127. A chosen member left. still missing -- D.API_DETAILS.unknown_member is never rendered; searched app-more.js, app-pages.js, pages.js, builder.js
128. Playlist gone. folded: pages.js missing()
129. Editors saved. drawn: "Saved who can see and edit it."
130. No other members. now drawn -- #messages "There are no other members yet."
131. None of your own. now drawn -- #playlists?s=none
132. None shared. now drawn -- #playlists?s=none
133. Shared playlist. drawn: #playlists Shared with you; Stop editing on playlist page
134. Leave, confirm. drawn: builder.js Stop editing dialog
135. Leaving. now drawn -- SYSTEM.md busy-button rule; #messages "When something takes a moment"
136. Leave failed. now drawn -- SYSTEM.md failed-change rule; #messages "A change that didn’t go through"
137. Left. drawn: "You no longer edit {name}."
138. Page, member. folded: #library/all?by= "Music you added"; notes on album page
139. Page, admin, Added by you. folded: #library/all "Added by" filter
140. Page, admin, All albums. folded: #library/all
141. Admin rights lost. folded: #error?s=member
142. Album row, yours. now drawn -- #album, From
143. Album row, another member’s. now drawn -- #album, From
144. Date. drawn: album page and lists
145. No cover. drawn: cover art fallback (pages.js)
146. Row without a note. drawn: album page "Add a note"
147. Row with a note. drawn: album page note + Edit note
148. Note form. now drawn -- #album/f1483df7 note form: "put “Added by Mara.” after it"
149. Note form, admin on another’s album. now drawn -- #album/f1483df7 as admin: Edit note, "Mara sees your change." (checked live)
150. Note form, existing note. folded: save empty removes (no Remove note button, no hint saying so)
151. Note near the limit. now drawn -- #album/f1483df7 note form counter "n of 500 characters"
152. Note too long. now drawn -- #album/f1483df7: a 520-character note is refused at the field (checked live; pages.js:392)
153. Saving a note. now drawn -- SYSTEM.md busy-button rule; #messages "When something takes a moment"
154. Note failed. now drawn -- #messages "Your note wasn’t saved. Try again."
155. Note failed after its row went. still missing -- no such notice; notes now live on the album page, so there is no list row to lose
156. Note saved. drawn: "Saved your note about X."
157. Note removed. drawn: "Removed your note about X."
158. First read of a list. now drawn -- #messages "Loading"; SYSTEM.md loading rule
159. Refreshing. folded: filtering is instant
160. List failed. folded: #library?s=offline
161. No match. drawn: pages.js "Nothing in ... matches."
162. Empty. now drawn -- #messages "You haven’t added any music yet." with Add music
163. More to show. folded: whole list rendered
164. Show more failed. folded: no paging
165. Admin, items waiting. drawn: nav.js count
166. Admin, none waiting. drawn: nav.js
167. Member. drawn: name menu Report a problem
168. On Report a problem. drawn: nav.js aria-current
169. Not found. drawn: #add?s=nomatch; Ask an admin in Decide
170. Fold open. now drawn -- #add?s=nomatch: fix-the-names advice and "Look it up again"
171. Checking the address. now drawn -- SYSTEM.md busy-button rule; #messages "When something takes a moment"
172. Release refused, not a link. drawn: app-more.js refuse err_not_link
173. Release refused, no release. now drawn -- #messages "Naming a release"
174. Release refused, weak match. now drawn -- #messages "Naming a release"
175. Release refused, already held. now drawn -- #messages "Naming a release"
176. Release refused, MusicBrainz down. now drawn -- #messages "Naming a release"
177. Release refused, track count. now drawn -- #messages "Naming a release"
178. Looking up the named release. drawn: #add?s=asked
179. Named release holds. now drawn -- #add?s=named
180. Named release dropped. now drawn -- #add?s=named
181. Ask form. drawn: Decide -> Ask an admin
182. Ask refused. now drawn -- #messages "Deciding and reporting"
183. Waiting for an admin. drawn: #add?s=asked
184. Handed back. drawn: #add?s=back
185. Not added. drawn: #add?s=back
186. Admin named the release. now drawn -- #add?s=history
187. Admin added it as unlisted. now drawn -- #add?s=history
188. Files not kept. now drawn -- #add?s=history
189. Ask, with a note. drawn: mail/ask
190. Ask, no note. folded: same template
191. Ask, one track. folded: same template
192. Link followed. now drawn -- #waiting?s=open, linked from #mail/ask
193. List. drawn: #waiting
194. Empty. drawn: #waiting?s=none (no mention of the email)
195. Ask row. drawn: #waiting
196. Ask row, dropped release. now drawn -- #waiting?s=dropped
197. Report row. drawn: #waiting
198. Ask open, nothing chosen. drawn: #waiting Decide dialog
199. Name the release. drawn: Decide -> published; Search MusicBrainz
200. Name the release, checking. now drawn -- SYSTEM.md busy-button rule; #messages "When something takes a moment"
201. Name the release, track count refused. now drawn -- #messages "Naming a release"
202. Name the release, other refusals. now drawn -- #messages "Naming a release"
203. Add to Unlisted music. drawn: Decide -> not published
204. Unlisted, blank artist. drawn: names error
205. Hand it back. drawn: Decide -> Hand it back
206. Hand back, no note. drawn: Q.err_back_note
207. Don’t add it. drawn: Decide -> Don't add it
208. Don’t add, no note. drawn: Q.err_reject_note
209. Don’t add, confirm. drawn: confirm dialog
210. Done, release named. drawn: notice
211. Done, unlisted. drawn: notice
212. Done, handed back. drawn: notice
213. Done, not added. drawn: notice
214. Closed, another admin was first. drawn: #waiting?s=gone
215. Closed, cancelled. now drawn -- #waiting?s=closed
216. Closed, files gone. now drawn -- #messages "Deciding and reporting"
217. Old sign-in. now drawn -- #waiting?s=fresh
218. Report open. drawn: Answer dialog; Move folded into Fix this album
219. Answer missing. drawn: Q.err_answer_note
220. Done, answered. drawn: notice
221. Done, dismissed. drawn: notice
222. Not an admin. folded: #waiting member view shows only their own items
223. Before a search. folded: library search, album page More -> Fix this album
224. Results. folded: library search
225. No match. folded: library no-match
226. Fix open. folded: fixalbum dialog
227. Change the release. drawn: app-more.js fixalbum (no "matches this release now" line)
228. Change the release, refused. now drawn -- #messages "Naming a release"
229. Move. folded: album "Add to a library" / libraries replace two collections
230. Move refused. folded: no Unlisted collection to move out of
231. Still updating. now drawn -- #messages "Deciding and reporting"
232. Updating files. now drawn -- #messages "Updating the files, 7 of 20"; #covers?s=updating
233. Done, release changed. drawn: "Saved. dubplate is updating the files of X."
234. Done, moved. folded: add-to-library notices
235. Before a search. drawn: #report
236. Results. drawn: #report (8 results, not 25)
237. No match. drawn: app-more.js "No albums match"
238. Form open. drawn: #report form
239. Nothing chosen. drawn: "Choose what's wrong."
240. Album gone. now drawn -- #messages "Deciding and reporting"
241. Reported twice. now drawn -- #messages "Deciding and reporting"
242. Your reports, none. drawn: #report?s=none
243. Sent. drawn: notice
244. Your report, open. drawn: #report
245. Your report, answered. drawn: #report
246. Your report, dismissed. drawn: #report

## Backlog, records, and specs: first check

Where the second check below names the same item, the second check holds.



### Sign-in
- drawn: #335 masked "Sign in as g***@" -- #confirm
- drawn: #335 lockup on link page (mark + group name; no "dubplate" wordmark, same as #login, per SYSTEM.md door) -- #confirm
- not visible: #352 second link / Back -- behaviour
- drawn: #151 network failure alert + retry -- #confirm?s=offline
- drawn: 0082 link with no token -- #confirm?s=missing
- CONTRADICTS: spec: same answer and names admin; never "isn't a member" -- #login?s=requested,sent name no admin; #login?s=unknown (behind UNKNOWN_ADDRESS_ANSWER setting) says address not recognized
- not visible: #418 title type sizes -- styling
- left out: FORBIDDEN password / device list 0054 -- not drawn

### Header and navigation
- drawn: #387 phone header mark 44px (min-h-11, wordmark beside) -- nav.js
- not visible: #465 hover only on hover devices -- CSS
- not visible: #459 menu hover tint/fade -- CSS
- drawn: #334 "Your music" among libraries -- nav.js, #library
- drawn: #335 scheme toggle 44px -- nav.js, system.css .nav-swap

### Library
- MISSING: #60/#85 include/exclude, query line, saved views (facet dropdowns, live state partly drawn) -- #library/all filters, pages.js
- MISSING: #85 Grid/List drawn with column heads; no catalog-number column -- pages.js index()
- drawn: #85 phone grid -- #library
- drawn: #334 library description -- #library
- drawn: #334 Your music incl empty -- #library
- left out: #456/#410 short search (known) -- -
- drawn: #99 empty library (curated photos optional, not used) -- #library?s=empty
- MISSING: #331 admin searches catalog rows and moves album (only "Fix this album" and "Add to a library") -- app-more.js
- left out: IDEAS Library health -- -
- left out: IDEAS Requests/wishlist -- -
- left out: IDEAS on repeat / favorites -- -
- left out: FORBIDDEN public library -- not drawn
- left out: FORBIDDEN download all -- not drawn
- left out: FORBIDDEN find/fetch -- not drawn
- left out: FORBIDDEN joined servers -- not drawn

### Album
- drawn: #332 supporters -- #album, pages.js ledger()
- drawn: #332 "I bought this" + how + https link -- #album, ledger(), buylink dialog
- drawn: #332 generated mark (round, one initial) -- ledger() mark()
- drawn: #329/#332 buy link order (no mail-order link drawn; Mirlo/HDtracks/Subvert order known) -- pages.js byPayout, stores.js
- drawn: #332 Bandcamp search fallback -- #album
- CONTRADICTS: #329 not 7digital/iTunes/Discogs: iTunes Store drawn as link and "How did you buy it?" choice (also Amazon) -- pages.js HOWS, stores.js
- drawn: #329 artist website apart (first row of list) -- #album, #artist
- not visible: #366 host check -- server
- drawn: #329 no store links / one link -- #album (website + search)
- drawn: #85 catalog line (format open; no track count/year) -- #album
- drawn: #364 missing tracks ("18 of 20 songs" + Missing rows, not the spec line) -- #album
- MISSING: #442/#423 note shows no writer; no admin edit; no note field error -- #album, pages.js
- MISSING: #457 admin hint that member sees change ("Added by you" is drawn; no admin note edit) -- #album
- left out: unknown adder (known) -- -
- drawn: #333/0080 old cover still in files -- setpic dialog
- drawn: #372 no cover (written sleeve) -- #library, #album
- MISSING: #428 unstar an album no longer visible -- searched unstar/no longer see
- drawn: Report a problem album/track -- #album More menu, #report
- left out: IDEAS local record store -- -
- left out: #93 web player -- not drawn
- left out: FORBIDDEN removed member's note -- not drawn

### Artist
- drawn: #329 artist website -- #artist/Gorillaz
- CONTRADICTS: 0066 photo control: admin only; first bringer gets none -- pages.js artist(), NAV_ADMIN
- left out: #367 two same-name artists (known) -- -
- MISSING: 0069 photo still being looked for (no-photo drawn at #add?s=picture) -- findingLead/searchingLead unused

### Playlists
- drawn: a private playlist from a shared library's music (Geoff, 2026-12-24) -- Edit details "Who can see it"; lock and "Only you" on the shelf; "Not found" for everyone else
- drawn: #449 blank name refusal -- builder.js/app-more.js pledit
- drawn: #449 same names told apart (owner names; auto-numbered) -- #playlists
- drawn: #447 stale save refused -- builder.html?p=homer&stale=1
- drawn: #432 viewer role -- builder.html
- drawn: 0092 editors vs owner -- builder.html
- drawn: #447 editor leaves -- builder.html "Stop editing"
- left out: #431 hidden songs (known) -- -
- left out: #448/#430 limits (known) -- -
- drawn: 0092 "Public" = members ("Everyone in this library") -- builder.js share panel
- not visible: 0091 re-added editor -- server
- not visible: #453 small row art -- performance
- not visible: #439 focus = hover -- CSS
- drawn: smart playlists (see conflict 1) -- #smart/*
- left out: FORBIDDEN playlist public link -- not drawn

### Add music
- drawn: #188 MusicBrainz link field -- #add?s=nomatch, #waiting
- drawn: #466 "I bought the download" -- app-more.js WHENCE
- drawn: #329/#83 store field https placeholder -- app-more.js, shown when bought
- MISSING: #240/#273 bad store link caught at field before upload (no refusal in upload submit) -- app-more.js
- drawn: #334 choose library / send between with approval -- #add?s=ready, #add?s=approval, Add to a library
- drawn: #362 "All done" -- #add?s=done
- drawn: #364/#365 incomplete -- #add?s=checking, #album
- drawn: 0075 "Already in this library" -- #add?s=refused
- drawn: 0078 one bad track refuses; separate songs -- #add?s=refused, ready
- drawn: #83 Unlisted wording (renamed per SYSTEM.md), no Navidrome -- #add
- drawn: #83 rewrite strings -- #add states
- MISSING: #83 unsupported-flac message for 176.4 / >768 kHz (no sample-rate refusal at all) -- searched sample rate, 24-bit, export
- MISSING: #288 conflict line (space and too-large drawn at ?s=full) -- searched conflict
- drawn: #293 cancel / sign in again / waiting lines -- #add?s=out, notices
- drawn: #241 refused stays until dismissed -- #add?s=refused
- not visible: #242 SR announcement -- a11y
- not visible: #292 first read fails -- behaviour
- not visible: #264/#308 sign-out clears -- behaviour
- not visible: #458 long name wraps -- CSS
- MISSING: #224 invisible-character name refused -- no state; searched need()/invisible
- left out: #270 Android picker (known) -- -
- drawn: #95 non-FLAC refusal -- #add?s=wrong
- drawn: #271 correct names before sending -- #add?s=names
- MISSING: #269/#289 duplicate loose names and wrong re-pick messages -- searched same name/wrong files; #add?s=paused only asks for same files
- MISSING: #307 hint saying what names a matched upload got -- #add?s=done, Earlier
- MISSING: #460 refused-at-last-step state distinct -- no such state found
- drawn: #290 history shortened -- #add "See all"
- not visible: #363 switch fades while saving -- styling
- not visible: #419/#411 file input, sleeve grain -- styling
- not visible: #268 sleeve print -- styling
- not visible: #309 gutter 32px -- styling
- drawn: #373 extra files stated -- #add "What you can upload"
- drawn: 0071 voice (rule says "the library", see conflict 9) -- #add
- drawn: IDEAS MusicBrainz add then recheck -- #add?s=nomatch
- left out: FORBIDDEN partial accept -- not drawn

### Covers and photos
- MISSING: 0066 picker says who may change -- picDialog
- CONTRADICTS: #313 picker offers Discogs though it is off/not set up; no linked "Data provided by Discogs" credit -- app-more.js picGrid labels
- drawn: #318 change announced -- notices "Saved the cover/photo"
- MISSING: #286/#226 too-large picture refusal (string exists in copy.js, no state shows it) -- pickpic only notices
- drawn: 0061 fresh sign-in -- #setup/discogs?s=fresh
- drawn: #279 refused vs wrong shape -- #setup ?s=refused,shape
- drawn: #258 Remove token -- #setup connected (key-list failure not drawn)
- MISSING: #248 corrected key: what happens to albums that gave up -- #setup
- not visible: #247 focus -- behaviour
- not visible: #246 Save not locked -- behaviour
- drawn: #278 terms list -- #covers
- drawn: #275 shared icons -- #covers
- not visible: #283 non-https credit -- no credit link state
- left out: #221 TIDAL/Apple -- not drawn
- drawn: #249 Use this cover live -- picker
- drawn: 0069 one cover for all -- picker

### Members
- drawn: #81 (you), no Remove -- #members
- drawn: #464 make admin -- #members More
- drawn: #74 cap, both ways out -- #members?s=full
- MISSING: #155 Demote/Remove busy state -- searched busy/loading
- left out: #155 lose right (undecided, no answer) -- -
- not visible: #151 focus -- behaviour
- drawn: #396/#400 what ends and returns -- remove dialog
- drawn: #334/#90 reassign library -- remove dialog, library settings owner
- drawn: #82/#437 confirm dialog -- app-more.js sure()
- not visible: #413-415 styling -- CSS
- drawn: #449 same-name members (email, username) -- #members
- left out: IDEAS profile pictures -- -

### Connect
- drawn: #334 choose library -- #connect
- drawn: #383 fresh sign-in -- #connect?s=fresh
- MISSING: #386 cap 1 wording (template would read "1 connections"); cap 0 not reachable -- app-pages.js connect()
- MISSING: #386 refused removal line -- unconnect
- drawn: #386 refused/blank name, copy label (blank and copy only) -- #connect?s=name
- drawn: #385 unreadable password -- #connect?s=restored
- not visible: #398 lockout help (conditional; task signin-key re-keys the limit) -- -
- drawn: #463 admin list reachable (renamed Streaming) -- #streaming
- not visible: #412/#413 type -- styling

### Streaming
- drawn: #463 notice points to right page -- #mail/streaming
- drawn: 0087 share links own source -- #streaming "Shared links" row
- not visible: #404 album size -- server
- not visible: #412/#415 fields -- styling
- left out: FORBIDDEN naming tracks -- not drawn

### Server settings
- drawn: #80 Save outline/solid -- #settings
- drawn: #79 result near row -- #settings notice
- drawn: #82 plain label + env name; empty list -- #settings
- drawn: #155 error at field -- #settings?s=bad
- drawn: #150 refused/signed-out/unreachable -- #settings?s=bad, #error?s=out,offline
- drawn: #74 cap sensitive -- #settings
- drawn: #336/0078 incomplete switch off -- #settings
- drawn: 0070 no command line (some values env-only) -- #settings "Set on the server"
- not visible: #412 mono size -- styling
- drawn: IDEAS test email -- #settings
- left out: IDEAS scheduled backup -- -

### Library settings
- drawn: #334 name/description/who sees, stale refusal -- Library settings, #library?s=stale
- MISSING: #334 per-member exceptions -- libDialog
- MISSING: #334 retire (delete and hand over are drawn and confirmed/offered) -- libDialog
- drawn: #334 approve/decline, sender sees -- #waiting, #add?s=approval
- left out: #190 formats (known) -- -
- left out: #334/0081 folder layout (known) -- -
- drawn: #90 owner shown/changeable -- libDialog Owner
- not visible: #446 private covers -- server
- left out: FORBIDDEN Public choice -- not drawn

### Share page
- CONTRADICTS: spec: buy links under album rules; share page has only "Look on Bandcamp" (no artist site or other stores) -- app-pages.js shared()
- drawn: #445 busy -- #shared/p1?s=busy
- drawn: 0088 paused + resume once -- #shared ?s=paused, #shares
- drawn: #396/0094 expired etc. -- #shared ?s=expired
- drawn: 0088 not ready -- #shared ?s=notready
- MISSING: #401/0093 member's list may miss some links -- #shares; searched "listed"
- left out: #395 link limit (known) -- -
- drawn: end date 7 default, 30 max -- shareDialog
- not visible: #418 type -- styling
- left out: FORBIDDEN download/lossless/multi/never -- not drawn

### Queue and reports
- drawn: #188 queue held albums -- #waiting
- drawn: #188 MB link both views -- #waiting, #add?s=nomatch
- MISSING: 0075 replace decision for better copy -- searched replace/better copy
- drawn: report a problem + outcome -- #report, #waiting
- drawn: #358 stuck album on web -- #waiting
- MISSING: #333 admin starts/sees rewrite (only a passing "updating the files" notice) -- Fix this album
- not visible: #441/#440 contrast -- styling

### Emails
- drawn: #463 streaming notice -- #mail/streaming
- MISSING: #75 removing/demoting admin notice (only "made Ana an admin" drafted) -- #mail/admin
- drawn: #74 cap email -- #mail/cap
- CONTRADICTS: #83/0037 refused email words differ from upload page ("2 of the 10 tracks in..." vs "2 of 10 tracks are damaged") -- #mail/refused, #add?s=refused
- MISSING: spec :275 admin also gets paused-link notice -- #mail/paused is to sharer only
- drawn: #334 owner told, sender answered (no decline sample) -- #mail/request, answer
- MISSING: #358 stuck-album email leads to fix page -- #mail has none
- left out: IDEAS weekly email -- -

### Errors
- MISSING: #452 after session ends, show who is signed in now -- #error?s=out; searched "signed in"
- not visible: #444 sign-out stays -- behaviour
- not visible: #155 no double retry -- behaviour
- MISSING: #120/#99 curated photographs + credits page link -- #error; no image or credits link

### Everywhere
- not visible: #465 hover/press -- CSS
- not visible: #439 focus change -- CSS
- not visible: #437/#82 dialog tie (heading drawn) -- a11y
- not visible: #440 busy label contrast -- CSS
- not visible: #441 night contrast -- CSS
- drawn: #442 field error under, red border -- app-more.js refuse()
- drawn: #415/#414 field shape -- field()
- not visible: #417/#413/#412 spacing/type -- CSS
- not visible: #416 autofill -- markup
- not visible: #316 keyline/frame -- CSS
- not visible: #57 sleeve/44px -- CSS
- not visible: #306 reduced motion (css/app.css uses no-preference; not fully checked) -- CSS
- drawn: 0029 words -- all pages
- drawn: 0071 lowercase dubplate -- all pages
- left out: FORBIDDEN commands/secret manager 0070 -- not drawn

Totals: 208 items; drawn 100, not visible 41, left out 31, missing 30, contradicts 6

## Backlog, records, and specs: second check

- spec Sign-in answer names an admin: still contradicts -- #login?s=sent and ?s=requested name no admin; #login?s=unknown names Geoff but says "We don’t recognize that address", when a setting is on
- #60/#85 Include and exclude, query line, saved views: still partly -- #library/all Filters: one choice per filter, with chips for what is on; "is not" and saving exist only in smart playlists
- #85 Catalog-number column in the list: still partly -- pages.js:112 index(): column heads, no catalog number; the number shows only on #album
- #331 Admin searches the catalog and moves an album: still partly -- "Fix this album" and "Add to a library" on an album found by library search; no catalog search, and no move
- #329 Stores ruled out are offered: still contradicts -- pages.js:177 HOWS and :211 list iTunes (and Amazon, which #329 does not name) as buy links and "How did you buy it?" choices
- #442/#423 Note’s writer, admin edit, field error: now drawn -- #album/f1483df7: "Added by Mara.", Edit note as admin, too-long error at the field (checked live). Whose name shows after an admin’s edit is still undecided in the backlog
- #457 Admin hint that the member sees the change: now drawn -- #album/f1483df7 note form "Mara sees your change." (checked live)
- #428 Unstar an album no longer visible: still missing -- searched "favorite", "no longer", "unstar" in pages.js and app-more.js
- 0066 Photo control for the first bringer: now drawn -- pages.js:214; as a member the control shows for some artists and not others (checked live)
- 0069 Artist photo still being looked for: now drawn -- #artist/Gorillaz?s=looking
- #240/#273 Bad store link caught at the field: now drawn -- #messages "Saying where music came from"
- #83 Unsupported FLAC at 176.4 kHz or above 768 kHz: still missing -- #add?s=refusedmore covers only below CD quality; searched kHz and sample rate
- #288 Conflict line: now drawn -- #add?s=refusedmore "A file changed while it was uploading"
- #224 Invisible-character name refused: now drawn -- #add?s=badname; #messages
- #269/#289 Duplicate loose names, wrong files chosen again: now drawn -- #add?s=refusedmore "Two files have the same name"; #add?s=mismatch
- #307 What names a matched upload got: now drawn -- #add?s=done
- #460 Refused at the last step: now drawn -- #add?s=refusedmore "It passed every check, but the last step failed"
- 0066 Picker says who may change a picture: now drawn -- #album cover dialog
- #313 Discogs offered while off; no credit: now drawn -- app-more.js PICS and picGrid follow the Discogs setup and show "Data provided by Discogs"; the link goes to the Discogs home page, not the picture’s page
- #286/#226 Too-large picture refused: now drawn -- #messages "Choosing a picture"
- #248 Corrected key and albums that gave up: still missing -- #setup/discogs?s=connected says only to turn it on; searched "gave up", "without a cover"
- #155 Demote and Remove busy: now drawn -- #messages busy Remove; SYSTEM.md busy-button rule
- #386 Cap of 1 wording: now drawn -- app-pages.js connect() uses plural()
- #386 Refused removal line: now drawn -- SYSTEM.md failed-change rule; #messages
- #334 Per-member exceptions: still missing -- app-more.js:270 libDialog offers everyone or only the owner
- #334 Retire a library: still missing -- libDialog has delete and change owner only
- spec Share page buy links under album rules: now drawn -- #shared/p1: artist’s website, Search Bandcamp, Search Qobuz
- #401/0093 List may miss some links: now drawn -- #shares?s=older
- 0075 Replace decision for a better copy: still missing -- #add?s=refused says only "Already in this library"; searched replace, better copy, fuller
- #333 Admin starts and sees a rewrite: now drawn -- #covers "Update the files", #covers?s=updating
- #75 Email when an admin is removed or demoted: now drawn -- #mail/unadmin
- #83/0037 Refused email words match the page: now drawn -- #mail/refused and #add?s=refused both say "2 of 10 tracks"
- spec :275 Admins told of a paused link: now drawn -- #mail/pausedadmin
- #358 Stuck-album email: now drawn -- #mail/stuck to #waiting?s=stuck
- #452 Who is signed in now: now drawn -- #messages "You’re signed in as Geoff. Select Save again to finish."
- #120/#99 Curated photographs and credits link on error pages: still missing -- app-pages.js error(): text and buttons only (checked live at #error)

## Still not drawn after round 2

A refused row with no reason. A compilation while the server is still looking. A chosen member who left. The sign-in answer that names an admin. "Is not" filters outside smart playlists. A catalog-number column. An admin's search of every library, and moving an album. iTunes and Amazon as answers to "How did you buy it?". Taking a star off an album you can no longer see. A FLAC with an unsupported sample rate. A corrected Discogs key. Exceptions for one member. Retiring a library. Choosing between a better copy and the one you have. A .zip in the upload list. The curated photos on error pages.

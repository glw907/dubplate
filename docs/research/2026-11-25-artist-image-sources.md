# Artist image sources: what the pavilion fill learned

This note records what the workstation learned on 2026-11-24 while filling artist photos for the pavilion
Navidrome library. dubplate backlog #187 builds from it. dubplate has to solve the same problem as a designed part
of its catalog, not as a side helper (Geoff, 2026-11-25).

The pavilion design is the workstation spec `docs/specs/2026-11-24-artist-photos-design.md` in
`glw907/workstation`. It's a stdlib Python helper that writes `<mbid>.<ext>` files into Navidrome's
`ArtistImageFolder`, after each import and once a month. Read that spec for the full source chain, the file
checks, and the failure table. This note keeps the parts that carry over to dubplate.

## The gap

Of the 245 artists in the library with the artist or album-artist role and a MusicBrainz ID, 26 had no image,
216 had a Deezer image, and 3 had an `artist.*` file in an album folder. Most of the artists without an image
are compilation track artists or featured guests. They have no folder of their own, so no folder image can ever
reach them. Every one of them carried a MusicBrainz ID, which is the key every reliable source hangs from.

Deezer matches artists by name, and its matches for short or common names are often wrong. Its search returns 4
exact-name artists for "Jessy", 3 for "Valentina", 2 for "Lambda", and 1 for "Plexus". For Jessy, the right one
was the fourth result.

## Sources, by how often they filled a gap

These counts come from probes of the missing artists. Wikidata and Bandcamp ran on 139 artists, Discogs on the
91 those two missed, and the rest on the 37 still missing after Discogs.

| Order | Source | Reached by | Filled | Access |
| --- | --- | --- | --- | --- |
| 1 | Discogs artist `primary` image | MusicBrainz `discogs` link | 54 of 77 checked | API, personal token |
| 2 | Wikidata `P18` through Commons `Special:FilePath` | MusicBrainz `wikidata` link | 42 of 139 | API, no key |
| 3 | Bandcamp `og:image` | MusicBrainz `bandcamp` link | 16 of 139 | page scrape |
| 4 | Apple Music artist page `og:image` | iTunes Search API by name | 10 of 37 | API for the search, scrape for the image |
| 5 | Social network `og:image` | MusicBrainz link | 8 of 37 | page scrape |
| 6 | SoundCloud `og:image` | MusicBrainz link | 6 of 37 | page scrape |
| 7 | YouTube `og:image` | MusicBrainz link | 6 of 37 | page scrape |
| 8 | Official homepage `og:image` | MusicBrainz link | 3 of 37 | page scrape |
| 9 | MusicBrainz `image` relation | MusicBrainz | 2 of 37 | API |
| 10 | Deezer artist picture | Deezer search by name | (already the server default) | API, no key |

Ten artists had nothing in any source, among them 303 Abuse, 909 Abuse, Psyche Out, and Random Rampage. They
need a cover from one of their releases or an image the owner supplies.

Some sources failed or misled in ways worth knowing before a dubplate design:

- Last.fm's API returns only a placeholder star image for artists, so it's useless for photos.
- TheAudioDB's free key no longer looks artists up by MusicBrainz ID.
- An Apple artist page's `og:image` is a real photo only when its path contains `AMCArtistImages`. Otherwise it's
  an album cover.
- Beatport answered 24 of 29 tries with an HTTP error, and its API is open to partners only.
- MusicBrainz throttles hard. It answers 503 at once to a burst, and to a generic User-Agent. It wants
  `App/<version> ( contact )` and one request a second.
- Discogs allows 60 requests a minute with a token and reports what's left in `X-Discogs-Ratelimit-Remaining`.
  Some artist IDs from MusicBrainz links return 404.

## Calls the pavilion design made

These calls are the ones a dubplate spec should weigh rather than inherit:

- The MusicBrainz ID is the join key. A source reached from the ID (Discogs, Wikidata, Bandcamp, the MusicBrainz
  image) counts as sure. A source matched by name (Apple, Deezer) counts only when one of the candidate's album
  titles equals a title in the library, after normalizing both names and titles.
- Profile images from social, SoundCloud, YouTube, and homepages are reached from the ID but are often logos,
  small avatars, or banners, so they count as low confidence.
- With no photo, the fill falls back to a cover: the Discogs image of the artist's earliest release in the
  `Main` role, then Apple's album cover, then a library cover where the artist is the sole album artist.
- A hand-supplied image always wins. The helper records the hash of every file it writes, and any file whose
  hash it didn't record is the owner's, never replaced.
- Photos are never re-fetched once found. Fallbacks and empty artists are retried after 28 days.
- Every run writes a short report naming each fallback, each low-confidence match, and each artist with nothing,
  so a person can review the weak ones.
- An image passes only as JPEG, PNG, or WebP, with matching magic bytes, under 10 MB. A remote reply never
  decides a file name or path.

## What dubplate needs to decide

dubplate owns its catalog, so it can solve this where the pavilion helper could only work around Navidrome:

- Where an artist image lives in the catalog, keyed by MusicBrainz ID and apart from album folders, with its
  source, URL, hash, kind (photo or fallback), and confidence stored beside it.
- Which sources it reads. Geoff ruled to consider only sources dubplate can reach through an API (2026-11-24):
  MusicBrainz, Wikidata and Commons, Discogs (token), Deezer, the Spotify Web API (free app), and the Apple Music
  API (paid developer account). The scraped sources above are out. dubplate will need a Discogs token or a
  Spotify app, because the keyless sources miss most underground compilation artists (Geoff, 2026-11-24).
  Spotify wasn't probed here.
- When the fill runs: at ingest, so a new compilation's track artists get images at once, and on a schedule for
  the fallbacks.
- How an owner supplies or replaces an image, and how the weak matches reach the owner for review instead of a
  report file.
- How the name-match check works when dubplate, not a file name, is the source of truth for titles.

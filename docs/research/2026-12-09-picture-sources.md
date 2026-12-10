# Picture sources: terms, APIs, and prior art, 2026-12-09

Evidence gathered in the 2026-12-09 brainstorm for album covers and artist photos (BACKLOG #187), alongside the
uploader hand-off `docs/research/2026-12-09-uploader-brainstorm.md`. Quotes were read on 2026-12-09. A quote marked
"via summary" came through a fetch tool's summarizer, not the page text, so recheck it before a task rests on it.

## What each source's terms allow

The question for each source: may a self-hosted server that a small group runs keep the image on disk, only cache it,
only hotlink it, or not use it at all?

| Source | May keep a copy? | Credit | Each operator registers? | Confidence |
| --- | --- | --- | --- | --- |
| Wikimedia Commons (Wikidata P18) | Yes, under each file's license | Per file license | No | High |
| Cover Art Archive | No license is granted; no bar either | None stated | No | Low |
| Discogs | Only as long as needed; refresh past 6 hours | "Data provided by Discogs" with a link, beside the data | Yes | High |
| TIDAL | Temporary cache only; non-commercial apps only | TIDAL marks per its design guidelines | Yes | High |
| Spotify | Temporary cache only | Credit and a link back | Yes; the app owner needs Premium | Medium (via summary) |
| Deezer | No local copy | None stated | Yes (approved developers) | High |
| Apple Music API, iTunes Search API | No: playback or store promotion only | Badge and credit | Yes, paid program | Medium |
| Amazon Music Web API | No local caching; closed beta | Keep notices | Yes, with certification | High |

### Wikimedia Commons

- "Attribution: If attribution is required, provide attribution." and "it is the content creator who must be credited,
  not the uploader." ([Reusing content outside Wikimedia](https://commons.wikimedia.org/wiki/Commons:Reusing_content_outside_Wikimedia))
- "Directly using a Commons file via embedding its URL ('hotlinking') is also possible, but is not recommended."
- `prop=imageinfo&iiprop=extmetadata` returns `LicenseShortName`, `Artist`, `AttributionRequired`, `UsageTerms`, and
  `Credit`, checked live on one file.

### Cover Art Archive

- "Use the images at your own risk." and "Be respectful of the rights of the artists and labels."
  ([Cover Art Archive](https://musicbrainz.org/doc/Cover_Art_Archive), via summary)
- "Any requests to fetch cover art must go through the coverartarchive.org service." `/front` answers with a 307 to
  archive.org (checked with curl).
- MusicBrainz Picard and beets keep its covers; pavilion's beets `fetchart` lists `coverart` first
  (`~/.config/beets/config.yaml`, Geoff's cover rule of 2026-11-24).

### Discogs

- "You may not cache or store the Content longer than is necessary to provide a service to Your application's users."
  and "You may not display ... the Content if it is more than six (6) hours older than the information on Our online
  properties". Images are Restricted Data. ([API Terms of Use](https://support.discogs.com/hc/en-us/articles/360009334593))
- "You must display the following notice directly next to any data You use from the Discogs API: 'Data provided by
  Discogs.' The notice must include a hyperlink to the discogs.com page that includes the data."
- "To retrieve an image, make an authenticated API request for the object that contains it ... Fetching the image
  itself needs no credentials" ([Discogs developers, images](https://www.discogs.com/developers/#page:images)).

### TIDAL

- "store, aggregate or create compilations or databases of TIDAL Content, other than as strictly necessary to operate
  Your Offering ... Do not store TIDAL Content indefinitely." and "limited to the temporary caching of metadata and
  cover art". For "developing and distributing non-commercial applications".
  ([Developer terms](https://developer.tidal.com/documentation/guidelines/guidelines-developer-terms), read through a
  browser; the site renders only with JavaScript)
- The API takes a server's own sign-in. In TIDAL's OpenAPI file
  (<https://tidal-music.github.io/tidal-api-reference/tidal-api-oas.json>, read with `jq`): `Client_Credentials` with
  no scopes is accepted on `GET /albums` (with `filter[barcodeId]`), `GET /tracks` (with `filter[isrc]`),
  `GET /artists/{id}/relationships/profileArt` ("Reads the artist's avatar artwork.", tier `THIRD_PARTY`), and
  `GET /artworks`. `Artworks_Attributes` carries `files` (an array of `Artwork_File`) and `mediaType` (`IMAGE` or
  `VIDEO`). Token URL: `https://auth.tidal.com/v1/oauth2/token`.
- Unknown: whether registering an app is free or needs a subscription.

### Spotify

- "you may not create persistent copies of, store, aggregate or create compilations or databases of Spotify Content"
  and "Do not locally cache any Spotify Content, except as strictly necessary to enhance the performance of your SDA",
  temporary caching including "metadata and cover art". ([Developer Terms](https://developer.spotify.com/terms), via
  summary)
- "Metadata, cover art and Audio Preview Clips must be accompanied by a link back"; cover art only "in connection with
  the underlying content"; "Do not create any product or service which is integrated with streams or any other content
  from another service". ([Developer Policy](https://developer.spotify.com/policy), via summary)
- Since 2026-03-09, a Development Mode app needs an owner with active Premium, one Client ID, and five users
  ([migration guide](https://developer.spotify.com/documentation/web-api/tutorials/february-2026-migration-guide)).
- Unknown: whether a Development Mode app still reads artist images and searches by UPC or ISRC.

### Deezer

- "No creation of Content database, no local copy." and "The Developer shall not combine any Content with visual or
  audiovisual images." For "private, personal and non-commercial" use by "eligible, approved developers".
  ([Terms of use](https://developers.deezer.com/termsofuse))

### Apple

- MusicKit: "album art and music-related text from the MusicKit API may not be used separately from music playback or
  managing playlists" ([Apple Developer Program License Agreement](https://developer.apple.com/support/terms/apple-developer-program-license-agreement/)).
- iTunes Search API artwork is "only to promote store content and not for entertainment purposes"
  ([Performance Partners](https://performance-partners.apple.com/search-api), via summary).

### Amazon

- "The APIs are currently in closed Beta status and access is limited to already approved developers."
  ([Web API overview](https://developer.amazon.com/docs/music/API_web_overview.html)) "You will not permit offline
  playback or local caching of Amazon Music Service content, unless we agree otherwise in writing."
  ([Program requirements](https://developer.amazon.com/docs/music/requ_AM-Program-Requirements.html))

### MusicBrainz

- The URL relationship guide says to "link directly to image files, not to pages containing pictures"
  ([URL relationships](https://musicbrainz.org/doc/Style/Relationships/URLs)). It makes no grant for the images, and
  the link can point at any host.

## Geoff's rulings on sources

Geoff picked "3": dubplate keeps pictures from every source, and following each source's terms is the operator's
call, with a license note per source in the admin interface ("dubplate's users will have purchased the music").
Spotify and Apple are optional sources an admin adds with their own account. Amazon stays out because no one outside
its closed beta can reach it.

## Prior art for picking among sources

- Navidrome orders sources in `CoverArtPriority` (default `cover.*, folder.*, front.*, embedded, external`) and
  `ArtistArtPriority` (default `artist.*, album/artist.*, external`); the first hit wins and there is no picker
  ([Navidrome artwork](https://navidrome.org/docs/usage/artwork)).
- Jellyfin sets an image-fetcher order per library and uses the first result. A user opens "Edit images" to search
  the providers live and pick another; the API has a remote-images endpoint per item
  ([Jellyfin forum](https://forum.jellyfin.org/t-solved-choose-which-images-to-save-locally?pid=40401),
  [RemoteImageApi](https://webysther.github.io/jellyfin-sdk-python.github.io/api_10_11/docs/RemoteImageApi)).
  Geoff picked this model.
- pavilion's artist fill (`~/Projects/workstation/docs/specs/2026-11-24-artist-photos-design.md`) walks a fixed order
  and found, on 2026-11-24's probes: Discogs 54 of 77 checked, Wikidata 42 of 139. It also used page scrapes, which
  dubplate excludes.

## Interface research behind the mockup's choices

- A dropdown hides the options and slows the choice; USWDS advises radio buttons below seven items
  ([NN/g](https://nngroup.com/articles/dropdown-list), [Baymard](https://baymard.com/blog/drop-down-usability)).
- Vertical lists scan better than horizontal ones ([USWDS](https://designsystem.digital.gov/components/radio-buttons/),
  [Maersk](https://designsystem.maersk.com/components/radio/index.html),
  [Queensland](https://www.qld.gov.au/web/cue/module4/checkpoints/checkpoint31/),
  [Spectrum](https://spectrum.adobe.com/page/checkbox-group)); GOV.UK puts radios in a row only for two short answers
  ([GOV.UK](https://components.publishing.service.gov.uk/component-guide/radio)).
- Most interface animation belongs in 100 to 500 ms, and 400 ms is "very slow"
  ([NN/g](https://nngroup.com/articles/animation-duration)).
- GOV.UK's error summary is an error-colored border over the normal text color, with no fill
  ([govuk-frontend](https://github.com/alphagov/govuk-frontend/blob/main/packages/govuk-frontend/src/govuk/components/error-summary/_mixin.scss)).

## Spotify probe, 2026-12-10

Geoff created a Personal-tier Web API app ("dubplate") on 2026-12-10; its client ID and secret are in the workstation
age store as `SPOTIFY_CLIENT_ID` and `SPOTIFY_CLIENT_SECRET`. Spotify Soloist, launched 2026-08-13, is a different
product: "a headless Spotify client" whose key "Spotify Soloist sends ... during Spotify Connect login"
([Soloist](https://developer.spotify.com/documentation/soloist)); it grants no catalog access.

The probe, signing in with client credentials (`POST https://accounts.spotify.com/api/token`,
`grant_type=client_credentials`):

| Request | Answer |
| --- | --- |
| token | 200 |
| `GET /v1/artists/4Z8W4fKeB5YxbusRsdQVPb` | 200, `images` at 640 × 640, 320 × 320, 160 × 160 |
| `GET /v1/albums/<id>` | 200, `images` at 640 × 640, 300 × 300, 64 × 64; `external_ids` holds `upc` |
| `GET /v1/search?q=upc:<that upc>&type=album` | 200, one album |

So the Personal tier still returns artist images and covers, and finds an album by barcode. The first paste of the
secret stored the dashboard's masked dots, and Spotify answered `invalid_client` ("Invalid client secret"); the
secret must be revealed before it's copied.

Spotify's create-app form, as Geoff saw it on 2026-12-10: App name (required), App description (required), Website,
Redirect URIs (required; typed, then **Add**), and the box "I understand and agree with Spotify's Developer Terms of
Service and Design Guidelines". After saving, the app's **Basic Information** page shows **Credentials**: Client ID,
Web API tier (Personal), and the Client secret masked as dots, plus a list of App scopes dubplate doesn't use.

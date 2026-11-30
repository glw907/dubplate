# Fixture manifests

`manifest.json` is the committed manifest: the library every seed recording is made from.
`collection-a.json` and `collection-b.json` are the two collections a music-folders recording serves.
`seeds/README.md` says how each seed file was made.

The oracles shape what a manifest can exercise:

- gonic answers `getMusicDirectory` without an id, or with `id=0`, with error 10.
- Navidrome serves a per-track cover that differs from the album cover.
- gonic splits an album held in disc subfolders into two albums, as it does with Borealis Trio's
  *Double Feature* in the committed manifest.
- Neither oracle reports a duration for a track under one second, so a track that exercises duration
  runs two seconds or more.
- The committed manifest's recordings hold no lyrics, `nowPlaying`, or radio requests.

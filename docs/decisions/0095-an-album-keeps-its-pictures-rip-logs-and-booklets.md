# 95. An album keeps its pictures, rip logs, and booklets

## Status

Accepted

## Context

Record 0081 left a member's extras where they were sent, so their `folder.jpg` lies beside the `cover.jpg` admission
writes, and some players prefer it (#373). The options are reserving the cover names, one folder for every image, and
a list of what is kept. The plainest option is reserving the names.

## Decision

An album lands at `<album artist>/<album>/<track> <title>.flac` under its collection's root, the disc leading the track
on a multi-disc album, every name made portable, and a suffix from its id where two albums collide.
`collections.layout_template` stays empty. An image (`.jpg`, `.jpeg`, `.png`, `.gif`, `.webp`, `.bmp`, `.tif`, `.tiff`)
lands under `Artwork/` at its own path. A rip log (`.log`) and a booklet (`.pdf`) keep theirs. Admission drops every
other extra, cue sheets included, and the upload's answer names each one.

## Consequences

Only `cover.jpg` stands beside the music as a picture. Holding it costs a member any other file they sent. Undoing it
means a new record and moving each album's extras. `TestExtrasLayout` and `TestLayout` hold it.

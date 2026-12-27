# 81. The 0.8 layout is fixed in code

## Status

Superseded by 0095

## Context

The configuration design gives each collection a layout template in a closed grammar. No 0.8 page
writes one. The options are to build the grammar now, and one layout in code. The plainest option
is one layout.

## Decision

An album lands at `<album artist>/<album>/<track> <title>.flac` under its collection's root, with
the disc number before the track on a multi-disc album, as in `1-01 Title`. Every component passes
the portable sanitizer of hook 12. Two albums that would share a directory are told apart by a
suffix from the second album's id. `collections.layout_template` stays empty until the task that
lets someone write one.

## Consequences

Holding it costs a group that wants `Disc N/` folders. Undoing it means moving files. `TestLayout`
holds the shape.

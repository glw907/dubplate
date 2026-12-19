# 88. A share is a row, and its route is the one anonymous route for audio

## Status

Accepted

## Context

Record 0030 bounds a share six ways and forbids any other public library route. The options are a share
as a signed link that holds no row, or a row a token names. A signed link cannot be paused, edited, or
listed. The plainest option is a row.

## Decision

`internal/share` owns `shares` and their listeners. `<prefix>/share/<token>` is the only route
that serves audio or art with no sign-in, and it serves the 128 kbps copies only.

The share page is the web app's `listen` document, reading the token from its URL
fragment, and the `share` subtree serves its data. A paused share resumes once through `updateShare`.

## Consequences

A share of a track whose copy is missing answers 404 until the sweep makes it. Holding it costs one table
and its listeners, and every request on the route reads its row. Undoing it means a new record that names
another public route, or none.

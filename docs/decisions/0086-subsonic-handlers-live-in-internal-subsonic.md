# 86. Subsonic handlers live in `internal/subsonic`

## Status

Accepted

## Context

Record 0056 keeps `internal/opensubsonic` free of dubplate imports, so it can be published. Handlers read
the catalog, app passwords, copies, and shares. The plainest option is to put the handlers beside the
protocol vocabulary in `internal/opensubsonic`.

## Decision

`internal/opensubsonic` holds the wire vocabulary: the envelope, its XML and JSON forms, the error element,
and the client. `internal/subsonic` holds one `Server`, built once, an endpoint table, and one file of
handlers per area. Each handler reads through the owning package's functions, never a table.

## Consequences

A new endpoint is one file and one table row. `TestLayering` holds the edges. Holding it costs a second
package for one protocol. Undoing it means moving the handlers into `internal/opensubsonic` and giving up
its publishable boundary.

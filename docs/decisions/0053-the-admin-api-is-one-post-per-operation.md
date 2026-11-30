# 53. The admin API is one POST per operation

## Status

Accepted

## Context

Package `ops` is the one seam that the command line and HTTP both call (rung 6), and `opshttp`
projects it onto HTTP (`docs/specs/2026-10-10-rung-14a-admin-api-design.md`).

The options are REST resources with HTTP verbs, GraphQL, and one JSON POST per operation. The rung 14a
spec chose the last and weighed neither of the others. The plainest option is REST, the shape most
HTTP clients expect.

## Decision

Every operation is `POST <prefix>/api/v1/<name>` with one JSON object. It answers with its response
type, or with `{"error": {...}}` naming one of package `ops`'s wire codes. Authorization runs once,
before a route reads a body, and the actor comes only from the verified session. The HTTP layer never
reads a header, cookie, or query parameter for identity. Dispatch is by exact path, so a 404 or 405
answers in JSON. `internal/ops/opshttp/openapi.yaml` describes every operation.

## Consequences

Holding it costs HTTP caching and verb semantics. Undoing it means rewriting every handler and the
client in `web/src/lib/api`. `TestServeHTTPRefusesBeforeAuthorizing` in
`internal/ops/opshttp/opshttp_test.go` and `TestMount_OtherAPIPathsAnswerJSONNotFound` in
`mount_test.go` hold the shape.

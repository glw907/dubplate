# 39. Sentinel text is bare

## Status

Accepted

## Context

auth, identity, intake, opshttp, and five other packages prefixed their sentinel messages with
"pkg: ", and the rest did not. The Go style guides advise against the prefix, because the caller's
wrap supplies the context. This record and record 0038 supersede record 0016.

The options are a package prefix and bare text, and work `vocabulary` weighed both. The plainest
option is a package prefix, as half the packages had it.

## Decision

Sentinel text is a bare lowercase phrase with no package prefix, such as `errors.New("no valid
session")`. The `%w` wrap at the call site supplies the context. A sentinel's text is never the wire
answer: `ops.Error` prints its code, so changing a sentinel's text changes logs, never a client's
response.

## Consequences

Holding it costs nothing at a call site. Undoing it means a prefix on every sentinel.
`TestSentinelTextIsBare` in `internal/archtest/source_test.go` fails when a non-test Go file under
`cmd` or `internal` calls `errors.New` with text that opens with a lowercase word and a colon.

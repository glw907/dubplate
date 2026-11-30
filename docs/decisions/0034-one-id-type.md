# 34. One id type

## Status

Accepted

## Context

Ids parsed by hand in each package drift in what they accept. Work `structure-base` gave ids one
parser in `internal/id`, and the rule landed in `CLAUDE.md` at commit `8e92787` (2026-11-20). This
record supersedes record 0012.

The options are a parser in each package and one shared type, and the work weighed both. The
plainest option is a parser in each package.

## Decision

An id is the type in `internal/id`, or a named type built on it. Only `id.Parse` reads one from
text.

## Consequences

Holding it costs a conversion at each boundary. Undoing it means a parser in each package again.
Review holds the rule; no test checks it.

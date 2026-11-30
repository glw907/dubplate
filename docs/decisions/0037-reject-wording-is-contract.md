# 37. Reject wording is contract

## Status

Accepted

## Context

A member reads why an upload failed on the uploader page and again in an email. Two wordings for one
reason confuse them. The rule dates from the start of the dubplate era (commit `006f2d4`,
2026-08-31), and the copy is fixed in `docs/research/passb-copy-final.md`. This record supersedes
record 0015.

The options are wording per surface and one shared set, and no source weighed them. The plainest
option is wording per surface.

## Decision

Reject wording (`friendly_reason`) is a contract. The uploader page and the emails share it word for
word, and upload-check reuses it. The set lives in `internal/reject`.

## Consequences

Holding it costs a contract edit for each new wording. Undoing it means two wordings drifting apart.
`TestAdoptedReasonsEqualPCF` in `internal/reject/reject_test.go` fails when an adopted reason's
label, friendly text, or next step drifts from the copy contract.

# 38. Four verbs

## Status

Accepted

## Context

The server used Check, Resolve, Validate, and Verify for overlapping work
(`docs/research/2026-11-23-architecture-read.md`). This record and record 0039 supersede record 0016.

The options are free verbs and a fixed set, and work `vocabulary` weighed both. The plainest option
is free verbs.

## Decision

Each of the four verbs has one meaning in a function or method name.

| Verb | Meaning | Examples |
| --- | --- | --- |
| Parse | Turns text into a value. | `serve.ParseConfig`, `serve.ParseTrustedProxy`, `id.Parse` |
| Validate | Judges a value against its grammar, with no I/O, and returns an error. | `serve.validateProxyHeader`, `intake.ValidateStaging` |
| Check | Probes state outside its arguments (a file, a store, a policy) and reports what it found. | `gate.CheckFile`, `member.CheckAdmin` |
| Verify | Authenticates a credential. | `auth.VerifyRequest`, `auth.VerifySession`, `Verifier.VerifyIdentity` |

A noun that holds one of these words is not a verb.

## Consequences

Holding it costs a rename when a function changes kind. Undoing it is cheap. A new name with one of
the four verbs is read against this record in review.

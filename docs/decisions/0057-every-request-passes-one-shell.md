# 57. Every request passes one shell, and the origin check guards writes

## Status

Accepted

## Context

A layer that a route can skip protects nothing. The rung 5 spec declined `gorilla/csrf`, which
carries advisory GO-2025-3884 (`docs/specs/2026-09-08-rung-5-identity-auth.md`).

The options are CSRF tokens through `gorilla/csrf`, a double-submit cookie, and
`net/http.CrossOriginProtection`, and the rung 5 spec weighed all three. The plainest option is CSRF
tokens, the long-standing pattern.

## Decision

`internal/serve`'s shell composes, outermost first: the security headers, the refusal log, the
direct-mode warning, the ingress strip of identity and untrusted forwarded headers, path
normalization, the TRACE and TRACK refusal, the origin check through `http.CrossOriginProtection`,
and subtree dispatch under one prefix. No layer is a route, so every path passes all of them. The
server issues no CSRF token.

## Consequences

Holding it costs a rule: no GET, HEAD, or OPTIONS request changes state, because the origin check
always allows them. Undoing it means a token in every form and in the web client.
`TestOrderStripBeforeOwnedSubtree` in `internal/serve/shell_test.go` holds the order.

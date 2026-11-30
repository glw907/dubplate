# 54. Sign-in is a magic link and a signed session cookie

## Status

Accepted

## Context

Members are a small group, and the server should hold no passwords. Geoff ratified the design on
2026-09-02 (`docs/specs/2026-09-02-magic-link-login-design.md`).

The options are passwords, OIDC, a magic link with a session table, and a magic link with a signed
cookie. The design deferred passwords and OIDC and did not weigh a session table. The plainest option
is a magic link with a session table, the usual way to revoke one session.

## Decision

A member receives a signed link by mail at a roster address. Using it mints the
`__Host-dubplate_session` cookie (Secure, HttpOnly, SameSite=Lax, Path=/), a MAC over its fields with
no server-side session row. Every signed value carries a format version and a domain label. A session
holds until it expires or its member's revocation epoch moves forward. Two secrets overlap while one
rotates.

## Consequences

Holding it costs per-session revocation: a stolen cookie works until it expires or the epoch moves.
Undoing it means a session table read on every request.
`TestCheckSessionRefreshedAfterBumpStillRefused` in `internal/auth/epoch_test.go` and
`TestRosterRemoval_RevokesSessions` in `revoke_test.go` hold revocation.

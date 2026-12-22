# 94. A removal ends a member's shares and app passwords in the store

## Status

Accepted

## Context

Removal tombstones a member and bumps their epoch, but leaves their shares and app-password secrets
stored, so a re-add serves the old links (#396, #400). Record 0033 has an owner write its table, but
`internal/member` cannot import `internal/share` or `internal/apppass` without a test import cycle. The
options are a hook, an import, and a trigger. The plainest option that every channel meets is a trigger.

## Decision

A trigger on `users`, when `tombstoned_at` goes from NULL to a time, sets `deleted_at` to that time on
each of the member's shares not yet deleted, and on each of their live app passwords sets `revoked_at` to that time
and clears `secret` and `lookup`. A re-add revives neither.

## Consequences

A removed member's old links and app passwords never work again, and a removed key answers error 44,
as an unknown one does. Holding it costs one write outside an owner's Go, which the ownership test
cannot see. Undoing it means a migration that drops the trigger. `TestRemovalEndsSharesAndAppPasswords`
holds it.

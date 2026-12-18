# 85. The `/rest` subtree authenticates every request by its parameters

## Status

Accepted

## Context

Record 0057 forbids a GET that changes state, because the origin check always allows one. The Subsonic
protocol changes state by GET (`createShare`, `deleteShare`), and a native client's POST carries no `Origin`,
which the origin layer refuses. A cross-site request forgery needs a credential the browser adds by itself,
and `/rest` reads none. The plainest option is to scope the origin layer by path and declare `formPost`.

## Decision

`/rest` never reads the session cookie and authenticates each request by its own `u`, `t`, `s`, or `apiKey`.
A GET there may change state. The shell's layers stay as they are, and dubplate declares no `formPost`
extension, so clients send GET.

## Consequences

A shell-level test holds the cookie rule (#54). Holding it costs credentials in URLs, which a proxy's access
log may keep; dubplate's own logs never carry them. Undoing it means a new record that scopes the origin layer
for `formPost`.

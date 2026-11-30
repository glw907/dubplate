# 52. One static binary serves everything

## Status

Accepted

## Context

A stranger must be able to set dubplate up (record 0020), and Geoff set the web stack on 2026-09-07.

The options are a SvelteKit server on Node beside the Go server, a web server in front that serves
the built files, and the built files embedded in the Go binary. No source weighed the first two. The
plainest option is SvelteKit's Node adapter, the usual way to run SvelteKit on a server.

## Decision

`dubplate-server` is one statically linked binary, built with `CGO_ENABLED=0`, with one cobra
subcommand per job. The web app is SvelteKit with `adapter-static` and client-side rendering only. It
is embedded by `web/embed.go` and served by the binary, the only server. No server-only SvelteKit file
exists (`+page.server.*`, `+server.*`, `hooks.server.*`, or a form action). Node runs only on the
workstation, at build time.

## Consequences

Holding it costs server rendering, and every dependency must build without C (records 0051 and 0058).
Undoing it means a second runtime on the box, with its own unit and patches.
`web/scripts/gates/server-files.ts`, run by `make web`, fails on a server-only file.

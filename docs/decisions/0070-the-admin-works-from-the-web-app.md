# 70. The admin works from the web app; the command line is the operator's

## Status

Accepted

## Context

Geoff ruled on 2026-12-10: "We don't want to have external dependencies like age." Asked how an
admin would then hold a picture source's token, he said "We'll need a web-based way for the admin
to manage the tokens", because "As a general rule, we want to minimize an admin's interaction with
the command line." The plainest option is an environment variable, as the session and mail secrets
are, which only someone at the server's shell can change.

## Decision

An admin's routine work happens in the web app: settings, tokens, and the setup pages. The command
line is the operator's, for install, deploy, and disaster restore. A new admin task gets a web
path, and no secret needs an outside tool to hold it.

## Consequences

Holding it costs a page and its operations where a variable would be quicker. Undoing it means
sending each admin task back to a shell.

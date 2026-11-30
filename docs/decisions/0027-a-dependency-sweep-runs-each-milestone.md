# 27. A dependency sweep runs each milestone

## Status

Accepted

## Context

The XML tier's goldens carry libxml2's
messages word for word, so an unplanned libxml2 upgrade breaks them. This record and record 0026
supersede record 0004.

The options are a bot, a scheduled sweep, or both; no source weighed them. The plainest option is
a bot.

## Decision

Pins stay exact, at the newest version, in `go.mod`, `web/package.json`,
`tools/venv/requirements.txt`, and `.github/workflows/check.yml` (the gate's binaries and their
SHA-256 values).

The sweep runs once a milestone, as the first task of the milestone's first spec, over those files
and the pinned binaries: rclone, golangci-lint, shellcheck, ruff, gitleaks, vale, Playwright, and
libxml2. The sweep never covers the GitHub Actions the workflows pin by SHA;
`.github/dependabot.yml` watches those alone, and the sweep takes its pull request.

libxml2 (`/home/linuxbrew/.linuxbrew/bin/xmllint`, 2.15.4) is held by `brew pin libxml2`, so a bump
is deliberate.

## Consequences

Holding it costs a task each milestone. Undoing it is cheap. A sweep with nothing to move is one
line in the pull request body. The `dubplate-build` skill's "Dependency sweep" bullet holds the
sweep's steps, and its "Gate" section holds the libxml2 bump steps.

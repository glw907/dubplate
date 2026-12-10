# 70. The admin works from the web app

## Status

Accepted

## Context

Dubplate's admin is often not the person who installed it. Geoff ruled on 2026-12-10: "We don't want to have external dependencies like age." Then: "As a general rule, we want to minimize an admin's interaction with the command line." The options are settings wherever each is cheapest to build, every setting on the command line, and every admin setting on the web. The plainest option is the first, which leaves some settings in the environment file.

## Decision

The admin works from the web app. Any setting an admin needs to set or change gets a web control
and a home that needs no shell step, and names no outside secret manager. The command line is the
operator's, for install, deploy, and disaster restore.

## Consequences

Holding it costs a page control and an operation for each such setting. Undoing it is cheap for
one setting and means retraining admins for all. Review holds it: a spec that adds an admin's
setting names its web control.

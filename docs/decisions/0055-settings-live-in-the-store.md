# 55. Settings live in the store, seeded from the environment

## Status

Accepted

## Context

An admin changes a setting from the web without a redeploy, as the ratified
`docs/specs/2026-09-11-configuration-homes-design.md` homes settings. Ruling R-6d21 let the server
read its environment for seeds, overriding that spec's rule that it never does.

The options are the environment alone, a configuration file, and the store with the environment as a
seed. The spec followed the split of Lidarr and Sonarr and weighed no alternative. The plainest option
is the environment alone, the twelve-factor default.

## Decision

A setting's value lives in the store's settings table, declared as record 0020 says. The environment
supplies a seed: the seed rule writes it when no admin has set the key, and removes it when the
environment stops naming the key. A key with no row reads the registry's default. A row's source is
`env_seed` or `admin`. An admin's value that the environment contradicts is a refusal that `doctor`
reports.

## Consequences

Holding it costs a second place to look for a value. Undoing it means exporting every admin-set value.
Geoff may reopen R-6d21. `TestApply_SeedTable` in `internal/settings/apply_test.go` holds the seed
rule.

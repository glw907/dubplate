# 56. Import layers are gate checks

## Status

Accepted

## Context

Agents copy the imports they see, so a crossed layer spreads before review finds it. The rules lived
in the `dubplate-build` skill's "Gate" and "Conventions" sections.

The options are review alone, one Go module per layer, and gate checks over imports, and no source
weighed them. The plainest option is review alone.

## Decision

The server binary never links `internal/harness`, any `github.com/getkin` path, or tusd's file
locker. `internal/ops` imports only the standard library and three leaf packages. Nothing under
`internal/opensubsonic` imports a module package outside it, so that layer can be published as its
own module. A rule about one file's imports is a depguard rule in `.golangci.yml`. A rule over a
dependency closure is a row of the `layers` table, and one that reads the syntax tree is a test in
`internal/archtest`.

## Consequences

Holding it costs a table row for each new package with a forbidden edge. Undoing it is cheap, but
untangling imports after a layer is crossed is not. `TestLayering` and
`TestLayerCheckFiresOnItsOwnListing` in `internal/archtest/layering_test.go` hold it.

# 48. Specs weigh prior art

## Status

Accepted

## Context

Geoff's 0.8 ruling of 2026-09-07 asks that no task rebuild what a library does well. Record 0047
has every spec weigh its forward hooks. This record and records 0047, 0049, and 0050 supersede
record 0019.

The options are building in-house, taking the first library that works, and weighing a list, and
Geoff weighed the last. The plainest option is the first library that works.

## Decision

The same spec carries a prior-art list: the OpenSubsonic specification, Navidrome and gonic (for
behavior only, under the GPL), taglib via wazero, modernc sqlite, goose, mewkiz/flac, Picard's tag
tables, and chromaprint. A spec names the entries it consulted and adopts or declines each with a
reason, so no task rebuilds what a license-compatible library already does well. An adoption is
judged on license, code quality against record 0025, maintenance (release cadence, open-issue age,
bus factor), and adoption (importers, who depends on it), with the evidence in the spec.

## Consequences

Holding it costs a prior-art section in each spec. Undoing it is cheap. Review holds it.

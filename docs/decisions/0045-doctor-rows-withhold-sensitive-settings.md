# 45. Doctor rows withhold sensitive settings

## Status

Accepted

## Context

Doctor's output is pasted into reports, and nobody should have to scrub it first. This record and
records 0043, 0044, and 0046 supersede record 0018.

The options are printing every value and withholding sensitive ones, and work `server-boundaries`
weighed both. The plainest option is printing every value.

## Decision

A row never prints the value of a setting registered `config.Sensitive`. The row shows
`(withheld)` in its place, and a refusal keeps its reason with each sensitive value withheld.
`config.Sensitive` marks a value whose change needs care, not a secret, so the rule withholds more
than secrets.

A refusal's text must quote every value it names with `%q`. The withholding matches that form, so
a correlated rule that prints a value bare would leak it. Every registered rule quotes its values
today.

## Consequences

Holding it costs a reader the withheld value. Undoing it is cheap. `TestDoctorRows_SensitiveWithheld`
in `internal/settings/doctor_test.go` holds it.

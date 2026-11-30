# 46. Withholding binds the settings family only

## Status

Accepted

## Context

Record 0045 withholds sensitive settings from doctor rows, and some rows exist to report a value.
This record and records 0043 to 0045 supersede record 0018.

The options are withholding every sensitive value and withholding the settings family only, and
work `server-boundaries` weighed both. The plainest option is withholding every sensitive value.

## Decision

The rule binds the settings family only. A wall key or threshold marked `config.Sensitive` prints
as its row needs it: the bind-address and boundary-probe rows exist to report each address, and
the threshold rows show the port and prefix in force.

`check` still prints a refused value in full: it is not a doctor row.

## Consequences

Holding it costs a judgment for each new sensitive key outside the settings family. Undoing it
blanks the rows that report an address. Review holds it.

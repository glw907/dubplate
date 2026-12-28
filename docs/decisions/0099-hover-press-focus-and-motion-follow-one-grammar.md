# 99. Hover, press, focus, and motion follow one grammar

## Status

Accepted

## Context

Hover is drawn in several ways, and a press moves flat buttons that have no shadow to move into. Geoff asked for rules
that are "clear and consistant accross the interface". The plainest option is a written rule that reviewers apply.
The other adds tokens and a gate that refuses a value written anywhere else.

## Decision

A place underlines, a line or a flat button tints, an object that opens moves, and only a raised button presses
down. The visual identity spec holds the full rule. Its values are Tailwind theme variables in
`web/src/lib/themes/interaction.css`. The gate `web/scripts/gates/interaction.ts` refuses an authored duration,
curve, or hover fill outside them.

## Consequences

One edit retunes the whole app. Holding it costs one gate and a named exception for each file that must differ.
Undoing it means deleting the gate and writing values where they are used. The rendered `component/interaction`
rows measure the result in both themes.

# 76. Loudness is measured at the gate, and gain is worked out from it

## Status

Accepted

## Context

Folder-admit reads every file once. Options: `ffmpeg` beside the server; a second decode at
admission; a pure-Go meter in the gate's decode. The plainest option is `ffmpeg`, which record
0060 declines.

## Decision

The gate's one decode measures each track's loudness and true peak (ITU-R BS.1770) and pools the
album's. Rows store those four numbers. ReplayGain and R128 values are the stored loudness
subtracted from a reference level, worked out when asked for and never stored. Admission writes
the ReplayGain tags once.

## Consequences

Holding it costs a meter dubplate owns. Undoing it means decoding every file again.
`TestLoudness` holds the meter to within 0.1 loudness units and 0.2 dB of values recorded from
`ffmpeg`.

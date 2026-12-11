# 63. Every stored picture is re-encoded by the server

## Status

Accepted

## Context

Pictures arrive from members and from other hosts, and nothing trusts their bytes. The plainest
option is to store the bytes as received. A magic-byte check before storing is the next step up.
The standard library decodes JPEG and PNG but neither decodes WebP nor scales well.

## Decision

Every picture is checked against byte and pixel limits and a 256 MiB decode-memory estimate from its
header, decoded, scaled, and stored as a JPEG the server's own encoder wrote, so the serving route has one content type and no
stored byte came from outside. `golang.org/x/image` decodes WebP and scales with
`draw.CatmullRom`. `disintegration/imaging` and `nfnt/resize` are unmaintained, and an outside
program is declined by record 0060.

## Consequences

Holding it costs one generation of JPEG loss and one dependency. Undoing it means a content type
for each stored row. `TestNormalizeRefuses` and `TestNormalizeScalesAndReencodes` in
`internal/pictures` hold it.

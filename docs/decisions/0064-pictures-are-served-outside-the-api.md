# 64. Pictures are served outside the API and uploaded through it

## Status

Accepted

## Context

Record 0053 makes every operation one JSON POST, and an image is neither JSON nor a write. The
plainest option is multipart upload on its own route. A REST resource could carry both the upload
and the read.

## Decision

`GET <prefix>/pictures/<sha256>.jpg` is its own subtree beside `tus`, gated to members, and answers
only stored bytes, with a private immutable cache and a sandboxing policy. A visitor with no session
and an unknown hash meet the same 404. A member's upload is the operation `upload_picture`, whose
JSON carries the image as base64 under a 14 MiB body cap, so authorization still runs once before
the body is read.

## Consequences

Holding it costs a third more bytes on an upload. Undoing it means a second authorization path.
`TestPictureRouteAnswers` in `cmd/dubplate-server` holds the route.

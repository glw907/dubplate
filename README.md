# dubplate

dubplate is a music server for a group of people who share a library. Members upload
purchases through a web inbox. The server checks and tags each album, files it into a
canonical library, and streams it. rclone backs the library and state up to Cloudflare R2.
It runs as the `dubplate-server` binary under systemd on orpheus, a Hetzner server that
household-it lays down and shares with other household services.

For setup, deploys, and operations, see `docs/server-runbook.md`. The binary's design:
`docs/specs/2026-08-30-dubplate-go-rewrite-design.md`. The original estate build
design stays with the estate history in `~/.dotfiles/docs/specs/` (live
initiatives migrate into this repo, history stays put).

See `docs/STATUS.md` for the current state of the build.

## Kept identifiers

`scripts/deploy.sh` and `scripts/provision.sh` still name the retired `musicbox` server
until #204 and #205 replace them. `docs/HISTORY.md` keeps the old names as they happened.

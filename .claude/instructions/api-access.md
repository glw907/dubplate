# API access inventory (dubplate)

- **Cloudflare**: `$CLOUDFLARE_API_TOKEN` (a script must
  `source ~/.local/secrets`). Full-account scope; the canonical inventory is
  `~/.claude/docs/cloudflare-estate-inventory.md`. Used here for: R2
  (`music-library` bucket). The tunnel and its DNS were deleted 2026-10-05
  with the retired incumbent stack. Access/Workers-domain writes need curl,
  not the MCP plugin.
- **Hetzner**: `HCLOUD_TOKEN_SERVERS`, household-it's token for orpheus and ward, sourced the same
  way. dubplate's `scripts/deploy.sh` and `scripts/provision.sh` still read the retired
  `HCLOUD_TOKEN` until #204 and #205 replace them.
- **orpheus**: dubplate's 0.8 host, the Hetzner server `orpheus` (`orpheus.907.life` in DNS, AAAA
  only), which household-it manages and shares with other household services. Reach it by ssh as
  `geoff` with sudo, never as root: household-it sets `PermitRootLogin no`. Prefer `deploy.sh` over
  ad-hoc edits; read-only ssh is fine for reviews. How `deploy.sh` resolves the address is #204's.
- **pings Worker** (`~/Projects/pings`): admin API at pings.907.life with
  `$PINGS_ADMIN_TOKEN`; per-check ping URLs are capability tokens minted
  into the age store as `DUBPLATE_PING_*`.
- **Secrets flow**: age store is the origin
  (`~/.dotfiles/scripts/secrets/secret-set.sh`, registry in
  `~/.dotfiles/secrets/registry.md`); `deploy.sh` renders
  `/etc/dubplate/server.env` on orpheus from it. Never commit values; never print
  them.

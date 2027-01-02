# dubplate-server runbook

This runbook is for the person who installs and operates `dubplate-server`.
It covers install, `doctor`, mail, the trust boundary, backup, and deploy.
It assumes a Linux host that runs systemd. A host without systemd, such as
Alpine with OpenRC or a container, has no documented install path.

The `dubplate-server` commands were run against a scratch state directory, and
their flags match `--help`. The `systemd-run`, `deploy.sh`, and rollback
commands, and the proxy configurations, have not yet run on a fresh host. Host
names, addresses, and paths in examples are placeholders: `music.example.org`,
`192.0.2.10`, and `/var/lib/dubplate`.

## Install order

Run the steps in this order. Steps 7 and later need the ones before them.
A `doctor` run too early correctly reports a server that cannot start yet.

1. **Build the binary.** You need Go at the version `go.mod` names and Node 24
   or later; `make web` refuses an older Node. From a clean checkout:

   ```sh
   npm ci --prefix web
   make web
   make build-linux
   ```

   `make web` builds the web bundle the binary embeds and runs the web
   checks. `make build-linux` writes `dubplate-server-linux-amd64`. A plain
   `go build` without `make web` embeds a placeholder, and `doctor`'s `web`
   row then fails.
2. **Create the service user.** The unit runs as `music`, and every
   `systemd-run` command in this runbook names the same user:

   ```sh
   useradd --system --user-group --no-create-home --shell /usr/sbin/nologin music
   ```

   To use another name, change the `User=` line of both units, the owner in
   steps 6 and 7, and the `-p User=` line in step 10 together.
3. **Install the binary and its units.** Copy the binary to
   `/usr/local/bin/dubplate-server`, and copy
   `systemd/dubplate-server-serve.service` and
   `systemd/dubplate-server-unidecode.service` to `/etc/systemd/system`.
   Delete the serve unit's `OnFailure=` line, if it has one, or point it
   at a failure hook of your own: the unit it names belongs to the
   maintainers' estate, so on your host a crash loop would alert nobody. Then
   run `systemctl daemon-reload`. Do not enable the unit yet.
   `scripts/deploy.sh` is not a general installer: it deploys the
   maintainers' own estate (see [Deploy](#deploy)).
4. **Write the environment.** Create `/etc/dubplate/server.env` by hand from
   the rows in `env/dubplate-server.env.template`. A `NAME=value` row is a
   literal. A bare `NAME=` row needs a value from your own secrets. Set the
   file's mode to 0600 and its owner to root. The template carries the
   maintainers' estate values, so replace these rows with your own:

   - `DUBPLATE_PUBLIC_URL` is the address members open, as a bare `https://`
     origin with no path, for example `https://music.example.org`. The serve
     prefix, `/dubplate` by default, sets where the server lives under it.
   - `DUBPLATE_SITE_NAME` is the name the sign-in page shows.
   - `DUBPLATE_ADMIN_EMAIL` is the operator's contact address. The server
     sends it in the user agent of its MusicBrainz requests. It also names
     the first admin: step 10 adds that address with `--admin`. After that
     the roster alone decides who is an admin, and the variable grants
     nothing. `doctor` warns when the address no longer names a live admin.
   - `DUBPLATE_LIBRARY_ROOT` is the directory that holds the music library.
     Every verb requires it, and `snapshot` refuses a folder inside it.
   - `DUBPLATE_STAGING_DIR` is the directory where uploads stage before
     admission. It must sit on the same mount as `DUBPLATE_LIBRARY_ROOT`, in a
     directory of its own beside it (the template uses `/srv/music/staging`
     and `/srv/music/library`), never inside it. One staging directory serves
     one store: the intake lease lives under one state directory, so two
     stores sharing a staging directory would each clean up the other's work
     as rowless.
   - `DUBPLATE_MAGIC_LINK_SECRET` and `DUBPLATE_SESSION_SECRET` each need at
     least 32 random bytes, and the two must differ. This command prints 48
     random bytes as 64 characters; run it once for each:

     ```sh
     openssl rand -base64 48
     ```

   - The SMTP rows: see [Mail](#mail).
   - The trusted proxy rows: see step 8.
5. **Check that the paths and the grant agree.** The unit grants write access
   to the directories on its `ReadWritePaths=` line: `auth`, `store`,
   `pictures`, `tokens`, and `copies` under `/var/lib/dubplate`, and
   `/srv/music`, the music volume's directory that holds both staging and the
   library root. The music volume is one entry over the common parent, because
   `rename(2)` fails with `EXDEV` across mount points even when the same
   filesystem is mounted on both, and two entries can become two mount points
   in the unit's namespace. If your staging and library paths differ from the
   template's, grant their common parent instead. The first five are the
   directories the server writes when `DUBPLATE_STATE_DIR` is
   `/var/lib/dubplate`, as the template sets it. If you change that value, the
   grant must name the same five under the new one. Change the unit's
   `ReadWritePaths=` line, the state commands in step 6, and the
   `ReadWritePaths` line of every `systemd-run` command in this runbook
   together. `doctor` checks the `auth` row (the store directory's mode and
   owner, and that the record directories are writable by the user running
   `doctor`). It cannot read the unit's `ReadWritePaths=` line, so it cannot
   see a grant that disagrees with the paths. Run from the `systemd-run`
   command in step 10, it sees only the grant you gave that command. A unit
   whose grant is wrong then fails at start or at its first store write.
6. **Create the state leaves.** Create the state directory, then each granted
   directory in it with mode 0700, all owned by the service user:

   ```sh
   install -d -o music -g music -m 0755 /var/lib/dubplate
   install -d -o music -g music -m 0700 /var/lib/dubplate/auth \
     /var/lib/dubplate/store /var/lib/dubplate/pictures \
     /var/lib/dubplate/tokens /var/lib/dubplate/copies
   ```

   `serve` makes no store in a state directory that another user owns.

   A leaf missing from the host stops the unit at start with the namespace
   failure `226/NAMESPACE`, because systemd cannot mount a path that does not
   exist. The staging directory and the library root need the same care, with
   mode 0755:

   ```sh
   install -d -o music -g music -m 0755 /srv/music/staging
   install -d -o music -g music -m 0755 /srv/music/library
   ```

   `serve` refuses to start when the staging directory does not exist, so a
   start that names a missing staging directory means these commands were
   skipped. On the maintainers' host, household-it's `roles/dubplate-host`
   creates `auth`, `store`, staging, and the library, and `scripts/deploy.sh`
   checks their owner and mode, then creates the other state directories. The
   unit's `ReadWritePaths=` entry for the music volume is what lets `serve`
   write there at all, so a refusal that names a directory it cannot write
   points at that grant.
7. **Install the transliteration table.** The matcher cannot score without it,
   and `doctor` fails the `unidecode` row until it exists. Create the leaf the
   install writes, owned by the service user with mode 0755 (the verb refuses
   an existing leaf with another mode or owner), then start the install's
   unit. `dubplate-server-unidecode.service` runs the install once as the
   service user, under the serve unit's hardening, with a grant of that leaf
   alone:

   ```sh
   install -d -o music -g music -m 0755 /var/lib/dubplate/unidecode
   systemctl start dubplate-server-unidecode.service
   ```

   The unit has no `[Install]` section, so nothing enables it. `systemctl
   start` waits for the install and fails when it fails; `journalctl -u
   dubplate-server-unidecode.service` shows why. The install downloads the
   pinned wheel, so the unit keeps the network families. Offline, point the
   unit at the wheel you cached with `make unidecode-wheel`, through a
   drop-in under `/run` that is gone at the next boot:

   ```sh
   install -d /run/systemd/system/dubplate-server-unidecode.service.d
   printf '[Service]\nExecStart=\nExecStart=/usr/local/bin/dubplate-server unidecode install --from /var/cache/dubplate/Unidecode-1.4.0-py3-none-any.whl\n' \
     > /run/systemd/system/dubplate-server-unidecode.service.d/offline.conf
   systemctl daemon-reload
   systemctl start dubplate-server-unidecode.service
   ```

   The unit's `ProtectHome=yes` and `PrivateTmp=yes` hide a wheel left in a
   home directory or in `/tmp`, so copy the wheel to a path outside both that
   the service user can read, such as `/var/cache/dubplate`, and name that
   path in the drop-in.

8. **Put a TLS front in front of the server.** Sign-in requires HTTPS (see
   [Sign-in requires HTTPS](#sign-in-requires-https)), and the server listens
   on `127.0.0.1:8080` by default, so members reach it through a proxy or a
   tunnel that terminates TLS. Configure the front as a trusted proxy in
   `/etc/dubplate/server.env`. A front on the same host connects from
   loopback, and it may dial either loopback address, so list both:

   ```sh
   DUBPLATE_TRUSTED_PROXY_ENABLED=true
   DUBPLATE_TRUSTED_PROXY_ADDRS=127.0.0.1,::1
   DUBPLATE_TRUSTED_PROXY_HEADER=X-Forwarded-For
   ```

   Never leave the class off behind a front. With it off, every request
   comes from the front's address, so the server keys every member on that
   one address. At the default limit, twenty sign-in requests from anyone
   spend the per-client allowance for the whole group, and nobody can sign in until the hour turns.
   [Example fronts](#example-fronts) has a Caddy, an nginx, and a cloudflared
   configuration, and [The trust boundary](#the-trust-boundary) says what the
   front must do with the header.
9. **Start the unit.** The start creates the store and applies the settings
   in the environment to it (see [The settings rows](#the-settings-rows)).

   ```sh
   systemctl start dubplate-server-serve.service
   ```

   Until the first admin exists, every sign-in request answers as an unknown
   address. The window lasts until the next step.
10. **Add the first admin.** `member add` needs the store, which the unit's
    start created, and refuses an absent store with "start serve first". Run
    `member list` first. Only when it shows no admin, add one with the
    `DUBPLATE_ADMIN_EMAIL` address from step 4 and `--admin`. On a removed
    member's address the verb reactivates the row with the flag, so a box that
    already has an admin never runs it. The verb requires `--name` and
    `--username` as well as the address:

    ```sh
    dubplate-server member list
    dubplate-server member add admin@example.org --admin --name "Ada Admin" --username ada
    ```

    Run both as the service user through `systemd-run`, carrying the serve
    unit's own filesystem, privilege, and address-family properties. A hand-run
    verb never runs as the bare binary under root, because the unit's guarantees
    belong to the unit. On the host:

    ```sh
    systemd-run --wait --pipe --collect \
      -p User=music -p EnvironmentFile=/etc/dubplate/server.env \
      -p NoNewPrivileges=yes -p PrivateTmp=yes -p ProtectSystem=strict \
      -p ProtectHome=yes -p ProtectKernelTunables=yes \
      -p ProtectKernelModules=yes -p ProtectControlGroups=yes \
      -p RestrictNamespaces=yes -p RestrictRealtime=yes \
      -p RestrictSUIDSGID=yes -p LockPersonality=yes \
      -p MemoryDenyWriteExecute=yes -p SystemCallFilter=@system-service \
      -p SystemCallArchitectures=native -p AmbientCapabilities= \
      -p CapabilityBoundingSet= -p UMask=0027 \
      -p PrivateDevices=yes -p ProtectClock=yes \
      -p ProtectKernelLogs=yes -p ProtectHostname=yes \
      -p ProtectProc=invisible -p RemoveIPC=yes \
      -p 'SystemCallFilter=~@privileged @resources' \
      -p 'RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX' \
      -p 'ReadWritePaths=/var/lib/dubplate/auth /var/lib/dubplate/store' \
      /usr/local/bin/dubplate-server member add admin@example.org --admin \
        --name "Ada Admin" --username ada
    ```

    Replace the `member add ...` arguments with `member list` to run that verb
    the same way. `member remove`, `member demote`, and `settings reset` run
    through this form too. `settings reset` deletes a stored value even when
    the environment file sets the key, so it clears a value the file
    contradicts; `serve` seeds the file's value again at its next start. The
    `ReadWritePaths` line is the grant step 5 describes.
11. **Run `doctor`.** Use the same `systemd-run` command as step 10 with
    `doctor` as the verb, and leave out the `RestrictAddressFamilies` line.
    The `bind addresses` row reads the interface table over a netlink socket,
    which the restriction denies. With the restriction in place the row reads
    `not checked: route ip+net: netlinkrib: address family not supported by
    protocol` and fails `doctor`, so the unit itself keeps the restriction and
    only this check leaves it off. `doctor` exits 0 only when every row
    passes. The unit is up, so `boundary probe` should read `refused`. The
    probe skips an address you listed as a trusted proxy in step 8, and the row
    says so.
12. **Sign in.** Open `https://music.example.org/dubplate/login`, with your own
    host, and request a link for the admin address from step 10. An admin adds
    members at `https://music.example.org/dubplate/members`. That page answers
    `404 page not found` to anyone not signed in as an admin, and so does `/`.

`dubplate-server check` is the short form of the configuration wall. It prints
`configuration: ok` and the store state, and exits 0 when `Load` accepts the
environment. It runs none of the checks that need the filesystem or the
network, so it never replaces step 11.

## Bring in music already on disk

`folder-admit` hands the albums of a folder on the host to the running server,
which checks, matches, and admits each one as it does a member's upload. The
command reads the folder and never changes it. It refuses to start unless
`serve` is running, and it refuses a folder inside the library or staging.
Each directory that directly holds FLAC files is one album. `--member` names
the member the albums are added by, and their bytes count toward that member.
The library's quota and free-space floor apply, and a member's own overrides
don't.

1. **Put the folder where the service user can read it.** The `music` user
   needs read access to every file, and the folder must lie outside `/home`,
   which the unit's `ProtectHome=yes` hides. A folder such as `/srv/import`
   works.
2. **Look before you run.** Run the command with `--dry-run` first. It prints
   one `would hand over` line for each album and a `left out` line for each
   directory it skips, and writes nothing.
3. **Run it.** Use the `systemd-run` form from install step 10, with two
   changes: the `ReadWritePaths` line grants the store and staging, and
   `PrivateNetwork=yes` replaces the `RestrictAddressFamilies` line, since
   only the server asks MusicBrainz anything:

   ```sh
   systemd-run --wait --pipe --collect \
     -p User=music -p EnvironmentFile=/etc/dubplate/server.env \
     -p NoNewPrivileges=yes -p PrivateTmp=yes -p ProtectSystem=strict \
     -p ProtectHome=yes -p ProtectKernelTunables=yes \
     -p ProtectKernelModules=yes -p ProtectControlGroups=yes \
     -p RestrictNamespaces=yes -p RestrictRealtime=yes \
     -p RestrictSUIDSGID=yes -p LockPersonality=yes \
     -p MemoryDenyWriteExecute=yes -p SystemCallFilter=@system-service \
     -p SystemCallArchitectures=native -p AmbientCapabilities= \
     -p CapabilityBoundingSet= -p UMask=0027 \
     -p PrivateDevices=yes -p ProtectClock=yes \
     -p ProtectKernelLogs=yes -p ProtectHostname=yes \
     -p ProtectProc=invisible -p RemoveIPC=yes \
     -p 'SystemCallFilter=~@privileged @resources' \
     -p PrivateNetwork=yes \
     -p 'ReadWritePaths=/var/lib/dubplate/store /srv/music/staging' \
     /usr/local/bin/dubplate-server folder-admit --member ada@example.org /srv/import
   ```

   The command stages two albums at a time, so staging needs free space the
   size of the folder. It prints one line an album as each one ends:
   `admitted`, `already present`, or `left out` with the reason. A second run
   over the same folder admits nothing twice. Only one run goes at a time; a
   second one exits 75 and names the run's job.
4. **Name the release of an album left out with no confident match.** Its
   line lists up to three closest releases by MusicBrainz id. Run the command
   again on that album's own directory with `--release <id>`. A run never
   admits an album with tracks missing, whatever the library's setting says:
   fix the files, then run it again.

The admitted albums' covers and artist photos belong to no member, so only an
admin changes them.

## Upgrade a box that holds a roster file

The store replaced the roster file. A fresh install never meets this section.
Follow it on a box that ran an earlier build, whose roster file holds the
admin. The store starts empty, so `member add --admin` into the
empty store is the bootstrap, and you re-add every other member afterward. Run
each verb through the `systemd-run` command in install step 10, with the store
leaf granted.

1. Take the rollback copies (see [The rollback copies](#the-rollback-copies)),
   then run `deploy.sh --apply`. The rendered environment file has no roster
   row, the deploy checks that the host holds the `store` leaf, and it
   starts no unit but the table install's.
2. Run one supervised start and stop of the unit. The start creates the store.
   `doctor`'s `members` row then fails and names `member add --admin`, as
   expected at this point.

   ```sh
   systemctl start dubplate-server-serve.service
   systemctl stop dubplate-server-serve.service
   ```

3. Move the roster file aside, inside its leaf. The new name keeps the old file
   for reference and for a rollback, and no build of this release reads it.

   ```sh
   mv /var/lib/dubplate/roster/roster.json \
      /var/lib/dubplate/roster/roster.json.pre-username
   ```

   `mv` keeps the file's mode `0600` and its owner `music`.
4. Add the admin with the `member add` command from install step 10, taking the
   admin's address, display name, and `streamer_username` from the aside file:

   ```sh
   /usr/local/bin/dubplate-server member add ADDRESS --admin \
     --name "NAME" --username USERNAME
   ```

5. Run `member list` the same way. It shows exactly one member, the admin. Then
   run `doctor` as in install step 11, which exits 0.

Nothing in this upgrade enables the unit, and apart from the supervised start
in step 2 nothing starts it. A re-run after a rollback finds the admin already
stored: `member add` refuses it as a duplicate, which is correct, and `member
list` showing that admin is the pass condition. Add the other members
afterward with `member add` (without `--admin`) or on the members page.

### Rolling back past the store

The rollback copies restore the previous binary, environment file, and units.
That binary predates the username flag the upgrade used, so the rollback
re-creates no admin. Step 3 moved the roster file aside unchanged, so move it
back:

```sh
mv /var/lib/dubplate/roster/roster.json.pre-username \
   /var/lib/dubplate/roster/roster.json
```

The previous unit grants the `roster` leaf, which the deploy left on the box.
The `store` leaf stays on disk, unread by the previous binary.

## The doctor rows

`doctor` prints one line per row and exits 1 when any row fails.
This section lists the rows by what they prove and what they cannot. A row
that prints `not checked` adds no failure of its own, because the row that
owns the cause reports it.

### The wall and the sources

Each owned key, reserved class, integration class, and threshold prints one
row, in that order. An owned key reads `ok`, `missing`, or `invalid: <reason>`.
The identity source reads `active`, `inactive`, or `unsatisfied: <key>
missing` naming every failing key, and never prints a value, since the source's
keys include secrets. The `members` row reads `no store yet; start
serve, then member add --admin` before the first start, `members: <n>, admins:
<m>` once the store holds members, and `not read` for a store the `store` row
cannot vouch for. It fails with `no members; run dubplate-server member add
--admin` or `members: <n>, admins: 0; run dubplate-server member add --admin`
when nobody can add a member through the page. The `DUBPLATE_ADMIN_EMAIL` row
reads `ok` when the address names a live admin. It starts `warning:` and does
not fail `doctor` when the address names a removed member, no member, or a
member without the admin flag. An empty roster adds no warning there, since the
`members` row already fails.

### The state rows

- `store` reads `absent`, `current (v<N>)`, `older ...`, or a failing state
  such as `busy: acquired by pid <n>`, `refused`, or `newer`. A store absent from
  a fresh install is not a failure.
- `unidecode` reads `ok (1.4.0)`, `missing: run dubplate-server unidecode
  install`, or `invalid: ...`. It proves the table loads and passes its
  checksum. It does not prove the matcher's output.

### The boundary rows

These four rows print after `unidecode` and before the settings rows. Each
prints exactly one line.

#### `client ip`

Reads `direct` when the trusted proxy class is off, and
`trusted proxy: <header> from <n> address(es)` when it is on and its values
resolve. It reads `invalid: ...` and fails when an address entry is empty, is
not an IP address, is a network, carries a zone, or is the unspecified
address, or when the header name is one the strip removes or the shell
depends on. It names a count, never an address. It reads `not checked` when
the wall refused the environment.

#### `web`

Runs the same web resolution serve runs at startup: the theme match and
palette, the branding value, and the operator stylesheet. It reads `ok` or
`invalid: <reason>`. Because it calls the same function, `doctor` and `serve`
cannot disagree about whether the web surface starts. It writes nothing.

#### `bind addresses`

Reads `<address> present` for each address in `DUBPLATE_SERVE_BIND_ADDRS`
(default `127.0.0.1`), or `<address> not on any interface`, which fails. The
listener binds with `IP_FREEBIND`, so an address the host lacks raises no error
at start. This row is the only place its absence shows. A loopback address
always counts present.

#### `boundary probe`

Dials each bind address on `DUBPLATE_SERVE_PORT` (default 8080), from that same
address, and sends one request carrying every header the ingress strip exists
to remove. The probe route answers with counts only. Per address:

| Reading | Meaning | Fails? |
| --- | --- | --- |
| `refused` | Every count is zero: the strip removed each header. | No |
| `no listener` | The dial was refused or timed out. This is the expected reading before the unit starts. | No |
| `not probed (not on any interface)` | The host lacks the address. The `bind addresses` row fails for it. | No |
| `passed N identity header(s)`, `passed N forwarded-address header(s)`, or `passed the Connection-listed sentinel` | A header reached the route that the strip should have removed. | Yes |
| `unexpected answer: <status>`, `unexpected answer: timeout` | A status other than 200, a body that is not the three counts, or a connection that accepted and never answered. | Yes |
| `<address> not probed: a trusted proxy` | The address is in the trusted proxy set, and the route refuses a trusted peer by design. | No |

When any address answered, the row ends with `proves this server's strip,
not a proxy's`. The row dials the server directly, so it proves what this
server strips and says nothing about a proxy in front of it. Each dial and each answer is bounded to two seconds.

### The settings rows

One row per registered setting, after the boundary rows, in declaration order.
A row reads its value, its source (`default`, `env-seed`, or another channel),
and its apply mode, for example `"14" (source default, next operation); store
holds no settings yet`. A key the store holds that no code still declares
reads `no longer registered; ignored`.

`DUBPLATE_REAUTH_WINDOW` is a store-homed setting beside the others: how long
after an admin signs in that a sensitive setting change, or adding, removing,
or demoting a member, stays allowed over the API before it asks for a fresh
sign-in. It defaults to `2h`, accepts `5m` to `24h`, and
must stay below `DUBPLATE_SESSION_ABSOLUTE_CAP`. A window at or above the cap
refuses the start.

`serve` applies the environment to the store at every start, before it
listens. An environment value for a setting the store holds no row for becomes
that setting's row, with the source `env-seed`. An `env-seed` row follows the
environment afterward: a changed value replaces it, and removing the value
returns the setting to its default. A row an administrator set is never
changed by the environment. An environment value outside its bounds, or one
that does not parse, refuses the start, and `serve` binds no listener.

One consequence for the data-loss settings: when an environment line that
seeds one of them is removed, the setting returns to its registry default at
the next start. If that default is lower than the value that was in force, the
server deletes the difference. For `DUBPLATE_STORE_LOCAL_SNAPSHOT_KEEP`, that
happens the next time a start migrates the store. For `DUBPLATE_JOB_RETENTION`,
it happens when the next job starts. No floor above the registry's own bound
guards against it, so lower a retention setting on purpose, never by deleting
its line.

Before the first start, a setting you put in the environment reads `...; env
"20" seeds at serve's next start`. An environment value outside its bounds
fails `doctor` and `check` at that point, with the refusal `serve` would
raise, so the first start does not surprise you. A row you cannot vouch for
stays `not checked`.

## Mail

Sign-in links travel by SMTP submission through five keys:
`DUBPLATE_SMTP_HOST`, `DUBPLATE_SMTP_PORT`, `DUBPLATE_SMTP_USER`,
`DUBPLATE_SMTP_PASSWORD`, and `DUBPLATE_SMTP_FROM`. No default host ships.
The port picks the TLS mode: port 465 dials with TLS from the first byte, and
every other port opens a plain connection and requires STARTTLS before it
sends credentials. `doctor` does not dial the mail host, so send a test link
before you rely on it.

The server requires authenticated submission over TLS. It always signs in
with the user and password, and it never sends over a connection without
TLS. A relay that accepts mail without credentials, or without TLS, cannot be
configured. That rules out a local mail server on port 25 with no
authentication, so point the keys at a submission service that
authenticates.

### Example one: a mailbox provider, no Cloudflare account

Use the provider's submission port with STARTTLS and an app password. Most
providers refuse the account password and accept only an app password.

```sh
DUBPLATE_SMTP_HOST=smtp.mail.example.net
DUBPLATE_SMTP_PORT=587
DUBPLATE_SMTP_USER=music@example.org
DUBPLATE_SMTP_PASSWORD=<app password>
DUBPLATE_SMTP_FROM=music@example.org
```

The sending domain's SPF and DKIM records already cover the provider if the
domain sends its mail through that provider. Nothing new to publish.

### Example two: Cloudflare Email Service

Cloudflare Email Service accepts SMTP submission on `smtp.mx.cloudflare.net`
over implicit TLS. The user is the literal string `api_token`, and the
password is a Cloudflare API token with the Email Sending edit permission.
The service was in beta when this runbook was written.

```sh
DUBPLATE_SMTP_HOST=smtp.mx.cloudflare.net
DUBPLATE_SMTP_PORT=465
DUBPLATE_SMTP_USER=api_token
DUBPLATE_SMTP_PASSWORD=<Cloudflare API token>
DUBPLATE_SMTP_FROM=music@example.org
```

Onboard the sending domain in Email Service first. Until you do, Cloudflare
limits sends to destination addresses you have verified in your account.

Some VPS providers block outbound 465 by default; check from the host.
Cloudflare's endpoint offers 465 only, so on a host that blocks 465, use
example one.

### The mail ceiling and the unknown-address answer

`DUBPLATE_UNKNOWN_ADDRESS_ANSWER` is `generic` by default, and the second value
is `kind`. The default gives a member and a stranger the same answer, which says
a link is on its way if the address belongs to a member, so it hides who is a
member. `kind` answers the two differently. Three facts follow from how `kind`
and the limits compose.

#### The kind answer reveals two things

For an address that no member holds, it returns the first admin's name and
address. It also tells a stranger whether an address is a member: a known
address gets a sent answer, an unknown one gets the admin contact. Keep
`generic` if who is among the members is private.

#### The enumeration bound is per client only

Each client address may make `DUBPLATE_LINK_REQUESTS_PER_CLIENT_PER_HOUR`
requests (default 20) before it is refused. A person with many client addresses
is not stopped by that bound alone.

#### The global mail ceiling is a group-wide lockout lever

`DUBPLATE_LINK_MAIL_CEILING_PER_HOUR` (default 60) bounds all outbound link
mail together. Whoever spends it stops sign-in mail for every member until the
hour turns. Under the kind answer, a known address past the ceiling gets a
rate-limited answer while an unknown address still gets the admin contact, so
the two stay distinguishable. With 11 or fewer members at the default rates,
per-address limits (`DUBPLATE_LINK_REQUESTS_PER_ADDRESS_PER_HOUR`, default 5)
keep the total under the ceiling (11 times 5 is 55), so the lever works only on
a larger group. If you raise the per-address limit or grow past 11 members,
raise the ceiling with it.

## The trust boundary

The server holds two separate facts about a request. The peer
address is the TCP peer, the only input to any trust decision. The reported
client IP is derived, and it feeds the rate limiter and the log only. A
proxy in front of the server changes who the peer is, and this section says
what you must configure so the derived address stays honest.

### The peer address and the reported client IP

The peer address is the request's `RemoteAddr` with its port removed. No
header changes it. The trusted-proxy allowlist compares against it.

The reported client IP equals the peer address unless the trusted proxy class
is on. With the class on, the configured header is read only when the peer is
one of the configured proxy addresses. A header from any other peer is
discarded unread. The server parses a multi-hop value right to left and takes
the first hop that is not itself a configured proxy, because each proxy
appends to the right. It reads every line the header arrives on, since a proxy
that appends its own line is ordinary.

### Configuring a trusted proxy

```sh
DUBPLATE_TRUSTED_PROXY_ENABLED=true
DUBPLATE_TRUSTED_PROXY_ADDRS=192.0.2.10,192.0.2.11
DUBPLATE_TRUSTED_PROXY_HEADER=Cf-Connecting-Ip
```

`DUBPLATE_TRUSTED_PROXY_ENABLED=false` is direct mode, and with it false the
two other keys must stay unset. Direct mode is right only when browsers
connect to the server itself, so that each request's peer is the member's own
address. Behind any proxy or tunnel, direct mode keys every member on the
proxy's address, and one client can spend the per-client sign-in limits for
the whole group. Configure any front as a trusted proxy. A front on the same
host connects from loopback and may dial `127.0.0.1` or `::1`, depending on
how it resolves its upstream, so list both:

```sh
DUBPLATE_TRUSTED_PROXY_ADDRS=127.0.0.1,::1
```

Each address must be a single IP
address. A network such as `192.0.2.0/24` is refused: trust is pinned to the
addresses you observe, never widened to a range. A zone, an empty entry, and
the unspecified address are refused too. The header name must be an HTTP token
that the strip does not remove and the shell does not depend on. `Forwarded`
is refused, because its `for=` form is not an address list.

Other self-hosted servers take the same approach. Authelia's proxy documentation requires a reverse proxy to remove and replace
`X-Forwarded-For` when it arrives from an untrusted client, and warns that a
rule keyed on the header can otherwise be hijacked. It adds that a cloud proxy
must be made to do the same. Miniflux pairs its `AUTH_PROXY_HEADER` with an
explicit `TRUSTED_REVERSE_PROXY_NETWORKS` setting, which is the same shape as
this class.

### What the proxy must do

The proxy must overwrite the configured header, or append to it. A proxy
that passes the header through unchanged hands the client's own value to the
server, and the server then reads a client-chosen address from a trusted
peer. Check the proxy's documentation for this behavior, since the probe
cannot.

Two common defaults pass the client's value through:

- nginx's `proxy_pass` alone forwards a client's `X-Forwarded-For`
  unchanged. Set the header yourself, as the nginx example in
  [Example fronts](#example-fronts) does.
- Fastly sets `Fastly-Client-Ip` only when a request arrives without one, so
  a client can choose its value through Fastly. Name it as the configured
  header only if your Fastly service overwrites it on every request.

#### Every group 2 name survives from a trusted peer

The strip's second group holds the forwarded-address headers
(`X-Forwarded-For`, `X-Real-Ip`, `Forwarded`, the `X-Forwarded-Host`, `-Proto`,
and `-Prefix` names, and the client-address headers that Cloudflare, Fastly,
and Azure set). From a trusted peer none of them is removed, not only the
configured one. Nothing reads the others yet, and a later feature that does
must not assume they came from the proxy.

#### A hop may carry a port

`203.0.113.9:4711` and `[2001:db8::1]:443` keep their address and drop the
port, so a proxy that appends the client's port does not collapse every client
onto one rate-limit key. A hop with a zone, or one that parses as neither an
address nor an address and port, ends the scan and returns the peer address. A
bracketed address with no port, `[2001:db8::1]`, is such a hop.

#### The probe route has a residual under a proxy you did not configure

The `boundary-probe` route under the owned prefix answers only a peer that is
loopback or one of the bind addresses, and never a trusted proxy. A proxy on
the same host that you did not list as trusted connects from loopback, so it
can relay a stranger's request to the route. The route then answers that
stranger with three counts. No header value or address appears in the answer,
and a secret or second gate would cost more than that leak is worth. List a
same-host proxy as trusted, which closes the route to it.

#### Sign-in requires HTTPS

The session cookie's `__Host-` prefix requires the `Secure` attribute, and a
browser refuses a `Secure` cookie over plain HTTP on any origin but loopback.
An installation reached over HTTP would complete the sign-in flow, set no
cookie, and sign nobody in. The server therefore refuses a
`DUBPLATE_PUBLIC_URL` whose scheme is not `https` unless its host is a loopback
address, and `doctor` shows the source as
`unsatisfied: DUBPLATE_PUBLIC_URL invalid`. Terminate TLS at the proxy.

### Example fronts

Each example terminates TLS for `music.example.org`, forwards to the server on
`127.0.0.1:8080`, and pairs with these rows in `/etc/dubplate/server.env`.
Use the header row the example names.

```sh
DUBPLATE_TRUSTED_PROXY_ENABLED=true
DUBPLATE_TRUSTED_PROXY_ADDRS=127.0.0.1,::1
```

#### Caddy on the same host

Caddy obtains and renews the certificate itself. Its `reverse_proxy` sets
`X-Forwarded-For` to the client's address, so the header row is
`DUBPLATE_TRUSTED_PROXY_HEADER=X-Forwarded-For`.

```text
music.example.org {
	reverse_proxy 127.0.0.1:8080
}
```

#### nginx on the same host

Set both headers explicitly. `X-Forwarded-For` replaces any value the client
sent with the client's address. `Host` keeps the name the browser used, which
the origin check compares against when a browser sends no `Sec-Fetch-Site`
header. The header row is `DUBPLATE_TRUSTED_PROXY_HEADER=X-Forwarded-For`.

```nginx
server {
    listen 443 ssl;
    server_name music.example.org;
    ssl_certificate     /etc/ssl/music.example.org/fullchain.pem;
    ssl_certificate_key /etc/ssl/music.example.org/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
    }
}
```

#### cloudflared on the same host

A Cloudflare Tunnel needs no open inbound port, and Cloudflare's edge
terminates TLS. The edge sets `Cf-Connecting-Ip` to the client's address, so
the header row is `DUBPLATE_TRUSTED_PROXY_HEADER=Cf-Connecting-Ip`. In the
tunnel's `config.yml`:

```yaml
tunnel: <tunnel id>
credentials-file: /etc/cloudflared/<tunnel id>.json
ingress:
  - hostname: music.example.org
    service: http://127.0.0.1:8080
  - service: http_status:404
```

If `cloudflared` runs in a container instead, its connections come from the
container's address. Give the container a fixed address and list that
address in place of the two loopback addresses.

#### Keep credentials out of the front's logs

Music apps send their credentials in the query string of every `/rest` request:
an app password as `apiKey`, or a username with a salted hash as `u`, `t`, and
`s`. The server never logs the query, but a front can, and anyone who reads that
log could use a member's music account. A front writes the query in two places:
its access log, and its error log each time it can't reach the server.

In nginx, define a format in the `http` block that logs `$uri`, which excludes
the query, in place of `$request`, and name it on the server's `access_log`
line. No format changes the error log, so raise its level to `crit`, which leaves
out the errors that quote a request to a stopped server:

```nginx
log_format noquery '$remote_addr - $remote_user [$time_local] '
                   '"$request_method $uri $server_protocol" $status '
                   '$body_bytes_sent "$http_referer" "$http_user_agent"';
access_log /var/log/nginx/music.example.org.log noquery;
error_log /var/log/nginx/music.example.org.error.log crit;
```

Caddy writes errors to its default log even when no `log` directive is set. Put
this filter in the global options block at the top of the Caddyfile:

```text
{
	log {
		format filter {
			request>uri query {
				delete apiKey
				delete u
				delete t
				delete s
				delete p
			}
		}
	}
}
```

Caddy writes an access log only when a site has a `log` directive. If you add
one, give it the same `format filter` block.

A share link's token is in the path, `/share/<token>`, so the logs can still
hold it. Keep them private for that reason.

A sign-in link needs no filter. It carries its token after a `#`, as
`#t=<token>`, and a browser never sends that part of an address.

### A CDN in front of the server

A CDN such as Cloudflare's proxied DNS, Fastly, or Bunny reaches the origin
from many edge addresses, published only as ranges. The trusted proxy class
refuses a range, so the server cannot trust a CDN's edges directly, and a
CDN pointed straight at the server's public address is not supported. Put a
local proxy between the CDN and the server instead:

1. Have the local proxy accept the CDN's client-address header only from the
   CDN's published ranges. In nginx, that is one `set_real_ip_from` line per
   range and `real_ip_header` naming the CDN's header. In Caddy, it is the
   `trusted_proxies` and `client_ip_headers` options of the `servers` global
   option.
2. Have the local proxy set `X-Forwarded-For` to the client address it
   derived. In nginx, the `proxy_set_header X-Forwarded-For $remote_addr;`
   line from the example does this, since `$remote_addr` then holds the
   derived address.
3. Trust only the local proxy, as in [Example fronts](#example-fronts).

The ranges change, so keep the local proxy's list current with the CDN's
published list.

## Browser and presentation notes

Two behaviors differ from what an operator might assume. Both are decided.

### `Referrer-Policy: no-referrer` and older browsers

Every response carries `Referrer-Policy: no-referrer`. The origin check reads
`Sec-Fetch-Site` first and falls back to comparing the `Origin` header's host
with `Host` only when `Sec-Fetch-Site` is absent. A browser that sends no
`Sec-Fetch-Site` header may serialize `Origin` as `null` on a same-origin POST
under `no-referrer`, and the check then refuses the request with 403. The
sign-in form fails for that browser. Current browsers send `Sec-Fetch-Site` and
are unaffected.

### A branding color applies in both color schemes

`DUBPLATE_BRANDING` overrides a theme variable in every theme the bundle
carries, light and dark. A value you set for `--color-neutral` replaces the dark
scheme's value as well, and the document's `theme-color` meta takes the same
value for both. Pick colors that work against both palettes, or declare the
variables the two palettes need separately in the operator stylesheet. A
`--color-neutral` value other than a three- or six-digit hex color leaves every
document with no `theme-color` meta and writes one warning at startup.

## Backup

dubplate makes no backup. You copy a snapshot and the music off the server with
the backup tool you already use, and you put them back by hand. Before the
group starts using 0.8, restore once by the steps in
[Restore a snapshot](#restore-a-snapshot), and check that members can sign in
and albums play. Earlier versions made backups, and their settings are retired:
when a start refuses one and points here, delete that line from
`/etc/dubplate/server.env`.

### What a snapshot holds

`dubplate-server snapshot` writes two things into a folder while the server
runs: the database, as `dubplate.db`, and the stored pictures, under
`pictures/`. It leaves out the rest:

- The music. Back up `DUBPLATE_LIBRARY_ROOT` yourself.
- The lossy copies. The server makes them again.
- The transliteration table. `dubplate-server unidecode install` puts it back.
- The picture sources' tokens. An admin enters them again, as
  [After a restore](#after-a-restore) says.
- The `auth` folder, with the key for app passwords and share links.
  [Restore on a new box](#restore-on-a-new-box) says what its loss costs. Its
  `signout` folder holds one small file for each session a member signed out
  of, so the server refuses a copy of that cookie. The server deletes each file
  two years after the sign-in it names.

`/etc/dubplate/server.env` isn't in a snapshot either. Keep its values in your
password manager.

### Take a snapshot

1. Make a folder for the snapshot, owned by `music` and private to it. The
   database holds every member's name and address, and a snapshot never
   tightens the mode of a folder that already exists.

   ```sh
   install -d -o music -g music -m 0700 /srv/dubplate-snapshot
   ```

   Put it outside staging, the library, and the state directory. The verb
   refuses a folder in the last two. The command in step 2 can't see a folder
   under `/home`, `/tmp`, or `/var/tmp`. Use a folder on a mounted drive
   and not the drive's top, because `lost+found` there stops the run. Give each
   server a separate folder.
2. Run the verb. In short it is
   `sudo -u music dubplate-server snapshot --to DIR`, but the verb also needs
   the server's settings, and only root can read `/etc/dubplate/server.env`.
   `systemd-run` loads them and drops to `music`:

   ```sh
   systemd-run --wait --pipe --collect \
     -p User=music -p EnvironmentFile=/etc/dubplate/server.env \
     -p NoNewPrivileges=yes -p PrivateTmp=yes -p ProtectSystem=strict \
     -p ProtectHome=yes -p PrivateDevices=yes -p PrivateNetwork=yes \
     -p CapabilityBoundingSet= -p UMask=0077 \
     -p 'ReadWritePaths=/var/lib/dubplate/store /srv/dubplate-snapshot' \
     /usr/local/bin/dubplate-server snapshot --to /srv/dubplate-snapshot
   ```

   A run that works prints one line, such as `/srv/dubplate-snapshot/dubplate.db:
   12 pictures copied, 840 already there`.
3. Read the exit status:

   | Status | Meaning |
   | --- | --- |
   | 0 | The database and the pictures are in the folder. |
   | 1 | The run failed, the folder was refused, or a stored picture is damaged or missing. The message says which. |
   | 75 | Another snapshot is running. Wait for it to end. |

4. Copy the folder off the server, then copy the music. In that order, an album
   added in between is in the music but not in the database, and you can add it
   as [After a restore](#after-a-restore) says. The other order
   can leave the database listing an album the copy lacks. Don't repair or edit
   an album between the two copies, or the database and the files can disagree
   about it.

Each snapshot replaces the database in the folder, so keep dated copies off the
server. With only the newest copy, a mistake you notice late is already in it.
Each copy holds every member's name and address, so encrypt it or keep it where
only you can read it.

To take snapshots on a schedule, put the properties from step 2 in a service of
type `oneshot` and start it from a timer. Stop that timer before you start a
server on an empty or rebuilt state directory, and leave it off until the
restore is done. A snapshot of a new, empty store exits 0 and replaces the good
database. Don't [deploy](#the-rollback-copies) during a snapshot.

#### When a snapshot names a picture

A run that finds a damaged or missing picture still puts the new database in
place. It names the path of each such picture in the server's `pictures` folder
and exits 1. It never replaces a copy in your snapshot folder with a damaged
one.

A picture's name is the SHA-256 of its bytes, so you can check any copy. This
prints each picture under a folder whose bytes don't match its name, and prints
nothing when all of them do:

```sh
find /srv/dubplate-snapshot/pictures -name '*.jpg' -exec sha256sum {} + |
  awk '{ n = $2; sub(".*/", "", n); if (n != $1 ".jpg") print $2 }'
```

Run it now and then, since a snapshot compares only the size of a picture it
already copied. Delete a damaged copy from the snapshot folder, and the next run
copies the picture again.

To repair the server's picture, find a copy that passes the check in the
snapshot folder or an older backup, and put it at the path the run named:

```sh
install -d -o music -g music -m 0700 /var/lib/dubplate/pictures/<2 hex>
install -o music -g music -m 0600 /srv/dubplate-snapshot/pictures/<2 hex>/<hash>.jpg \
  /var/lib/dubplate/pictures/<2 hex>/<hash>.jpg
```

With no good copy, move the damaged file out of the `pictures` folder and have a
member choose that cover or photo again. The server writes no picture over a
file that already has its name, and it doesn't look for a lost one by itself.

### Restore a snapshot

Use the version of dubplate that took the snapshot, or a later one. A later one
migrates the database when it starts, and an older one refuses it. Run these
commands as root, with your copy of the snapshot at `/srv/dubplate-snapshot`.
Make that folder first, as in step 1 of [Take a snapshot](#take-a-snapshot), so
that no one else on the box can read the members' addresses. Before you stop
the server, check the copy's pictures by their names, as in [When a snapshot
names a picture](#when-a-snapshot-names-a-picture).

1. Take the site out of the front proxy, or stop the proxy if it serves nothing
   else. It stays closed until step 10, so that no one signs in with access you
   have yet to remove. Then stop the server, and any timer that runs a
   `dubplate-server` verb:

   ```sh
   systemctl stop dubplate-server-serve.service
   ```

   Stopping a timer doesn't stop a run it already started, so check that no
   `dubplate-server` process is left:

   ```sh
   pgrep -a dubplate-server
   ```

2. Move the old database folder aside whole, and make an empty one. The old
   `dubplate.db-wal` and `dubplate.db-shm` must not sit beside the new database,
   because SQLite would read them as part of it. If `db-before-restore` is left
   from an earlier restore, move it away first.

   ```sh
   mv -T /var/lib/dubplate/store/db /var/lib/dubplate/db-before-restore &&
   install -d -o music -g music -m 0700 /var/lib/dubplate/store/db
   ```

3. Copy the database in:

   ```sh
   install -o music -g music -m 0600 /srv/dubplate-snapshot/dubplate.db \
     /var/lib/dubplate/store/db/dubplate.db
   ```

4. Copy the pictures back:

   ```sh
   cp -R /srv/dubplate-snapshot/pictures/. /var/lib/dubplate/pictures/
   ```

5. Set the owner and the modes, folders 0700 and files 0600:

   ```sh
   chown -R music:music /var/lib/dubplate/store /var/lib/dubplate/pictures
   find /var/lib/dubplate/store /var/lib/dubplate/pictures -type d -exec chmod 0700 {} +
   find /var/lib/dubplate/store /var/lib/dubplate/pictures -type f -exec chmod 0600 {} +
   ```

   The server refuses to start when `store` has another owner or mode, or when
   others can open `pictures`. It can't open a database that root owns.
6. If you lost the music too, copy it back to `DUBPLATE_LIBRARY_ROOT`, owned by
   `music`. If you kept it, copy the staging folder somewhere else. The server
   deletes an upload the restored database doesn't know, so an upload made since
   the snapshot that isn't yet in the library is lost without that copy.
7. Replace both sign-in secrets in `/etc/dubplate/server.env`. Make each new
   value with `openssl rand -base64 48`, and leave the previous ones empty:

   ```sh
   DUBPLATE_MAGIC_LINK_SECRET=<a new value>
   DUBPLATE_MAGIC_LINK_SECRET_PREVIOUS=
   DUBPLATE_SESSION_SECRET=<another new value>
   DUBPLATE_SESSION_SECRET_PREVIOUS=
   ```

   The old secrets could let a sign-in link or a session work again that had
   ended since the snapshot. A value in a `_PREVIOUS` row keeps the old secret
   working. If `scripts/deploy.sh` writes your file, replace the values in its
   secret store too, or the next deploy puts the old ones back.
8. Remove again the access that ended since the snapshot. Until you do, a removed
   member is a member again, a demoted admin is an admin again, and a removed app
   password or share link works again. Run each verb in the `systemd-run` form of
   install step 10. If one says the store is at an older version and to start
   serve, do step 9 first, and then this step while the front is still closed.

   1. If the snapshot's only admin has been removed or demoted since, add the
      new admin first, with `member add` and `--admin`. The server always keeps
      one admin. `member add` refuses an address that is already a member's, so
      run `member remove` on that address before it.
   2. Run again every `member remove`, `member demote`, and `settings reset` made
      since the snapshot.
   3. List the members who removed an app password or a share link since the
      snapshot. This needs the `sqlite3` command:

      ```sh
      sqlite3 -readonly /var/lib/dubplate/db-before-restore/dubplate.db "
        ATTACH '/srv/dubplate-snapshot/dubplate.db' AS snap;
        SELECT u.address FROM app_passwords o
          JOIN snap.app_passwords n USING (id) JOIN users u ON u.id = o.user_id
          WHERE o.revoked_at IS NOT NULL AND n.revoked_at IS NULL
        UNION SELECT u.address FROM shares o
          JOIN snap.shares n USING (id) JOIN users u ON u.id = o.user_id
          WHERE o.deleted_at IS NOT NULL AND n.deleted_at IS NULL;"
      ```

      On a new box, or when the old database can't be read, this can't find
      them, so ask the members.
   4. For each member listed who is still a member, run `member remove` and then
      `member add`. That ends all their app passwords and share links. It also
      deletes their preferences and takes them off the playlists they help edit.
9. Start the server:

   ```sh
   systemctl start dubplate-server-serve.service
   ```

10. Open the front proxy again, and follow [After a restore](#after-a-restore).

Keep `db-before-restore` and any copy of staging until members have signed in
and albums play. Then delete them, and delete the snapshot from
`/srv/dubplate-snapshot` if you don't take snapshots there.

#### Restore a copy the server took

The server copies its database to `/var/lib/dubplate/store/snapshots/` before it
migrates, as `pre-migrate-v<N>.db`, where `<N>` is the database's version. The
restore command of earlier versions left copies there too, as
`pre-restore-*.db`. When the database is gone and such a copy exists, the server
refuses to start, and its message names the newest one. If you have a newer
snapshot, restore that.
Otherwise, follow the steps above with the copy in place of
`/srv/dubplate-snapshot/dubplate.db`, and skip step 4. If `store/db` is already
gone, run only the `install` command of step 2. Copy the file out of `snapshots`
first, because a later migration can delete it.

#### Clear a restore that never finished

Earlier versions had a restore command, which left a `restore-intent` file in
`/var/lib/dubplate/store` while it worked. If one is still there, every verb
that opens the store refuses and names the file. Finish the restore by hand:

1. Do steps 1 to 7 of [Restore a snapshot](#restore-a-snapshot). If `store/db`
   is already gone, run only the `install` command of step 2.
2. Move everything in `store/staging`, and any file in `store/snapshots` whose
   name starts with `discarded-`, to a folder outside `store`. One of them can
   be the only copy of a database.
3. Delete `store/restore-intent` last. While it exists, nothing can start on a
   half-restored store.
4. Go on from step 8 of [Restore a snapshot](#restore-a-snapshot).

### Restore on a new box

Install the server by the steps in this runbook, and start it once so that it
makes an empty store. Don't add an admin, since the snapshot brings the
members. Then [restore the snapshot](#restore-a-snapshot).

The new box has a new key for app passwords and share links, because the old one
was in the `auth` folder. These things change for members:

- App passwords stop working. Each member removes the old ones and makes new
  ones for their music apps.
- Share links keep playing until they expire, at most 30 days after they were
  made, but they leave their owner's list. A link its owner deleted since the
  snapshot plays again too, and it shows in no list to delete it from. To end one
  early, run `member remove` and add the member again, as in step 8 of the
  restore. If that member is the only admin, add another admin first.

A restore on the same box keeps the key, so app passwords and the list of share
links go on working.

### After a restore

Members sign in again by mail after any restore.

No snapshot holds a picture source's token. On a new box, an admin enters each
one again on the web, on the page where it was first saved. Until then, a source
that needs a token finds nothing.

A restore brings the members and the settings back as they stood when the
snapshot was taken. Step 8 removes again the access that ended since then. Check
`member list` against the other changes: add again each member or admin added
since the snapshot, and make any other settings change again.

An album added since the snapshot is in the library but not in dubplate. To
bring it back, move its folder out of the library and run
[`folder-admit`](#bring-in-music-already-on-disk) on it. Keep the folder until
you have checked the album's scans, which `folder-admit` leaves behind.

A database restored without its library can name an album the library doesn't
hold. When a repair of that album left its files in staging, the server keeps
them and logs `kept the folder of a repair, whose album isn't whole in the
library`. The record's `folder` is the repair's folder under staging,
`repair/<id>`. Its `state` says how the repair ended, its `place` is the album's
folder in the library, and its `cause` is what the check found.

An album's name comes from a member or a tag, and it can hold characters the
shell acts on. To use a path from the log in a command, write it in Bash's
`$'...'` form:

1. If the log put the value in double quotes, take those two quotes off.
   Otherwise, change each `\` in it to `\\`.
2. Change each `'` to `\'`.
3. Put `$'` before it and `'` after it.

For example, `place="/srv/music/Boston/Don't Look Back"` becomes
`$'/srv/music/Boston/Don\'t Look Back'`.

If your backup leaves staging out, that folder can be the only copy of the album. If
the cause is that the server couldn't open or read the library or the database,
fix that first, since the album may be in place. Otherwise, put the album back:

1. Stop the server: `sudo systemctl stop dubplate-server-serve.service`. Stop any
   timer that backs up the music too, since a backup taken now can drop the
   album from your copy. Check that no backup is running. Start that timer again
   once the album plays.
2. Copy the whole `repair/<id>` folder to a directory outside staging and the
   library. If the log names more than one folder with the same `place`, copy
   each, and use the folder with the newest date in step 4. The server deletes
   them once every song is in place, and it doesn't check what a song holds, or
   look for scans and `cover.jpg`.
3. If a folder is already at `place`, move it out of the library too. A move
   onto a folder that exists would put the album inside it. If the parent folder
   of `place` is missing, make it, owned by `music`.
4. Put one copy of the album at `place`, the first of these that exists:
   - When `state` is `done`, the database describes the new files. Move
     `repair/<id>/new` there, or copy the album's folder from your
     backup of the music, or move `repair/<id>/old`.
   - When `state` is anything else, the database describes the files from before
     the repair, and `new` may be a build the server turned down. Copy the
     album's folder from your backup of the music, or move `repair/<id>/old`, or
     move `repair/<id>/new`.

   If your newest backup lacks the album, look in the older ones before you
   go on to the next copy. The last copy in each list keeps the music, but its
   names and tags may differ from the database, and a later repair may refuse it.
5. Make `music` the owner of the album's folder and everything in it.
6. Start the server: `sudo systemctl start dubplate-server-serve.service`. Its
   next pass removes the rest of `repair/<id>`. If the log names the folder
   again, a song the database lists is still missing or empty, and `cause` names
   it.

Keep the copies from step 2 and the folder from step 3 until every song of the
album plays to its end.

Three other records name a repair but no `place`:

- `kept the folder of a repair, whose album can't be read` means the server
  couldn't read the database. Fix that first. The next pass then removes the
  folder or logs its `place`.
- `kept the folder of a repair that never finished` means the restored database
  doesn't hold that repair, or holds it as still open. The tags of the songs in
  `old` or `new` name the album, so look it up in dubplate:
  - If every song plays to its end, delete the folder.
  - If dubplate doesn't list the album, the database is older than the album,
    and the library may still hold its files. Copy the whole `repair/<id>` folder
    to a directory outside staging and the library. If the library has a folder
    for the album, move it out too, because the server won't add an album over a
    folder that is already there. Add the album from the folder you moved out, or
    else from the copy of `new`, or of `old` when there is no `new`. The steps
    are in [Bring in music already on disk](#bring-in-music-already-on-disk).
  - If dubplate lists it but a song is missing, find the album's folder in your
    backup of the music, or in an older one when a repair moved the album since.
    Its path in that copy of the library is its place in the library. Follow the same steps from step 1, with the order for a repair that
    isn't `done`.

  Delete the folder in staging yourself once the album plays, since the server
  keeps one that its database doesn't know. Keep your copies until you have also
  checked the album's scans, which `folder-admit` leaves behind.
- `a repair is unfinished` means the server tries that repair again on its next
  pass. When its `cause` is that the album is neither in the library nor in
  staging, look for `repair/<id>/new`, and put the album back the same way.

An upload can end after its album reached the library and before the database
recorded it. The server then moves the album's folder to `kept/<submission id>`
in staging and logs `kept the album of an upload that ended`, with the kept
folder as `folder` and its old library folder as `place`. The log says so once,
so look in `kept/` after a restore too. That kept folder is the only copy of the
album, and nothing deletes it. To put the album back:

1. Copy `kept/<submission id>` to a folder outside staging and the library, such
   as `/srv/import`, that the `music` user can read. `folder-admit` refuses a
   folder inside staging.
2. Run `folder-admit` on the copy, by the steps in
   [Bring in music already on disk](#bring-in-music-already-on-disk). If the
   album is already in dubplate, skip this step. If `folder-admit` leaves the
   album out and no MusicBrainz release fits it, have a member upload the copy's
   songs on the web. That is the usual way back for separate songs and for an
   album in Unlisted music.
3. Once every song of the album plays to its end, compare the copy with the
   album's folder in the library. `folder-admit` leaves behind every file in a
   folder that holds no songs, such as scans in `Artwork`, rip logs, and
   booklets, so save the ones you want. Then delete the copy and
   `kept/<submission id>`.

When the log says `left a library folder that may not be the ended upload's`,
the server moved nothing, and `cause` says why. Look at the folder at `place`. If
dubplate lists no album there, move the folder out of the library and run
`folder-admit` on it the same way.

When the log repeats `finish the open admission of <submission id>` for an
upload that ended, the server can't read or move that upload's folder, and it
adds no other album until it can. The message names the file. Fix its owner,
its mode, or the disk, then restart the server.

## Deploy

`scripts/deploy.sh` deploys the maintainers' own estate, and a stranger
installs by hand (see [Install order](#install-order)). It reads the
maintainers' workstation age store, and the template it renders carries the
maintainers' public URL and site name. This section describes the script for
the people who run it.

Its HOST is a full ssh target, user and host, and defaults to
`geoff@orpheus.907.life`, the account household-it reaches orpheus with. The
script never signs in as root. Every remote write runs as root through
`sudo -n`, so an account that would prompt for a password fails the step at
once instead of hanging. Each `rsync` writes through `sudo -n rsync`, sets
`root:root` on what it writes, and compares by checksum.

The script reports by default and writes the box only under `--apply`. Run it
as a check first, read what it prints, then apply.

```sh
bash scripts/deploy.sh --check
bash scripts/deploy.sh --apply
```

With no flag, the script behaves as `--check`, so a dropped flag is safe.
Passing both flags is refused. Every mode first refuses a working tree with a
modified tracked file, or with an untracked or ignored file under `cmd`,
`internal`, `web`, `go.mod`, or `go.sum`. The
build's own output, `web/node_modules`, `web/.svelte-kit`, and `web/build`,
is exempt. Run the script from a fresh worktree of the commit you deploy, so
that no stray file stops it. It then builds the `web/` bundle with
`npm ci --ignore-scripts` and the Vite build, and cross-compiles the stamped
binary, all before the first remote write. Each build runs with only `PATH`
and `HOME` in its environment, so no secret the script loaded reaches a
build tool. A dirty tree or a failed build stops the run with nothing on the
box. The build ships no Node and no
Playwright, so the rendered browser gates run on the workstation and never on
the box.

`--check` stops at the render when a bare `NAME=` row names a secret the store
does not hold. Add each missing name to your secrets store, then run `--check`
again.

### The host contract

household-it's `roles/dubplate-host` lays down the directories dubplate
writes: `/srv/music/library`, `/srv/music/staging`, `/var/lib/dubplate/auth`,
and `/var/lib/dubplate/store`, the four its `contract.txt` lists. The script
creates none of them. In every mode, before the build and before the first
remote write, it reads each one over ssh with `stat`. Each must exist and be
owned by `music`, and `auth` and `store` must be mode 0700. A miss, or a host
the script cannot reach, stops the run with nothing written, and the message
names `roles/dubplate-host`. Converge that role on the host, then run the
script again. The script still creates the leaves the contract does not list:
`pictures`, `tokens`, `copies`, and `unidecode`.

### The table install and its rollback

The new binary installs its transliteration table through
`dubplate-server-unidecode.service`, a oneshot unit that runs the live
binary's `unidecode install` under the serve unit's hardening and may write
only `/var/lib/dubplate/unidecode`. The order is:

1. the script copies the new binary to `/usr/local/bin/dubplate-server.new`
   and runs its `version` as a smoke test;
2. it installs the environment file;
3. it keeps the live binary as `/usr/local/bin/dubplate-server.kept`, moves
   the new one over the live path with `mv`, and runs
   `systemctl daemon-reload`;
4. it runs `systemctl start dubplate-server-unidecode.service`, before any
   serve restart.

A failed start copies the `.kept` binary back over the live path and stops
the deploy, so the serve unit keeps a binary that already has its table.
`journalctl -u dubplate-server-unidecode.service` on the box shows why the
install failed. A good start removes the `.kept` copy. `.kept` is the
script's own name: the `.prev` copies below are yours, and no deploy deletes
them. Between the `mv` and the install's end, a serve restart would start the
new binary before its table exists, so leave the serve unit alone during an
apply.

Before the first deploy that carries the unit:

1. **Run `--check` first, and read the install's line.** It prints
   `would run: sudo -n sh -c 'systemctl start dubplate-server-unidecode.service'`,
   and that line is what the apply runs. The install downloads the pinned
   wheel from PyPI on the box, so a `--check` run cannot exercise the
   download or the table build, and the apply takes longer than the check
   suggests. The host's systemd has not been shown to accept the unit's
   whole property list until the first deploy.
2. **Keep the workstation's verified wheel cache.** `make unidecode-wheel`
   fills it in `~/.cache/unidecode` and is a no-op once the cached file
   verifies. It is the offline copy, and the `--from` source if PyPI ever
   removes the 1.4.0 release.
3. **Plan the rollback before the apply, not after it.** Redeploying the
   previous commit is not a rollback. The binary and the environment file move
   together: the old binary refuses the new environment's keys, and the new
   binary refuses the old environment (`Load` requires the selected source's
   keys and rejects every unknown `DUBPLATE_` name). A redeploy of an older
   commit renders the older environment with the older template, which an
   in-between state can leave mismatched. The rollback is a set of copies kept
   from before the apply.

### The rollback copies

Immediately before an apply, on the box, stop any timer that runs a
`dubplate-server` verb, and confirm that neither its service nor a snapshot you
started by hand is running. A version that has to migrate the store waits for a
snapshot only as long as `DUBPLATE_STORE_MIGRATION_WAIT`, and then refuses to
start. Then keep copies of every file the apply rewrites together:

```sh
cp -p /usr/local/bin/dubplate-server /usr/local/bin/dubplate-server.prev
cp -p /etc/dubplate/server.env /etc/dubplate/server.env.prev
install -d -m 0700 /root/dubplate-units.prev
cp -a /etc/systemd/system/dubplate-* /root/dubplate-units.prev/
```

The apply also rewrites the unit files, so the binary and the environment
file are not the whole set. The unit copies sit outside
`/etc/systemd/system`, where systemd would read them as units.

The copies do not cover the directories the apply creates (the state
directory and the leaves outside the host contract), the transliteration
table the install writes, or which units are enabled. A rollback leaves those as the apply left
them.

Each copy keeps its mode and its owner, and the environment file stays 0600
and root-owned. Record the `.prev` binary's version with
`/usr/local/bin/dubplate-server.prev version`.

To roll back:

1. Stop the serve unit if it runs or loops
   (`systemctl stop dubplate-server-serve.service`, then
   `systemctl reset-failed dubplate-server-serve.service`, since
   `Restart=on-failure` loops a failing start).
2. Copy the `.prev` binary and environment file over the live ones together
   (`cp -p <file>.prev <file>` for each), and run `dubplate-server version` to
   see the recorded stamp.
3. Restore the units, then reload systemd:

   ```sh
   rsync -a --delete --checksum --include='dubplate-*' --exclude='*' \
     /root/dubplate-units.prev/ /etc/systemd/system/
   systemctl daemon-reload
   ```

   `--checksum` compares contents, so rsync restores a file the apply changed
   even when its size and timestamp match the copy's. The unit restore also
   deletes a `dubplate-*` unit the apply added, because the copy lacks it. The
   `--exclude='*'` filter protects every other file in
   `/etc/systemd/system` from the delete.
4. Start the serve unit if it ran before, and any timer you stopped.

Leave the copies on the box until the next attended deploy replaces them.

Never preview a rollback by running an older commit's `deploy.sh`. A script
from before commit `c179c99` applies when it gets no flag, so a run meant as a
check writes the box.

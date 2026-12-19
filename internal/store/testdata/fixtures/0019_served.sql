-- Member a1a1..., as 0003's fixture named them, streamed through app
-- password 7171... once from the file's start (served 9191..., which
-- names no track because this fixture holds none) and is past the
-- notice line, so volume_notices holds their row. The member and the
-- app password are inserted only where an earlier fixture did not run
-- first.
INSERT OR IGNORE INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 1, NULL, 1700000000000000, 1700000000000000);

INSERT OR IGNORE INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at, last_used_at, revoked_at)
VALUES (
	x'71717171717171717171717171717171', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'Amperfy on my phone',
	zeroblob(52), x'7474747474747474747474747474747474747474747474747474747474747474', x'7575757575757575',
	1700000000000000, 1700000100000000, NULL
);

INSERT INTO served (id, user_id, credential_id, share_id, track_id, album_id, bytes, served_at)
VALUES (
	x'91919191919191919191919191919191', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'71717171717171717171717171717171',
	NULL, NULL, NULL, 4096, 1700000200000000
);

INSERT INTO volume_notices (user_id, crossed_at, tracks)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 1700000200000000, 1001);

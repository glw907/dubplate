-- Member a1a1..., as 0003's fixture named them, holds a live app password
-- 7171... and a removed one 7272..., whose secret and lookup are cleared.
-- The live one signed in from one address on one day (use 7373...), and
-- an admin set the member's cap to 4. The member is inserted only where
-- an earlier fixture did not run first. The secret bytes are a stand-in
-- of the sealed length; no key opens them.
INSERT OR IGNORE INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 1, NULL, 1700000000000000, 1700000000000000);

INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at, last_used_at, revoked_at)
VALUES (
	x'71717171717171717171717171717171', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'Amperfy on my phone',
	zeroblob(52), x'7474747474747474747474747474747474747474747474747474747474747474', x'7575757575757575',
	1700000000000000, 1700000100000000, NULL
);

INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at, last_used_at, revoked_at)
VALUES (
	x'72727272727272727272727272727272', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'Old tablet',
	NULL, NULL, x'7575757575757575', 1700000000000000, NULL, 1700000200000000
);

INSERT INTO app_password_uses (id, credential_id, address, day)
VALUES (x'73737373737373737373737373737373', x'71717171717171717171717171717171', '192.0.2.10', '2023-11-14');

INSERT INTO app_password_caps (user_id, cap) VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 4);

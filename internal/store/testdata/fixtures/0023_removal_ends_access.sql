-- Member a4a4... held app password 7676... and was then removed, so the
-- trigger revoked it at the removal's time and cleared its secret and
-- lookup. The secret bytes are a stand-in of the sealed length; no key
-- opens them.
INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4', 'removed@example.invalid', 'Removed Member', 'removed', 0, NULL, 1700000000000000, 1700000000000000);

INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at, last_used_at, revoked_at)
VALUES (
	x'76767676767676767676767676767676', x'a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4', 'Amperfy',
	zeroblob(52), x'7777777777777777777777777777777777777777777777777777777777777777', x'7575757575757575',
	1700000000000000, NULL, NULL
);

UPDATE users SET tombstoned_at = 1700000400000000, updated_at = 1700000400000000
WHERE id = x'a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4';

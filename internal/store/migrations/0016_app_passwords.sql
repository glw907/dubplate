-- App passwords (record 0083), the credentials a music app signs in
-- with; internal/apppass owns all three tables.
--
-- secret is the password sealed by AES-GCM: a 12-byte nonce, then the
-- 24-byte plaintext's ciphertext and its 16-byte tag. lookup is the
-- SHA-256 of the plaintext, which an apiKey sign-in finds a row by.
-- key_id is the first 8 bytes of the SHA-256 of the key that sealed
-- secret, so a row sealed under another key reads as unreadable rather
-- than failing to open. A removal sets revoked_at and clears secret and
-- lookup, so a removed password survives in no column. Times are Unix
-- microseconds.
CREATE TABLE app_passwords (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	user_id BLOB NOT NULL REFERENCES users (id),
	name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
	secret BLOB CHECK (secret IS NULL OR length(secret) = 52),
	lookup BLOB UNIQUE CHECK (lookup IS NULL OR length(lookup) = 32),
	key_id BLOB NOT NULL CHECK (length(key_id) = 8),
	created_at INTEGER NOT NULL,
	last_used_at INTEGER,
	revoked_at INTEGER,
	CHECK ((revoked_at IS NULL) = (secret IS NOT NULL)),
	CHECK ((revoked_at IS NULL) = (lookup IS NOT NULL))
) STRICT;

CREATE INDEX app_passwords_by_user ON app_passwords (user_id);

-- One row for each address an app password signed in from on one UTC
-- day, written by a successful sign-in; day is YYYY-MM-DD.
CREATE TABLE app_password_uses (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	credential_id BLOB NOT NULL REFERENCES app_passwords (id),
	address TEXT NOT NULL CHECK (length(address) BETWEEN 1 AND 64),
	day TEXT NOT NULL CHECK (day GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
	UNIQUE (credential_id, address, day)
) STRICT;

-- A member's own cap on live app passwords, set by an admin; a member
-- with no row takes DUBPLATE_APP_PASSWORD_CAP.
CREATE TABLE app_password_caps (
	user_id BLOB NOT NULL PRIMARY KEY REFERENCES users (id),
	cap INTEGER NOT NULL CHECK (cap BETWEEN 0 AND 1000)
) STRICT;

-- Shares (record 0088); internal/share owns both tables.
--
-- A share is one member's link to one song or one album: exactly one of
-- track_id and album_id is set. token is the link's 128 random bits, and
-- lookup its SHA-256, the key a request's token is found by before the
-- two are compared in constant time. description is the member's text,
-- empty when none. created_at, expires_at, paused_at, resumed_at, and
-- deleted_at are Unix microseconds. expires_at is clamped at write to 7
-- days after creation by default and 30 at most. pause_at is the
-- listener count that pauses the share: 50, doubled by the one resume.
-- paused_at is set while it is paused, resumed_at once the member has
-- resumed it, and deleted_at once the member deletes it; a deleted share
-- keeps its row, so the served volume can still name it.
CREATE TABLE shares (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	user_id BLOB NOT NULL REFERENCES users (id),
	token BLOB NOT NULL CHECK (length(token) = 16),
	lookup BLOB NOT NULL CHECK (length(lookup) = 32),
	track_id BLOB REFERENCES tracks (id),
	album_id BLOB REFERENCES albums (id),
	description TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL CHECK (expires_at > created_at),
	pause_at INTEGER NOT NULL CHECK (pause_at > 0),
	paused_at INTEGER,
	resumed_at INTEGER,
	deleted_at INTEGER,
	CHECK ((track_id IS NULL) != (album_id IS NULL))
) STRICT;

CREATE UNIQUE INDEX shares_lookup ON shares (lookup);
CREATE INDEX shares_by_user ON shares (user_id, created_at);

-- One row for each distinct listener a share has drawn: listener is the
-- SHA-256 of the random cookie the share page sets, and first_at, in
-- Unix microseconds, the first audio byte it was sent.
CREATE TABLE share_listeners (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	share_id BLOB NOT NULL REFERENCES shares (id),
	listener BLOB NOT NULL CHECK (length(listener) = 32),
	first_at INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX share_listeners_by_share ON share_listeners (share_id, listener);

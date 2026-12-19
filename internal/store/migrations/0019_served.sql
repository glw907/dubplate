-- Served volume (record 0087); internal/volume owns both tables.
--
-- served holds one row for each audio answer, written when the answer
-- ends, an aborted one included. user_id is the member the bytes count
-- against. credential_id is the app password that signed the request
-- in, and share_id the share a later round serves through; exactly one
-- is set. track_id names the song the answer sent, and album_id the
-- album a zip sent; neither is set when the answer began past the
-- file's first byte or sent nothing. bytes counts the body written.
-- served_at is Unix microseconds. Rows older than 8 days are pruned.
CREATE TABLE served (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	user_id BLOB NOT NULL REFERENCES users (id),
	credential_id BLOB REFERENCES app_passwords (id),
	share_id BLOB CHECK (share_id IS NULL OR length(share_id) = 16),
	track_id BLOB REFERENCES tracks (id),
	album_id BLOB REFERENCES albums (id),
	bytes INTEGER NOT NULL CHECK (bytes >= 0),
	served_at INTEGER NOT NULL,
	CHECK ((credential_id IS NULL) != (share_id IS NULL)),
	CHECK (track_id IS NULL OR album_id IS NULL)
) STRICT;

-- The meter's count reads track_id and album_id from this index alone.
CREATE INDEX served_by_user ON served (user_id, served_at, track_id, album_id);
CREATE INDEX served_by_time ON served (served_at);

-- One row for each member whose distinct tracks in 24 hours are past
-- the notice line: the row is written when the admins are told, renewed
-- when a day-old row finds the member still past it, and removed when a
-- day-old row finds them back under, so each crossing sends one notice
-- and a member sends at most one a day. crossed_at is when the row was
-- written or renewed, in Unix microseconds, and tracks the count then.
CREATE TABLE volume_notices (
	user_id BLOB NOT NULL PRIMARY KEY REFERENCES users (id),
	crossed_at INTEGER NOT NULL,
	tracks INTEGER NOT NULL CHECK (tracks > 0)
) STRICT;

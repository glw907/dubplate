-- A picture is a JPEG the server encoded, stored as the file
-- pictures/<first two hex digits>/<hash in hex>.jpg under the state
-- directory. hash is the file's SHA-256, so a row names its bytes and
-- two covers with one image share a row.
CREATE TABLE pictures (
	id BLOB NOT NULL PRIMARY KEY,
	hash BLOB NOT NULL UNIQUE CHECK (length(hash) = 32),
	width INTEGER NOT NULL CHECK (width > 0),
	height INTEGER NOT NULL CHECK (height > 0),
	bytes INTEGER NOT NULL CHECK (bytes > 0),
	created_at INTEGER NOT NULL
) STRICT;

-- A cover is keyed by exactly one of mb_release_id, for a matched
-- album, or unlisted_submission_id, for an album with no release. Two
-- uploads of one release share the row. submission_id and user_id name
-- the first accepted upload to carry it and its member; user_id is NULL
-- for a row no member brought. state and source carry no CHECK: Go
-- validates both against closed vocabularies, as submissions.state
-- does (0006_intake.sql).
CREATE TABLE covers (
	id BLOB NOT NULL PRIMARY KEY,
	mb_release_id TEXT UNIQUE CHECK (mb_release_id IS NULL OR length(mb_release_id) > 0),
	unlisted_submission_id BLOB UNIQUE REFERENCES submissions (id),
	submission_id BLOB NOT NULL REFERENCES submissions (id),
	user_id BLOB REFERENCES users (id),
	picture_id BLOB REFERENCES pictures (id),
	state TEXT NOT NULL,
	source TEXT,
	credit TEXT,
	license TEXT,
	source_url TEXT CHECK (source_url IS NULL OR source_url LIKE 'https://%'),
	updated_at INTEGER NOT NULL,
	CHECK ((mb_release_id IS NULL) != (unlisted_submission_id IS NULL))
) STRICT;

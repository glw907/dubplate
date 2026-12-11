-- An artist photo row is keyed by exactly one of mb_artist_id, for an
-- artist a matched release credits, or its submission_id and name, for
-- an artist a member entered on an unlisted upload: two members who
-- enter one name get two rows. name is the credited or entered name.
-- submission_id and user_id name the first accepted upload to carry the
-- artist and its member; user_id is NULL for a row no member brought.
-- links is the JSON array of the artist's MusicBrainz URL relations,
-- written once at links_at, and NULL until then. links_tries counts the
-- lookups that failed short of an outage, and links_retry_at is the
-- instant the next may run, NULL before the first failure. The picture columns
-- are covers' (0008_pictures.sql), and as there, state and source carry
-- no CHECK: Go validates both against closed vocabularies.
CREATE TABLE artist_photos (
	id BLOB NOT NULL PRIMARY KEY,
	mb_artist_id TEXT UNIQUE CHECK (mb_artist_id IS NULL OR length(mb_artist_id) > 0),
	name TEXT NOT NULL CHECK (length(name) > 0),
	submission_id BLOB NOT NULL REFERENCES submissions (id),
	user_id BLOB REFERENCES users (id),
	links TEXT CHECK (links IS NULL OR (json_valid(links) AND json_type(links) = 'array')),
	links_at INTEGER,
	links_tries INTEGER NOT NULL DEFAULT 0 CHECK (links_tries >= 0),
	links_retry_at INTEGER,
	picture_id BLOB REFERENCES pictures (id),
	state TEXT NOT NULL,
	source TEXT,
	credit TEXT,
	license TEXT,
	source_url TEXT CHECK (source_url IS NULL OR source_url LIKE 'https://%'),
	updated_at INTEGER NOT NULL,
	CHECK ((links IS NULL) = (links_at IS NULL)),
	CHECK ((links_tries = 0) = (links_retry_at IS NULL))
) STRICT;

CREATE UNIQUE INDEX artist_photos_unlisted ON artist_photos (submission_id, name) WHERE mb_artist_id IS NULL;

-- A carrier row says one accepted submission carries one artist, so a
-- row lists its artists. The first carrier is also on the artist's row.
CREATE TABLE artist_carriers (
	id BLOB NOT NULL PRIMARY KEY,
	submission_id BLOB NOT NULL REFERENCES submissions (id),
	artist_photo_id BLOB NOT NULL REFERENCES artist_photos (id),
	UNIQUE (submission_id, artist_photo_id)
) STRICT;

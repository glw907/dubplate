-- Member state (records 0089 to 0092). internal/stars owns stars and
-- ratings, internal/plays owns plays and now_playing, internal/playlist
-- owns the three playlist tables, internal/playqueue owns both queue
-- tables, and internal/notes owns album_notes.
--
-- Every reference to a track, an album, or an artist cascades, so a
-- catalog removal takes each member row that names the removed row with
-- it. A reference to a member never cascades: removal tombstones the
-- member's row and deletes none of their state (record 0091). Times are
-- Unix microseconds.

-- A star or a rating names exactly one track, album, or artist, once
-- for each member. A rating is 1 to 5; clearing one deletes its row.
CREATE TABLE stars (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	user_id BLOB NOT NULL REFERENCES users (id),
	track_id BLOB REFERENCES tracks (id) ON DELETE CASCADE,
	album_id BLOB REFERENCES albums (id) ON DELETE CASCADE,
	artist_id BLOB REFERENCES artists (id) ON DELETE CASCADE,
	starred_at INTEGER NOT NULL,
	CHECK ((track_id IS NOT NULL) + (album_id IS NOT NULL) + (artist_id IS NOT NULL) = 1)
) STRICT;

-- The unique indexes lead with the item, so a catalog removal's cascade
-- finds its rows by index; a member's own rows are found by user_id.
CREATE UNIQUE INDEX stars_track ON stars (track_id, user_id) WHERE track_id IS NOT NULL;
CREATE UNIQUE INDEX stars_album ON stars (album_id, user_id) WHERE album_id IS NOT NULL;
CREATE UNIQUE INDEX stars_artist ON stars (artist_id, user_id) WHERE artist_id IS NOT NULL;
CREATE INDEX stars_by_user ON stars (user_id);

CREATE TABLE ratings (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	user_id BLOB NOT NULL REFERENCES users (id),
	track_id BLOB REFERENCES tracks (id) ON DELETE CASCADE,
	album_id BLOB REFERENCES albums (id) ON DELETE CASCADE,
	artist_id BLOB REFERENCES artists (id) ON DELETE CASCADE,
	rating INTEGER NOT NULL CHECK (rating BETWEEN 1 AND 5),
	CHECK ((track_id IS NOT NULL) + (album_id IS NOT NULL) + (artist_id IS NOT NULL) = 1)
) STRICT;

CREATE UNIQUE INDEX ratings_track ON ratings (track_id, user_id) WHERE track_id IS NOT NULL;
CREATE UNIQUE INDEX ratings_album ON ratings (album_id, user_id) WHERE album_id IS NOT NULL;
CREATE UNIQUE INDEX ratings_artist ON ratings (artist_id, user_id) WHERE artist_id IS NOT NULL;
CREATE INDEX ratings_by_user ON ratings (user_id);

-- A play's or a now-playing row's app password must be its member's:
-- each references the pair below, so no row can name one member's
-- password under another member.
CREATE UNIQUE INDEX app_passwords_id_user ON app_passwords (id, user_id);

-- One row for each song a scrobble with submission=true reports, kept
-- for the store's life (record 0090). credential_id is the app password
-- that reported it, played_at the time the app gave, and reported_at
-- when the server took it.
CREATE TABLE plays (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	user_id BLOB NOT NULL REFERENCES users (id),
	track_id BLOB NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
	credential_id BLOB NOT NULL,
	played_at INTEGER NOT NULL,
	reported_at INTEGER NOT NULL,
	FOREIGN KEY (credential_id, user_id) REFERENCES app_passwords (id, user_id)
) STRICT;

-- plays_by_track leads with the song, so it serves a member's count of
-- a song and a catalog removal's cascade both.
CREATE INDEX plays_by_track ON plays (track_id, user_id);
CREATE INDEX plays_by_time ON plays (user_id, played_at);

-- One row for each app password, replaced by each scrobble with
-- submission=false. player is the client name the request gave.
CREATE TABLE now_playing (
	credential_id BLOB NOT NULL PRIMARY KEY,
	user_id BLOB NOT NULL REFERENCES users (id),
	track_id BLOB NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
	player TEXT NOT NULL,
	reported_at INTEGER NOT NULL,
	FOREIGN KEY (credential_id, user_id) REFERENCES app_passwords (id, user_id)
) STRICT;

CREATE INDEX now_playing_by_user ON now_playing (user_id);

-- A playlist's id is its wire id (record 0089). comment is empty when
-- there is none. changed_at is the playlist's version: every write to
-- it or its entries sets it.
CREATE TABLE playlists (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	user_id BLOB NOT NULL REFERENCES users (id),
	name TEXT NOT NULL,
	comment TEXT NOT NULL,
	public INTEGER NOT NULL CHECK (public IN (0, 1)),
	created_at INTEGER NOT NULL,
	changed_at INTEGER NOT NULL
) STRICT;

CREATE INDEX playlists_by_user ON playlists (user_id);

-- A playlist's songs, by position from 0. A song may appear more than
-- once. A catalog removal leaves a gap in the positions, which order
-- still reads.
CREATE TABLE playlist_entries (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	playlist_id BLOB NOT NULL REFERENCES playlists (id) ON DELETE CASCADE,
	position INTEGER NOT NULL CHECK (position >= 0),
	track_id BLOB NOT NULL REFERENCES tracks (id) ON DELETE CASCADE
) STRICT;

CREATE UNIQUE INDEX playlist_entries_position ON playlist_entries (playlist_id, position);
CREATE INDEX playlist_entries_track ON playlist_entries (track_id);

-- The members a playlist's owner names to change its songs (record
-- 0092).
CREATE TABLE playlist_collaborators (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	playlist_id BLOB NOT NULL REFERENCES playlists (id) ON DELETE CASCADE,
	user_id BLOB NOT NULL REFERENCES users (id),
	added_at INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX playlist_collaborators_member ON playlist_collaborators (playlist_id, user_id);
CREATE INDEX playlist_collaborators_by_user ON playlist_collaborators (user_id);

-- A member's one saved play queue. current is the index into its
-- entries of the song playing, NULL when none is; position_ms is how
-- far into it. changed_by is the client name that saved it.
CREATE TABLE play_queues (
	user_id BLOB NOT NULL PRIMARY KEY REFERENCES users (id),
	current INTEGER CHECK (current IS NULL OR current >= 0),
	position_ms INTEGER NOT NULL CHECK (position_ms >= 0),
	changed_at INTEGER NOT NULL,
	changed_by TEXT NOT NULL
) STRICT;

CREATE TABLE play_queue_entries (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	user_id BLOB NOT NULL REFERENCES play_queues (user_id) ON DELETE CASCADE,
	position INTEGER NOT NULL CHECK (position >= 0),
	track_id BLOB NOT NULL REFERENCES tracks (id) ON DELETE CASCADE
) STRICT;

CREATE UNIQUE INDEX play_queue_entries_position ON play_queue_entries (user_id, position);
CREATE INDEX play_queue_entries_track ON play_queue_entries (track_id);

-- An album's one note, written by the member who added the album or an
-- admin; user_id is the last writer. Its length limit is enforced in
-- internal/notes.
CREATE TABLE album_notes (
	album_id BLOB NOT NULL PRIMARY KEY REFERENCES albums (id) ON DELETE CASCADE,
	user_id BLOB NOT NULL REFERENCES users (id),
	body TEXT NOT NULL,
	updated_at INTEGER NOT NULL
) STRICT;

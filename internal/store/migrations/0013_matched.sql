-- A matched album's release facts. The ids are MusicBrainz's text as the
-- probe stored it, NULL on an album with no release. A collection holds
-- one album for a release (record 0075), so a second rip of a release
-- it holds is refused by the index. month, day, and original_year are
-- the release's dates as its tags carry them. missing_tracks lists the
-- release's tracks no file paired with, as JSON objects of disc,
-- position, title, and length in seconds; release_links lists its
-- purchase relations as JSON objects of type and url. Each is NULL when
-- it would be empty.
ALTER TABLE albums ADD COLUMN mb_release_id TEXT;
ALTER TABLE albums ADD COLUMN mb_release_group_id TEXT;
ALTER TABLE albums ADD COLUMN month INTEGER;
ALTER TABLE albums ADD COLUMN day INTEGER;
ALTER TABLE albums ADD COLUMN original_year INTEGER;
ALTER TABLE albums ADD COLUMN missing_tracks TEXT CHECK (missing_tracks IS NULL OR json_valid(missing_tracks));
ALTER TABLE albums ADD COLUMN release_links TEXT CHECK (release_links IS NULL OR json_valid(release_links));

CREATE UNIQUE INDEX albums_collection_release ON albums (collection_id, mb_release_id)
	WHERE mb_release_id IS NOT NULL;

-- mb_recording_id is the recording beets calls mb_trackid, and
-- mb_track_id the track on the release beets calls mb_releasetrackid.
ALTER TABLE tracks ADD COLUMN mb_recording_id TEXT;
ALTER TABLE tracks ADD COLUMN mb_track_id TEXT;

-- One artist a credit names. A MusicBrainz artist is one row, found by
-- its id; the name and sort name are the ones the first credit of it
-- carried. sort_key is the sort name folded.
CREATE TABLE artists (
	id BLOB NOT NULL PRIMARY KEY,
	mb_artist_id TEXT,
	name TEXT NOT NULL,
	sort_name TEXT NOT NULL,
	sort_key TEXT NOT NULL
) STRICT;

CREATE UNIQUE INDEX artists_mb_artist_id ON artists (mb_artist_id) WHERE mb_artist_id IS NOT NULL;

-- The artists an album or a track credits, in the credit's order from
-- position 0.
CREATE TABLE album_artists (
	id BLOB NOT NULL PRIMARY KEY,
	album_id BLOB NOT NULL REFERENCES albums (id),
	artist_id BLOB NOT NULL REFERENCES artists (id),
	position INTEGER NOT NULL CHECK (position >= 0)
) STRICT;

CREATE UNIQUE INDEX album_artists_position ON album_artists (album_id, position);

CREATE TABLE track_artists (
	id BLOB NOT NULL PRIMARY KEY,
	track_id BLOB NOT NULL REFERENCES tracks (id),
	artist_id BLOB NOT NULL REFERENCES artists (id),
	position INTEGER NOT NULL CHECK (position >= 0)
) STRICT;

CREATE UNIQUE INDEX track_artists_position ON track_artists (track_id, position);

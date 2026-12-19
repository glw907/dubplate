-- Each collection's music folder id on the wire: an integer a client
-- keeps in its settings, so it survives a restart and VACUUM and is
-- never issued twice. SQLite's implicit rowid may change under VACUUM,
-- and an INTEGER PRIMARY KEY without AUTOINCREMENT reuses ids once its
-- largest row is gone, so the ids come from a counter table whose
-- AUTOINCREMENT key never goes back. The counter keeps no row: each id
-- is inserted, read, and deleted at once, and sqlite_sequence alone
-- remembers the last one issued.
CREATE TABLE wire_id_counter (
	issued INTEGER PRIMARY KEY AUTOINCREMENT
) STRICT;

ALTER TABLE collections ADD COLUMN wire_id INTEGER CHECK (wire_id IS NULL OR wire_id >= 1);

CREATE UNIQUE INDEX collections_wire_id ON collections (wire_id);

-- The collections held before this migration take 1 to n, in the order
-- their rows were written.
UPDATE collections SET wire_id = (
	SELECT count(*) FROM collections AS earlier WHERE earlier.rowid <= collections.rowid
);

INSERT INTO wire_id_counter (issued) SELECT max(wire_id) FROM collections HAVING max(wire_id) IS NOT NULL;

DELETE FROM wire_id_counter;

-- Every collection written after this migration takes the counter's
-- next id, whichever package writes the row, and an id the INSERT named
-- itself is replaced, so no id bypasses the counter. Inside a trigger,
-- last_insert_rowid() is the row the trigger's own INSERT wrote.
CREATE TRIGGER collections_wire_id AFTER INSERT ON collections
BEGIN
	INSERT INTO wire_id_counter (issued) VALUES (NULL);
	UPDATE collections SET wire_id = last_insert_rowid() WHERE id = NEW.id;
	DELETE FROM wire_id_counter;
END;

-- The browse reads find an album's tracks, an artist's albums and
-- tracks, and an artist with no MusicBrainz id by its name and sort
-- name.
CREATE INDEX tracks_album ON tracks (album_id, disc, track);

CREATE INDEX album_artists_artist ON album_artists (artist_id);

CREATE INDEX track_artists_artist ON track_artists (artist_id);

CREATE INDEX artists_name ON artists (name, sort_name) WHERE mb_artist_id IS NULL;

-- An album admitted with no credit, as an unlisted album was, is
-- credited with its artist name, one row for one name, as admission now
-- credits it.
INSERT INTO artists (id, mb_artist_id, name, sort_name, sort_key)
	SELECT randomblob(16), NULL, a.artist, a.artist, min(a.artist_sort_key) FROM albums AS a
	WHERE a.artist != ''
		AND NOT EXISTS (SELECT 1 FROM album_artists AS aa WHERE aa.album_id = a.id)
		AND NOT EXISTS (SELECT 1 FROM artists AS ar WHERE ar.mb_artist_id IS NULL AND ar.name = a.artist AND ar.sort_name = a.artist)
	GROUP BY a.artist;

INSERT INTO album_artists (id, album_id, artist_id, position)
	SELECT randomblob(16), a.id, (
		SELECT ar.id FROM artists AS ar WHERE ar.mb_artist_id IS NULL AND ar.name = a.artist AND ar.sort_name = a.artist
		ORDER BY ar.rowid LIMIT 1
	), 0 FROM albums AS a
	WHERE a.artist != '' AND NOT EXISTS (SELECT 1 FROM album_artists AS aa WHERE aa.album_id = a.id);

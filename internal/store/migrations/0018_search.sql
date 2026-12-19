-- The search index: one row for each artist, album, and track, holding
-- its folded sort key and its name as written, matched by trigram. The
-- folded key finds a name typed without its accents, and the name as
-- written finds one typed with them or in its display order, which an
-- artist's sort key does not share. kind and ref name the row the
-- entry stands for, and a search joins back to it by ref, so an entry
-- whose row is gone matches nothing.
CREATE VIRTUAL TABLE search_index USING fts5 (
	kind UNINDEXED,
	ref UNINDEXED,
	sort_key,
	name,
	tokenize = 'trigram'
);

-- Each row the catalog writes is indexed in the same transaction,
-- whichever statement writes it, so the index cannot fall behind
-- admission. Only admission writes these tables, and it never renames
-- or removes a row.
CREATE TRIGGER artists_search AFTER INSERT ON artists
BEGIN
	INSERT INTO search_index (kind, ref, sort_key, name) VALUES ('artist', NEW.id, NEW.sort_key, NEW.name);
END;

CREATE TRIGGER albums_search AFTER INSERT ON albums
BEGIN
	INSERT INTO search_index (kind, ref, sort_key, name) VALUES ('album', NEW.id, NEW.title_sort_key, NEW.title);
END;

CREATE TRIGGER tracks_search AFTER INSERT ON tracks
BEGIN
	INSERT INTO search_index (kind, ref, sort_key, name) VALUES ('track', NEW.id, NEW.title_sort_key, NEW.title);
END;

-- The rows held before this migration.
INSERT INTO search_index (kind, ref, sort_key, name)
	SELECT 'artist', id, sort_key, name FROM artists;

INSERT INTO search_index (kind, ref, sort_key, name)
	SELECT 'album', id, title_sort_key, title FROM albums;

INSERT INTO search_index (kind, ref, sort_key, name)
	SELECT 'track', id, title_sort_key, title FROM tracks;

-- The prefix lookup, which answers a query too short for a trigram,
-- and the empty query's order, read these.
CREATE INDEX artists_sort_key ON artists (sort_key);

CREATE INDEX albums_title_sort_key ON albums (title_sort_key);

CREATE INDEX tracks_title_sort_key ON tracks (title_sort_key);

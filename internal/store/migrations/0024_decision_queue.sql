-- The decision queue (record 0096); internal/queue owns the table.
--
-- One row for each thing that waits for a person to decide: an ask, by
-- which a member hands an admin an upload they cannot place, or a
-- report, by which a member says an album in the library is wrong.
-- user_id is the member who opened it. Go closes kind and report_kind,
-- and each CHECK below binds only the kind it names, so a new kind
-- rebuilds no table.
--
-- named_by is the admin who named a release for an open ask, and
-- named_at when. The ask stays open while the matcher checks that
-- release, and named_dropped_at is when the matcher could not take it.
-- closed_at and outcome are set together, once. decided_by is the admin
-- who closed the item, NULL when the member cancelled the ask or its
-- upload went away. note is what the member wrote and answer what the
-- admin did, each NULL when they wrote nothing. Times are Unix
-- microseconds.
CREATE TABLE queue_items (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	kind TEXT NOT NULL,
	user_id BLOB NOT NULL REFERENCES users (id),
	submission_id BLOB REFERENCES submissions (id) ON DELETE CASCADE,
	named_by BLOB REFERENCES users (id),
	named_at INTEGER,
	named_dropped_at INTEGER,
	album_id BLOB REFERENCES albums (id) ON DELETE CASCADE,
	track_id BLOB REFERENCES tracks (id) ON DELETE CASCADE,
	report_kind TEXT,
	note TEXT CHECK (length(note) <= 1000),
	opened_at INTEGER NOT NULL,
	closed_at INTEGER,
	outcome TEXT,
	decided_by BLOB REFERENCES users (id),
	answer TEXT CHECK (length(answer) <= 1000),
	CHECK ((closed_at IS NULL) = (outcome IS NULL)),
	CHECK (kind <> 'ask' OR submission_id IS NOT NULL),
	CHECK (kind <> 'ask' OR outcome IS NULL OR outcome IN ('release', 'unlisted', 'back', 'reject', 'cancelled', 'gone')),
	CHECK (kind <> 'ask' OR outcome IS NULL OR outcome NOT IN ('cancelled', 'gone') OR decided_by IS NULL),
	CHECK (kind <> 'report' OR album_id IS NOT NULL),
	CHECK (kind <> 'report' OR report_kind IS NOT NULL),
	CHECK (kind <> 'report' OR outcome IS NULL OR outcome IN ('answered', 'dismissed'))
) STRICT;

-- One open ask for each upload, and one open report for each member,
-- album, and kind of problem. A closed item allows the next.
CREATE UNIQUE INDEX queue_items_open_ask ON queue_items (submission_id)
	WHERE kind = 'ask' AND closed_at IS NULL;
CREATE UNIQUE INDEX queue_items_open_report ON queue_items (album_id, user_id, report_kind)
	WHERE kind = 'report' AND closed_at IS NULL;

-- A removal's cascade finds its rows by these, closed ones included.
CREATE INDEX queue_items_by_submission ON queue_items (submission_id);
CREATE INDEX queue_items_by_album ON queue_items (album_id);
CREATE INDEX queue_items_by_track ON queue_items (track_id);
CREATE INDEX queue_items_by_user ON queue_items (user_id);

-- The repair journal (record 0097); internal/catalog owns the table.
--
-- One row for each change to an album already in the library. A release
-- repair retags it as release_candidate, a matched release as JSON; a
-- move repair takes it to to_collection_id; and a cover repair writes
-- the kept picture whose SHA-256 is cover_hash into its files. A cover
-- repair is the server's, so requested_by is NULL. report_id is the
-- report the repair answers, NULL when it answers none.
--
-- A repair is waiting until the admitter takes it, and building while
-- its new directory is written. It is written open before the
-- transaction that updates the album's rows and swaps the directories,
-- and that transaction marks it done. from_dir and final_dir, under
-- their collections' roots, and build_dir, under staging, are set by
-- then and repeat admission_moves' relative-path CHECK. So is built,
-- each built file's path, size, and hash as JSON, which recovery checks
-- before it finishes a swap cut short. requested_at is when the repair
-- was asked for and at when its state last changed, in Unix
-- microseconds.
CREATE TABLE album_repairs (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	album_id BLOB NOT NULL REFERENCES albums (id) ON DELETE CASCADE,
	kind TEXT NOT NULL CHECK (kind IN ('release', 'move', 'cover')),
	requested_by BLOB REFERENCES users (id),
	report_id BLOB REFERENCES queue_items (id) ON DELETE SET NULL,
	to_collection_id BLOB REFERENCES collections (id),
	release_candidate TEXT CHECK (release_candidate IS NULL OR json_valid(release_candidate)),
	cover_hash BLOB CHECK (length(cover_hash) = 32),
	state TEXT NOT NULL CHECK (state IN ('waiting', 'building', 'open', 'done', 'refused')),
	from_dir BLOB CHECK (from_dir IS NULL OR (
		length(from_dir) > 0
		AND CAST(substr(from_dir, 1, 1) AS BLOB) != X'2F'
		AND instr(from_dir, X'00') = 0
		AND instr(CAST(X'2F' || from_dir || X'2F' AS BLOB), X'2F2F') = 0
		AND instr(CAST(X'2F' || from_dir || X'2F' AS BLOB), X'2F2E2F') = 0
		AND instr(CAST(X'2F' || from_dir || X'2F' AS BLOB), X'2F2E2E2F') = 0
	)),
	build_dir BLOB CHECK (build_dir IS NULL OR (
		length(build_dir) > 0
		AND CAST(substr(build_dir, 1, 1) AS BLOB) != X'2F'
		AND instr(build_dir, X'00') = 0
		AND instr(CAST(X'2F' || build_dir || X'2F' AS BLOB), X'2F2F') = 0
		AND instr(CAST(X'2F' || build_dir || X'2F' AS BLOB), X'2F2E2F') = 0
		AND instr(CAST(X'2F' || build_dir || X'2F' AS BLOB), X'2F2E2E2F') = 0
	)),
	final_dir BLOB CHECK (final_dir IS NULL OR (
		length(final_dir) > 0
		AND CAST(substr(final_dir, 1, 1) AS BLOB) != X'2F'
		AND instr(final_dir, X'00') = 0
		AND instr(CAST(X'2F' || final_dir || X'2F' AS BLOB), X'2F2F') = 0
		AND instr(CAST(X'2F' || final_dir || X'2F' AS BLOB), X'2F2E2F') = 0
		AND instr(CAST(X'2F' || final_dir || X'2F' AS BLOB), X'2F2E2E2F') = 0
	)),
	built TEXT CHECK (built IS NULL OR json_valid(built)),
	files_total INTEGER NOT NULL DEFAULT 0 CHECK (files_total >= 0),
	files_done INTEGER NOT NULL DEFAULT 0 CHECK (files_done >= 0),
	requested_at INTEGER NOT NULL,
	at INTEGER NOT NULL,
	CHECK (kind <> 'release' OR release_candidate IS NOT NULL),
	CHECK (kind <> 'move' OR to_collection_id IS NOT NULL),
	CHECK (kind <> 'cover' OR cover_hash IS NOT NULL),
	CHECK (kind <> 'cover' OR requested_by IS NULL),
	CHECK (state <> 'open' OR (from_dir IS NOT NULL AND build_dir IS NOT NULL AND final_dir IS NOT NULL AND built IS NOT NULL))
) STRICT;

-- An album has one unfinished repair, and one repair is open in all.
CREATE UNIQUE INDEX album_repairs_unfinished ON album_repairs (album_id)
	WHERE state IN ('waiting', 'building', 'open');
CREATE UNIQUE INDEX album_repairs_one_open ON album_repairs (state) WHERE state = 'open';

CREATE INDEX album_repairs_by_album ON album_repairs (album_id);
CREATE INDEX album_repairs_by_report ON album_repairs (report_id);

-- The release a member or an admin named for an upload, as they saw it:
-- its title, label, year, and country as JSON. Its id is
-- requested_release_id.
ALTER TABLE submissions ADD COLUMN requested_release TEXT
	CHECK (requested_release IS NULL OR json_valid(requested_release));

-- A repair renames rows in place, which 0018's insert triggers do not
-- see, so these keep the search index with them. The index finds an
-- entry by its ref only by reading every entry, so a write that changes
-- neither column leaves the index alone.
CREATE TRIGGER artists_search_renamed AFTER UPDATE OF name, sort_key ON artists
WHEN OLD.name IS NOT NEW.name OR OLD.sort_key IS NOT NEW.sort_key
BEGIN
	UPDATE search_index SET sort_key = NEW.sort_key, name = NEW.name
		WHERE kind = 'artist' AND ref = NEW.id;
END;

CREATE TRIGGER albums_search_renamed AFTER UPDATE OF title, title_sort_key ON albums
WHEN OLD.title IS NOT NEW.title OR OLD.title_sort_key IS NOT NEW.title_sort_key
BEGIN
	UPDATE search_index SET sort_key = NEW.title_sort_key, name = NEW.title
		WHERE kind = 'album' AND ref = NEW.id;
END;

CREATE TRIGGER tracks_search_renamed AFTER UPDATE OF title, title_sort_key ON tracks
WHEN OLD.title IS NOT NEW.title OR OLD.title_sort_key IS NOT NEW.title_sort_key
BEGIN
	UPDATE search_index SET sort_key = NEW.title_sort_key, name = NEW.title
		WHERE kind = 'track' AND ref = NEW.id;
END;

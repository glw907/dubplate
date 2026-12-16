-- The catalog's first rows. No code ever wrote albums, tracks,
-- move_intents, member_quota, or group_quota, so each is dropped and
-- the first two come back in the shape admission writes. A member's
-- charged bytes and the group's total are sums over tracks, so no
-- counter is stored (record 0072).
DROP TABLE tracks;
DROP TABLE albums;
DROP TABLE move_intents;
DROP TABLE member_quota;
DROP TABLE group_quota;

-- unit is the submission's verdict unit. An album upload is one album
-- row with one directory; a separate-tracks upload is one album row a
-- track, all sharing one directory and one submission, so the
-- directory and submission indexes hold only album rows. album_key is
-- the gate's key over the tracks' audio, and a collection holds one
-- album for a set of audio (record 0075). The sort keys are folded
-- names. loudness is in LUFS and true_peak in dBTP, NULL where the gate
-- measured none. rel_dir repeats the relative-path CHECK of
-- 0003_catalog.sql.
CREATE TABLE albums (
	id BLOB NOT NULL PRIMARY KEY,
	collection_id BLOB NOT NULL REFERENCES collections (id),
	submission_id BLOB NOT NULL REFERENCES submissions (id),
	unit TEXT NOT NULL CHECK (unit IN ('album', 'track')),
	user_id BLOB NOT NULL REFERENCES users (id),
	source TEXT NOT NULL,
	store_url TEXT CHECK (store_url IS NULL OR store_url LIKE 'https://%'),
	album_key BLOB NOT NULL CHECK (length(album_key) = 32),
	rel_dir BLOB NOT NULL CHECK (
		length(rel_dir) > 0
		AND CAST(substr(rel_dir, 1, 1) AS BLOB) != X'2F'
		AND instr(rel_dir, X'00') = 0
		AND instr(CAST(X'2F' || rel_dir || X'2F' AS BLOB), X'2F2F') = 0
		AND instr(CAST(X'2F' || rel_dir || X'2F' AS BLOB), X'2F2E2F') = 0
		AND instr(CAST(X'2F' || rel_dir || X'2F' AS BLOB), X'2F2E2E2F') = 0
	),
	title TEXT NOT NULL,
	artist TEXT NOT NULL,
	title_sort_key TEXT NOT NULL,
	artist_sort_key TEXT NOT NULL,
	year INTEGER,
	disc_total INTEGER NOT NULL CHECK (disc_total >= 1),
	loudness REAL,
	true_peak REAL,
	admitted_at INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX albums_id_collection ON albums (id, collection_id);
CREATE UNIQUE INDEX albums_collection_album_key ON albums (collection_id, album_key);
CREATE UNIQUE INDEX albums_collection_rel_dir ON albums (collection_id, rel_dir) WHERE unit = 'album';
CREATE UNIQUE INDEX albums_submission ON albums (submission_id) WHERE unit = 'album';

-- A missing track is never a row here. audio_key is the decoded-audio
-- MD5 the gate recorded; file_hash is the SHA-256 and size the byte
-- count of the file as admitted, after its tags were written. samples
-- is the stream's length in samples.
CREATE TABLE tracks (
	id BLOB NOT NULL PRIMARY KEY,
	album_id BLOB NOT NULL,
	collection_id BLOB NOT NULL,
	rel_path BLOB NOT NULL CHECK (
		length(rel_path) > 0
		AND CAST(substr(rel_path, 1, 1) AS BLOB) != X'2F'
		AND instr(rel_path, X'00') = 0
		AND instr(CAST(X'2F' || rel_path || X'2F' AS BLOB), X'2F2F') = 0
		AND instr(CAST(X'2F' || rel_path || X'2F' AS BLOB), X'2F2E2F') = 0
		AND instr(CAST(X'2F' || rel_path || X'2F' AS BLOB), X'2F2E2E2F') = 0
	),
	disc INTEGER NOT NULL CHECK (disc >= 1),
	track INTEGER NOT NULL CHECK (track >= 1),
	title TEXT NOT NULL,
	artist TEXT NOT NULL,
	title_sort_key TEXT NOT NULL,
	genre TEXT,
	audio_key BLOB NOT NULL CHECK (length(audio_key) = 16),
	file_hash BLOB NOT NULL CHECK (length(file_hash) = 32),
	size INTEGER NOT NULL CHECK (size >= 0),
	sample_rate INTEGER NOT NULL,
	bits_per_sample INTEGER NOT NULL,
	channels INTEGER NOT NULL,
	samples INTEGER NOT NULL,
	loudness REAL,
	true_peak REAL,
	FOREIGN KEY (album_id, collection_id) REFERENCES albums (id, collection_id)
) STRICT;

CREATE UNIQUE INDEX tracks_collection_rel_path ON tracks (collection_id, rel_path);
CREATE INDEX tracks_collection_audio_key ON tracks (collection_id, audio_key);

-- The admission journal (record 0073). A row is written open before the
-- transaction that writes an album's rows and renames build_dir, under
-- staging, to final_dir, under the collection's root; that transaction
-- marks it done. One admission runs at a time, so at most one row is
-- open. Both paths repeat the relative-path CHECK.
CREATE TABLE admission_moves (
	id BLOB NOT NULL PRIMARY KEY,
	submission_id BLOB NOT NULL REFERENCES submissions (id),
	collection_id BLOB NOT NULL REFERENCES collections (id),
	build_dir BLOB NOT NULL CHECK (
		length(build_dir) > 0
		AND CAST(substr(build_dir, 1, 1) AS BLOB) != X'2F'
		AND instr(build_dir, X'00') = 0
		AND instr(CAST(X'2F' || build_dir || X'2F' AS BLOB), X'2F2F') = 0
		AND instr(CAST(X'2F' || build_dir || X'2F' AS BLOB), X'2F2E2F') = 0
		AND instr(CAST(X'2F' || build_dir || X'2F' AS BLOB), X'2F2E2E2F') = 0
	),
	final_dir BLOB NOT NULL CHECK (
		length(final_dir) > 0
		AND CAST(substr(final_dir, 1, 1) AS BLOB) != X'2F'
		AND instr(final_dir, X'00') = 0
		AND instr(CAST(X'2F' || final_dir || X'2F' AS BLOB), X'2F2F') = 0
		AND instr(CAST(X'2F' || final_dir || X'2F' AS BLOB), X'2F2E2F') = 0
		AND instr(CAST(X'2F' || final_dir || X'2F' AS BLOB), X'2F2E2E2F') = 0
	),
	state TEXT NOT NULL CHECK (state IN ('open', 'done', 'refused')),
	at INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX admission_moves_one_open ON admission_moves (state) WHERE state = 'open';

-- What admission built from each kept file. built_path is where the
-- admitted file lies, an absolute path, so a reader of an admitted
-- submission finds it without the library root; built_hash is its
-- SHA-256 and built_size its byte count once its tags were written.
ALTER TABLE submission_files ADD COLUMN built_path BLOB
	CHECK (built_path IS NULL OR (CAST(substr(built_path, 1, 1) AS BLOB) = X'2F' AND instr(built_path, X'00') = 0));
ALTER TABLE submission_files ADD COLUMN built_hash BLOB CHECK (built_hash IS NULL OR length(built_hash) = 32);
ALTER TABLE submission_files ADD COLUMN built_size INTEGER CHECK (built_size IS NULL OR built_size >= 0);

CREATE INDEX submissions_album_key ON submissions (album_key);

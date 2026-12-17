-- A folder-admit run's columns (record 0074). job_id names the run's job
-- on each submission it hands the server; it carries no foreign key, since
-- retention prunes finished jobs and the row outlives its job. It is what
-- tells a run's row from a member's upload. requested_release_id is the
-- release an operator named with --release, which the probe scores the
-- album against alone. origin_dir is the album directory a run read, and
-- origin_path each file's path, both absolute on the host that ran it;
-- admission copies them to the album and track rows, where they record
-- where each folder-admitted file came from. A member's upload leaves
-- every one NULL.
ALTER TABLE submissions ADD COLUMN job_id BLOB CHECK (job_id IS NULL OR length(job_id) = 16);
ALTER TABLE submissions ADD COLUMN requested_release_id TEXT
	CHECK (requested_release_id IS NULL OR length(requested_release_id) = 36);
ALTER TABLE submissions ADD COLUMN origin_dir BLOB
	CHECK (origin_dir IS NULL OR (CAST(substr(origin_dir, 1, 1) AS BLOB) = X'2F' AND instr(origin_dir, X'00') = 0));
ALTER TABLE submission_files ADD COLUMN origin_path BLOB
	CHECK (origin_path IS NULL OR (CAST(substr(origin_path, 1, 1) AS BLOB) = X'2F' AND instr(origin_path, X'00') = 0));
ALTER TABLE albums ADD COLUMN origin_dir BLOB
	CHECK (origin_dir IS NULL OR (CAST(substr(origin_dir, 1, 1) AS BLOB) = X'2F' AND instr(origin_dir, X'00') = 0));
ALTER TABLE tracks ADD COLUMN origin_path BLOB
	CHECK (origin_path IS NULL OR (CAST(substr(origin_path, 1, 1) AS BLOB) = X'2F' AND instr(origin_path, X'00') = 0));

-- A run album's bytes, held from the space check before its copy until
-- the row of its submission, written in the same Update that deletes the
-- reservation, holds them. Every space limit counts a reservation as an
-- open submission's unwritten bytes, so neither a second album nor a
-- member's create passes the free-space floor on a reading that misses an
-- album still being copied. id is the submission the album becomes. Only
-- one run lives at a time, so a run deletes every reservation it finds
-- when it starts: those a dead run left. The server deletes one older
-- than the resume window, since a live run holds one only while it copies
-- an album.
CREATE TABLE run_reservations (
	id BLOB NOT NULL PRIMARY KEY CHECK (length(id) = 16),
	user_id BLOB NOT NULL REFERENCES users (id),
	bytes INTEGER NOT NULL CHECK (bytes >= 0),
	created_at INTEGER NOT NULL
) STRICT;

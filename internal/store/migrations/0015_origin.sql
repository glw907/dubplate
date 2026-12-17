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

-- What the gate's one decode learns beyond the audio key. loudness is
-- integrated loudness by ITU-R BS.1770 in LUFS and true_peak the highest
-- four-times oversampled peak in dBTP: a file's own on submission_files,
-- and the album's, pooled from its tracks' gating blocks, on submissions.
-- Both are NULL where the gate stopped before the decode or the audio
-- held no block above the absolute gate. original_tags is the file's tag
-- set as the gate read it, a JSON object of tagio's 69 fields, so the
-- tags outlive the staged file: strict JSON, never the JSON5 that
-- json_type alone would admit. The STRICT table refuses SQLite's binary
-- JSONB, a BLOB, in this TEXT column. A row keeps at most 64 KiB of it,
-- so one member's crafted tag blocks cannot grow the store by gigabytes.
ALTER TABLE submission_files ADD COLUMN loudness REAL;
ALTER TABLE submission_files ADD COLUMN true_peak REAL;
ALTER TABLE submission_files ADD COLUMN original_tags TEXT
	CHECK (original_tags IS NULL OR (length(CAST(original_tags AS BLOB)) <= 65536 AND json_valid(original_tags)
		AND json_type(original_tags) = 'object'));

ALTER TABLE submissions ADD COLUMN loudness REAL;
ALTER TABLE submissions ADD COLUMN true_peak REAL;

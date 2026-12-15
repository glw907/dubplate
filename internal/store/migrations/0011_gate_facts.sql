-- What the gate's one decode learns beyond the audio key. loudness is
-- integrated loudness by ITU-R BS.1770 in LUFS and true_peak the highest
-- four-times oversampled peak in dBTP: a file's own on submission_files,
-- and the album's, pooled from its tracks' gating blocks, on submissions.
-- Both are NULL where the gate stopped before the decode or the audio
-- held no block above the absolute gate. original_tags is the file's tag
-- set as the gate read it, a JSON object of tagio's 69 fields, so the
-- tags outlive the staged file.
ALTER TABLE submission_files ADD COLUMN loudness REAL;
ALTER TABLE submission_files ADD COLUMN true_peak REAL;
ALTER TABLE submission_files ADD COLUMN original_tags TEXT
	CHECK (original_tags IS NULL OR json_type(original_tags) = 'object');

ALTER TABLE submissions ADD COLUMN loudness REAL;
ALTER TABLE submissions ADD COLUMN true_peak REAL;

-- A picture row's walk record. tries counts the walks in a row that
-- kept no picture and met a source that failed, and next_try_at is the
-- instant the next may run: NULL for a row with no try scheduled, which
-- is a found row, a final none, or a row that has used its tries and
-- rests. walked_plan is the digest of the source lists and the saved
-- tokens the last walk ran under, NULL for a row no walk has finished
-- since this migration, so a none row is walked again when the plan in
-- force differs from it.
ALTER TABLE covers ADD COLUMN tries INTEGER NOT NULL DEFAULT 0 CHECK (tries >= 0);
ALTER TABLE covers ADD COLUMN next_try_at INTEGER CHECK (next_try_at IS NULL OR tries > 0);
ALTER TABLE covers ADD COLUMN walked_plan TEXT CHECK (walked_plan IS NULL OR length(walked_plan) > 0);

ALTER TABLE artist_photos ADD COLUMN tries INTEGER NOT NULL DEFAULT 0 CHECK (tries >= 0);
ALTER TABLE artist_photos ADD COLUMN next_try_at INTEGER CHECK (next_try_at IS NULL OR tries > 0);
ALTER TABLE artist_photos ADD COLUMN walked_plan TEXT CHECK (walked_plan IS NULL OR length(walked_plan) > 0);

-- cover_hash is the SHA-256 of the picture admission embedded as each of
-- the album's files' front cover and wrote as its cover.jpg, NULL for an
-- album admitted with no cover (record 0080). It names the picture in the
-- files, which a later change of the library's cover leaves as they are.
ALTER TABLE albums ADD COLUMN cover_hash BLOB CHECK (cover_hash IS NULL OR length(cover_hash) = 32);

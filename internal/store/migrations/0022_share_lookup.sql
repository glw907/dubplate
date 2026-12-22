-- A share keeps only its lookup (record 0093): its token is derived from
-- its id under the server's key, and never stored. No token of a share
-- made before this can be derived, so each one still live ends at its
-- creation; a share already deleted keeps its time.
ALTER TABLE shares DROP COLUMN token;

UPDATE shares SET deleted_at = created_at WHERE deleted_at IS NULL;

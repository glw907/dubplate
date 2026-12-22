-- A removal ends the member's shares and app passwords (record 0094).
-- A trigger does it because internal/member, which writes users, cannot
-- import the packages that own the two tables. It runs in the removal's
-- transaction, whichever channel removes the member. A share already
-- deleted and an app password already revoked keep their times, and a
-- re-add, which clears tombstoned_at, revives nothing.
CREATE TRIGGER users_removal_ends_access AFTER UPDATE OF tombstoned_at ON users
WHEN OLD.tombstoned_at IS NULL AND NEW.tombstoned_at IS NOT NULL
BEGIN
	UPDATE shares SET deleted_at = NEW.tombstoned_at
		WHERE user_id = NEW.id AND deleted_at IS NULL;
	UPDATE app_passwords SET revoked_at = NEW.tombstoned_at, secret = NULL, lookup = NULL
		WHERE user_id = NEW.id AND revoked_at IS NULL;
END;

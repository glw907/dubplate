-- Each collection's music folder id on the wire: an integer a client
-- keeps in its settings, so it survives a restart and VACUUM and is
-- never issued twice. SQLite's implicit rowid may change under VACUUM,
-- and an INTEGER PRIMARY KEY without AUTOINCREMENT may reuse the largest
-- id after its row is deleted, so the ids come from a counter table
-- whose AUTOINCREMENT key never goes back. issued is the last id handed
-- out; no row is ever deleted from it.
CREATE TABLE wire_id_counter (
	issued INTEGER PRIMARY KEY AUTOINCREMENT
) STRICT;

ALTER TABLE collections ADD COLUMN wire_id INTEGER CHECK (wire_id IS NULL OR wire_id >= 1);

CREATE UNIQUE INDEX collections_wire_id ON collections (wire_id);

-- The collections held before this migration take 1 to n, in the order
-- their rows were written.
INSERT INTO wire_id_counter (issued)
	SELECT row_number() OVER (ORDER BY rowid) FROM collections;

UPDATE collections SET wire_id = (
	SELECT count(*) FROM collections AS earlier WHERE earlier.rowid <= collections.rowid
);

-- Every collection written after this migration takes the counter's
-- next id, whichever package writes the row, and an id the INSERT named
-- itself is replaced, so no id bypasses the counter. Inside a trigger,
-- last_insert_rowid() is the row the trigger's own INSERT wrote.
CREATE TRIGGER collections_wire_id AFTER INSERT ON collections
BEGIN
	INSERT INTO wire_id_counter (issued) VALUES (NULL);
	UPDATE collections SET wire_id = last_insert_rowid() WHERE id = NEW.id;
END;

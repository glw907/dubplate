-- Album c1c1... is Jazz and Blues, in that order, and has the style
-- Boogie Woogie, which is not ticked. The member, the collection, the
-- submission, and the album are 0021's fixture's, planted here with
-- only their required columns where an earlier fixture did not run
-- first.
INSERT OR IGNORE INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 1, NULL, 1700000000000000, 1700000000000000);

INSERT OR IGNORE INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'Group Library', x'67726f75702f6d75736963', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server');

INSERT OR IGNORE INTO submissions (
	id, user_id, collection_id, verdict_unit, container, state, source,
	declared_bytes, reserved_bytes, created_at, updated_at
) VALUES (
	x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
	'album', 'files', 'admitted', 'bought', 1024, 0, 1700000000000000, 1700000000000000
);

INSERT OR IGNORE INTO albums (
	id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir,
	title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at
) VALUES (
	x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f',
	'album', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'bought',
	x'0101010101010101010101010101010101010101010101010101010101010101',
	x'4d656d626572204f6e652f47726f7570204c696272617279',
	'Group Library', 'Member One', 'group library', 'member one', 1, 1700000000000000
);

INSERT INTO album_genres (album_id, genre_id, position)
VALUES
	(x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', 9, 1),
	(x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', 1, 2),
	(x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', 16, 3);

UPDATE albums SET mb_genres = '{"album":[{"name":"jazz","count":3},{"name":"boogie-woogie","count":1}],"artist":[]}'
WHERE id = x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1';

-- Member a1a1... shares album c1c1..., in collection b1b1..., admitted
-- from submission 5f5f..., as 0012's fixture named them (share
-- 9292...), and one listener has opened the link. Each fixture runs on
-- a store of its own, so the member, the collection, the submission,
-- and the album are planted here, with only the album's required
-- columns, and each is inserted only where an earlier fixture did not
-- run first. rel_dir decodes to "Member One/Group Library".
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

INSERT INTO shares (id, user_id, token, lookup, track_id, album_id, description, created_at, expires_at, pause_at, paused_at, resumed_at, deleted_at)
VALUES (
	x'92929292929292929292929292929292', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'93939393939393939393939393939393',
	x'9494949494949494949494949494949494949494949494949494949494949494', NULL, x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1',
	'For the road', 1700000300000000, 1700605100000000, 50, NULL, NULL, NULL
);

INSERT INTO share_listeners (id, share_id, listener, first_at)
VALUES (
	x'95959595959595959595959595959595', x'92929292929292929292929292929292',
	x'9696969696969696969696969696969696969696969696969696969696969696', 1700000400000000
);

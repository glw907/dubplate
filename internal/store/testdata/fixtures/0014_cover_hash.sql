-- An unlisted album, c3c3..., admitted from submission 7e7e... into
-- collection b1b1... for member a1a1..., as 0012's fixture named them;
-- the member and the collection are inserted only where an earlier
-- fixture did not run first. Its files carry the picture whose hash is
-- 0909...; rel_dir decodes to "Member One/Covered".
INSERT OR IGNORE INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 1, NULL, 1700000000000000, 1700000000000000);

INSERT OR IGNORE INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'Group Library', x'67726f75702f6d75736963', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server');

INSERT INTO submissions (
	id, user_id, collection_id, verdict_unit, container, state, source,
	declared_bytes, reserved_bytes, album_key, created_at, updated_at
) VALUES (
	x'7e7e7e7e7e7e7e7e7e7e7e7e7e7e7e7e', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
	'album', 'files', 'admitted', 'bought', 1024, 0,
	x'0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a',
	1700000000000000, 1700000000000000
);

INSERT INTO albums (
	id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir,
	title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at, cover_hash
) VALUES (
	x'c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', x'7e7e7e7e7e7e7e7e7e7e7e7e7e7e7e7e',
	'album', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'bought',
	x'0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a',
	x'4d656d626572204f6e652f436f7665726564',
	'Covered', 'Member One', 'covered', 'member one', 1, 1700000000000000,
	x'0909090909090909090909090909090909090909090909090909090909090909'
);

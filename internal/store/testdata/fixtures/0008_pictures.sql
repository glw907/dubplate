-- A member, a collection, two accepted submissions, one picture, and two
-- covers in the schema 0008 leaves (ids a0a0... through f0f0..., distinct
-- from every earlier fixture's): one cover keyed by a release id and
-- found, one keyed by its unlisted submission and holding no picture.
INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0', 'member10@example.invalid', 'Member Ten', 'member10', 0, NULL, 1700000000000000, 1700000000000000);

INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0', 'Pictures Library', x'70696374757265732d6c696272617279', x'a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0', 'group', 'server');

INSERT INTO submissions (
	id, user_id, collection_id, verdict_unit, container, state, source,
	declared_bytes, reserved_bytes, mb_release_id, created_at, updated_at
) VALUES (
	x'c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0', x'a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0', x'b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0',
	'album', 'files', 'accepted', 'own_recording', 1024, 1024, 'b1a9c0e9-d987-4042-ae91-78d6a3267d69',
	1700000000000000, 1700000000000000
), (
	x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', x'a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0', x'b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0',
	'album', 'files', 'accepted', 'own_recording', 1024, 1024, NULL,
	1700000000000000, 1700000000000000
);

INSERT INTO pictures (id, hash, width, height, bytes, created_at)
VALUES (x'd0d0d0d0d0d0d0d0d0d0d0d0d0d0d0d0', x'e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0', 1500, 1500, 350000, 1700000000000000);

INSERT INTO covers (
	id, mb_release_id, unlisted_submission_id, submission_id, user_id, picture_id,
	state, source, credit, license, source_url, updated_at
) VALUES (
	x'f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0', 'b1a9c0e9-d987-4042-ae91-78d6a3267d69', NULL,
	x'c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0', x'a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0', x'd0d0d0d0d0d0d0d0d0d0d0d0d0d0d0d0',
	'found', 'files', NULL, NULL, NULL, 1700000000000000
), (
	x'f1f1f1f1f1f1f1f1f1f1f1f1f1f1f1f1', NULL, x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1',
	x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', x'a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0', NULL,
	'none', NULL, NULL, NULL, NULL, 1700000000000000
);

-- A member, a collection, two accepted submissions, two cover rows, and
-- an artist row in the schema 0010 leaves (ids 7c7c... through aeae...,
-- distinct from every earlier fixture's): a matched album's none cover
-- with its second try scheduled, an unlisted album's none cover that
-- used its eight tries and rests, and an artist at none with its first
-- try scheduled. Each walk ran under one plan digest.
INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c', 'member12@example.invalid', 'Member Twelve', 'member12', 0, NULL, 1700000000000000, 1700000000000000);

INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'8c8c8c8c8c8c8c8c8c8c8c8c8c8c8c8c', 'Walks Library', x'77616c6b732d6c696272617279', x'7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c', 'group', 'server');

INSERT INTO submissions (
	id, user_id, collection_id, verdict_unit, container, state, source,
	declared_bytes, reserved_bytes, mb_release_id, created_at, updated_at
) VALUES (
	x'9c9c9c9c9c9c9c9c9c9c9c9c9c9c9c9c', x'7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c', x'8c8c8c8c8c8c8c8c8c8c8c8c8c8c8c8c',
	'album', 'files', 'accepted', 'own_recording', 1024, 1024, 'c3d4e5f6-0a1b-4c2d-8e3f-a0b1c2d3e4f5',
	1700000000000000, 1700000000000000
), (
	x'9d9d9d9d9d9d9d9d9d9d9d9d9d9d9d9d', x'7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c', x'8c8c8c8c8c8c8c8c8c8c8c8c8c8c8c8c',
	'album', 'files', 'accepted', 'own_recording', 1024, 1024, NULL,
	1700000000000000, 1700000000000000
);

INSERT INTO covers (
	id, mb_release_id, unlisted_submission_id, submission_id, user_id, picture_id, state,
	source, credit, license, source_url, tries, next_try_at, walked_plan, updated_at
) VALUES (
	x'acacacacacacacacacacacacacacacac', 'c3d4e5f6-0a1b-4c2d-8e3f-a0b1c2d3e4f5', NULL,
	x'9c9c9c9c9c9c9c9c9c9c9c9c9c9c9c9c', x'7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c', NULL, 'none',
	NULL, NULL, NULL, NULL, 2, 1700000000300000,
	'5d41402abc4b2a76b9719d911017c592ae8a1c4b9e0f6f0e0d6b1c2a3f4e5d6c', 1700000000000000
), (
	x'adadadadadadadadadadadadadadadad', NULL, x'9d9d9d9d9d9d9d9d9d9d9d9d9d9d9d9d',
	x'9d9d9d9d9d9d9d9d9d9d9d9d9d9d9d9d', x'7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c', NULL, 'none',
	NULL, NULL, NULL, NULL, 9, NULL,
	'5d41402abc4b2a76b9719d911017c592ae8a1c4b9e0f6f0e0d6b1c2a3f4e5d6c', 1700000000000000
);

INSERT INTO artist_photos (
	id, mb_artist_id, name, submission_id, user_id, links, links_at,
	picture_id, state, source, credit, license, source_url, tries, next_try_at, walked_plan, updated_at
) VALUES (
	x'aeaeaeaeaeaeaeaeaeaeaeaeaeaeaeae', '5e3dd4a5-4b8e-4c50-9d2e-6d1e7d0d6a11', 'Beth Gibbons',
	x'9c9c9c9c9c9c9c9c9c9c9c9c9c9c9c9c', x'7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c',
	'[{"type":"wikidata","url":"https://www.wikidata.org/wiki/Q262890"}]', 1700000000000000,
	NULL, 'none', NULL, NULL, NULL, NULL, 1, 1700000000060000,
	'5d41402abc4b2a76b9719d911017c592ae8a1c4b9e0f6f0e0d6b1c2a3f4e5d6c', 1700000000000000
);

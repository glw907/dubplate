-- A member, a collection, two accepted submissions, two artist rows, and
-- their carriers in the schema 0009 leaves (ids 2a2a... through 6b6b...,
-- distinct from every earlier fixture's): one artist keyed by its
-- MusicBrainz id, whose links are stored, and one an unlisted upload
-- entered, keyed by its submission and name and holding no links yet.
INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a', 'member11@example.invalid', 'Member Eleven', 'member11', 0, NULL, 1700000000000000, 1700000000000000);

INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a', 'Artists Library', x'617274697374732d6c696272617279', x'2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a', 'group', 'server');

INSERT INTO submissions (
	id, user_id, collection_id, verdict_unit, container, state, source,
	declared_bytes, reserved_bytes, mb_release_id, entered_artist, created_at, updated_at
) VALUES (
	x'4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a', x'2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a', x'3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a',
	'album', 'files', 'accepted', 'own_recording', 1024, 1024, '76df3287-6cda-33eb-8e9a-044b5e15ffdd', NULL,
	1700000000000000, 1700000000000000
), (
	x'4b4b4b4b4b4b4b4b4b4b4b4b4b4b4b4b', x'2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a', x'3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a',
	'track', 'files', 'accepted', 'own_recording', 1024, 1024, NULL, 'Ghost Choir',
	1700000000000000, 1700000000000000
);

INSERT INTO artist_photos (
	id, mb_artist_id, name, submission_id, user_id, links, links_at,
	picture_id, state, source, credit, license, source_url, updated_at
) VALUES (
	x'5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a', '8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11', 'Portishead',
	x'4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a', x'2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a',
	'[{"type":"discogs","url":"https://www.discogs.com/artist/2774"}]', 1700000000000000,
	NULL, 'pending', NULL, NULL, NULL, NULL, 1700000000000000
), (
	x'5b5b5b5b5b5b5b5b5b5b5b5b5b5b5b5b', NULL, 'Ghost Choir',
	x'4b4b4b4b4b4b4b4b4b4b4b4b4b4b4b4b', x'2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a',
	NULL, NULL,
	NULL, 'pending', NULL, NULL, NULL, NULL, 1700000000000000
);

INSERT INTO artist_carriers (id, submission_id, artist_photo_id)
VALUES (x'6a6a6a6a6a6a6a6a6a6a6a6a6a6a6a6a', x'4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a', x'5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a'),
	(x'6b6b6b6b6b6b6b6b6b6b6b6b6b6b6b6b', x'4b4b4b4b4b4b4b4b4b4b4b4b4b4b4b4b', x'5b5b5b5b5b5b5b5b5b5b5b5b5b5b5b5b');

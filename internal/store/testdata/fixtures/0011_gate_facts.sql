-- A member, a collection, and an album in matching in the schema 0011
-- leaves (ids 1a1a... through 1e1e..., distinct from every earlier
-- fixture's): the album's pooled loudness and peak, one track measured
-- with the tag set it arrived with, and one silent track whose loudness
-- and peak are NULL and whose tags hold nothing but absent fields.
INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a', 'member13@example.invalid', 'Member Thirteen', 'member13', 0, NULL, 1700000000000000, 1700000000000000);

INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b', 'Gate Facts Library', x'676174652d6661637473', x'1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a', 'group', 'server');

INSERT INTO submissions (
	id, user_id, collection_id, verdict_unit, container, state, source,
	declared_bytes, reserved_bytes, loudness, true_peak, created_at, updated_at
) VALUES (
	x'1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c', x'1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a', x'1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b',
	'album', 'files', 'matching', 'own_recording', 2048, 2048, -14.25, -0.42,
	1700000000000000, 1700000000000000
);

INSERT INTO submission_files (
	id, submission_id, rel_path, size, role, sample_rate, bits_per_sample, channels, samples,
	disc, track, loudness, true_peak, original_tags
) VALUES (
	x'1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d', x'1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c', x'30312e666c6163', 1024, 'audio',
	44100, 16, 2, 441000, 1, 1, -14.25, -0.42,
	'{"album":"Dummy","artist":"Portishead","title":"Mysterons","track":1,"genres":["Trip Hop"]}'
), (
	x'1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e', x'1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c', x'30322e666c6163', 1024, 'audio',
	44100, 16, 2, 441000, 1, 2, NULL, NULL, '{"album":null,"track":2}'
);

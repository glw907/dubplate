-- Member a2a2... asked an admin about upload 5f5f..., and a1a1..., an
-- admin, sent it back with an answer; the member asked again, a1a1...
-- named a release, and the matcher dropped it. The member also reported
-- the sound of track d1d1... on album c1c1..., which is still open, and
-- its cover, which a1a1... answered. A release repair of the album
-- waits on the open report, and a cover repair of it is done. The
-- members, the collection, the submission, the album, and the track are
-- 0021's fixture's, planted here with only their required columns where
-- an earlier fixture did not run first.
INSERT OR IGNORE INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 1, NULL, 1700000000000000, 1700000000000000);

INSERT OR IGNORE INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2', 'member21@example.invalid', 'Member Twenty-One', 'member21', 0, NULL, 1700000000000000, 1700000000000000);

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

INSERT OR IGNORE INTO tracks (
	id, album_id, collection_id, rel_path, disc, track, title, artist, title_sort_key,
	audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples
) VALUES (
	x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1', x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
	x'4d656d626572204f6e652f47726f7570204c6962726172792f303120547261636b2e666c6163',
	1, 1, 'Track', 'Member One', 'track',
	x'02020202020202020202020202020202',
	x'0303030303030303030303030303030303030303030303030303030303030303',
	1100, 44100, 16, 2, 441000
);

UPDATE submissions SET requested_release = '{"title":"Super Ape","label":"Island","year":"1976","country":"GB"}'
WHERE id = x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f';

INSERT INTO queue_items (
	id, kind, user_id, submission_id, named_by, named_at, named_dropped_at,
	note, opened_at, closed_at, outcome, decided_by, answer
) VALUES
	(x'08000000000000000000000000000001', 'ask', x'a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2', x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f', NULL, NULL, NULL,
		'A white label from a market stall.', 1700000000000000, 1700000100000000, 'back', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'Which side plays first?'),
	(x'08000000000000000000000000000002', 'ask', x'a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2', x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 1700000300000000, 1700000400000000,
		'The side with the dub.', 1700000200000000, NULL, NULL, NULL, NULL);

INSERT INTO queue_items (
	id, kind, user_id, album_id, track_id, report_kind, note, opened_at, closed_at, outcome, decided_by, answer
) VALUES
	(x'08000000000000000000000000000003', 'report', x'a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2', x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1', 'audio',
		'It skips at two minutes.', 1700000500000000, NULL, NULL, NULL, NULL),
	(x'08000000000000000000000000000004', 'report', x'a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2', x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', NULL, 'cover',
		NULL, 1700000500000000, 1700000600000000, 'answered', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'It has the first pressing''s cover now.');

INSERT INTO album_repairs (
	id, album_id, kind, requested_by, report_id, release_candidate, state, requested_at, at
) VALUES (
	x'09000000000000000000000000000001', x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', 'release', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'08000000000000000000000000000003', '{}', 'waiting', 1700000700000000, 1700000700000000
);

INSERT INTO album_repairs (
	id, album_id, kind, cover_hash, state, from_dir, build_dir, final_dir, built,
	files_total, files_done, requested_at, at
) VALUES (
	x'09000000000000000000000000000002', x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', 'cover',
	x'0404040404040404040404040404040404040404040404040404040404040404', 'done',
	x'4d656d626572204f6e652f47726f7570204c696272617279', x'7265706169722f6e6577', x'4d656d626572204f6e652f47726f7570204c696272617279',
	'[]', 1, 1, 1700000600000000, 1700000650000000
);

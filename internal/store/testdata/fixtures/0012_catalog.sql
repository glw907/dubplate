-- 0012 drops the old album and track tables with 0003's rows, so this
-- fixture puts album c1c1... and track d1d1... back in the new shape,
-- in collection b1b1... for member a1a1..., as 0003's fixture named
-- them, so tests that build on them keep their ids. The member and the
-- collection are inserted only where 0003's fixture did not run first.
-- The album is admitted from submission 5f5f..., whose one file 8e8e...
-- carries the built columns, and a done journal row (4c4c...) records
-- the move. rel_dir and rel_path decode to "Member One/Group Library"
-- and "Member One/Group Library/01 Track.flac".
INSERT OR IGNORE INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 1, NULL, 1700000000000000, 1700000000000000);

INSERT OR IGNORE INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'Group Library', x'67726f75702f6d75736963', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server');

INSERT INTO submissions (
	id, user_id, collection_id, verdict_unit, container, state, source, store_url,
	declared_bytes, reserved_bytes, album_key, loudness, true_peak, created_at, updated_at
) VALUES (
	x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
	'album', 'files', 'admitted', 'bought', 'https://example.invalid/album', 1024, 0,
	x'0101010101010101010101010101010101010101010101010101010101010101', -14.25, -0.42,
	1700000000000000, 1700000000000000
);

INSERT INTO submission_files (
	id, submission_id, rel_path, size, role, audio_key, file_hash, sample_rate, bits_per_sample, channels, samples,
	disc, track, built_path, built_hash, built_size
) VALUES (
	x'8e8e8e8e8e8e8e8e8e8e8e8e8e8e8e8e', x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f', x'30312e666c6163', 1024, 'audio',
	x'02020202020202020202020202020202', x'0404040404040404040404040404040404040404040404040404040404040404',
	44100, 16, 2, 441000, 1, 1,
	x'2f6c6962726172792f67726f75702f6d757369632f30312e666c6163',
	x'0303030303030303030303030303030303030303030303030303030303030303', 1100
);

INSERT INTO albums (
	id, collection_id, submission_id, unit, user_id, source, store_url, album_key, rel_dir,
	title, artist, title_sort_key, artist_sort_key, year, disc_total, loudness, true_peak, admitted_at
) VALUES (
	x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f',
	'album', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'bought', 'https://example.invalid/album',
	x'0101010101010101010101010101010101010101010101010101010101010101',
	x'4d656d626572204f6e652f47726f7570204c696272617279',
	'Group Library', 'Member One', 'group library', 'member one', 2001, 1, -14.25, -0.42, 1700000000000000
);

INSERT INTO tracks (
	id, album_id, collection_id, rel_path, disc, track, title, artist, title_sort_key, genre,
	audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples, loudness, true_peak
) VALUES (
	x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1', x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
	x'4d656d626572204f6e652f47726f7570204c6962726172792f303120547261636b2e666c6163',
	1, 1, 'Track', 'Member One', 'track', 'Trip Hop',
	x'02020202020202020202020202020202',
	x'0303030303030303030303030303030303030303030303030303030303030303',
	1100, 44100, 16, 2, 441000, -14.25, -0.42
);

INSERT INTO admission_moves (id, submission_id, collection_id, build_dir, final_dir, state, at)
VALUES (
	x'4c4c4c4c4c4c4c4c4c4c4c4c4c4c4c4c', x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
	x'6275696c642f35663566', x'4d656d626572204f6e652f47726f7570204c696272617279', 'done', 1700000000000000
);

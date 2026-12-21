-- Member a1a1... stars, rates, and plays track d1d1... from album c1c1...
-- in collection b1b1..., as 0012's fixture named them, through app
-- password 7171..., as 0016's did. They star and rate the album and
-- artist e1e1..., as 0013's did, keep a playlist (a3a3...) that member
-- a2a2... may edit, save a queue of the track, and write the album's
-- note. Each fixture runs on a store of its own, so the members, the
-- collection, the submission, the album, the track, the artist, and the
-- app password are planted here with only their required columns, and
-- each is inserted only where an earlier fixture did not run first.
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

INSERT OR IGNORE INTO artists (id, mb_artist_id, name, sort_name, sort_key)
VALUES (x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1', '55555555-5555-4555-8555-555555555555', 'Member One', 'One, Member', 'one, member');

INSERT OR IGNORE INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at, last_used_at, revoked_at)
VALUES (
	x'71717171717171717171717171717171', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'Amperfy on my phone',
	zeroblob(52), x'7474747474747474747474747474747474747474747474747474747474747474', x'7575757575757575',
	1700000000000000, 1700000100000000, NULL
);

INSERT INTO stars (id, user_id, track_id, album_id, artist_id, starred_at)
VALUES
	(x'81818181818181818181818181818181', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1', NULL, NULL, 1700000500000000),
	(x'82828282828282828282828282828282', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', NULL, x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', NULL, 1700000500000000),
	(x'83838383838383838383838383838383', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', NULL, NULL, x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1', 1700000500000000);

INSERT INTO ratings (id, user_id, track_id, album_id, artist_id, rating)
VALUES
	(x'84848484848484848484848484848484', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1', NULL, NULL, 5),
	(x'85858585858585858585858585858585', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', NULL, x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', NULL, 4);

INSERT INTO plays (id, user_id, track_id, credential_id, played_at, reported_at)
VALUES (
	x'86868686868686868686868686868686', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1',
	x'71717171717171717171717171717171', 1700000600000000, 1700000610000000
);

INSERT INTO now_playing (credential_id, user_id, track_id, player, reported_at)
VALUES (
	x'71717171717171717171717171717171', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1',
	'Amperfy', 1700000620000000
);

INSERT INTO playlists (id, user_id, name, comment, public, created_at, changed_at)
VALUES (x'a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'Sunday dub', '', 0, 1700000700000000, 1700000700000000);

INSERT INTO playlist_entries (id, playlist_id, position, track_id)
VALUES
	(x'87878787878787878787878787878787', x'a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3', 0, x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1'),
	(x'88888888888888888888888888888888', x'a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3', 1, x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1');

INSERT INTO playlist_collaborators (id, playlist_id, user_id, added_at)
VALUES (x'89898989898989898989898989898989', x'a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3a3', x'a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2', 1700000700000000);

INSERT INTO play_queues (user_id, current, position_ms, changed_at, changed_by)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 0, 61000, 1700000800000000, 'Amperfy');

INSERT INTO play_queue_entries (id, user_id, position, track_id)
VALUES (x'8a8a8a8a8a8a8a8a8a8a8a8a8a8a8a8a', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 0, x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1');

INSERT INTO album_notes (album_id, user_id, body, updated_at)
VALUES (x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'Bought the week it came out.', 1700000900000000);

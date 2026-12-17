-- A matched album, c2c2..., admitted from submission 6f6f... into
-- collection b1b1... for member a1a1..., as 0012's fixture named them;
-- the member and the collection are inserted only where an earlier
-- fixture did not run first. The album carries its release, release
-- group, and dates, one missing track, and one purchase link; its one
-- track, d2d2..., its recording and release-track ids. One artist,
-- e1e1..., is credited first on both. rel_dir and rel_path decode to
-- "Member One/Matched" and "Member One/Matched/01 Track.flac".
INSERT OR IGNORE INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 1, NULL, 1700000000000000, 1700000000000000);

INSERT OR IGNORE INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'Group Library', x'67726f75702f6d75736963', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server');

INSERT INTO submissions (
	id, user_id, collection_id, verdict_unit, container, state, source,
	declared_bytes, reserved_bytes, album_key, mb_release_id, created_at, updated_at
) VALUES (
	x'6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
	'album', 'files', 'admitted', 'cd', 1024, 0,
	x'0606060606060606060606060606060606060606060606060606060606060606',
	'11111111-1111-4111-8111-111111111111', 1700000000000000, 1700000000000000
);

INSERT INTO albums (
	id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir,
	title, artist, title_sort_key, artist_sort_key, year, disc_total, admitted_at,
	mb_release_id, mb_release_group_id, month, day, original_year, missing_tracks, release_links
) VALUES (
	x'c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', x'6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f',
	'album', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'cd',
	x'0606060606060606060606060606060606060606060606060606060606060606',
	x'4d656d626572204f6e652f4d617463686564',
	'Matched', 'Member One', 'matched', 'one, member', 1998, 1, 1700000000000000,
	'11111111-1111-4111-8111-111111111111', '22222222-2222-4222-8222-222222222222', 5, 17, 1998,
	'[{"disc":1,"position":2,"title":"Track Two","length":181.5}]',
	'[{"type":"purchase for download","url":"https://example.invalid/buy"}]'
);

INSERT INTO tracks (
	id, album_id, collection_id, rel_path, disc, track, title, artist, title_sort_key,
	audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples, mb_recording_id, mb_track_id
) VALUES (
	x'd2d2d2d2d2d2d2d2d2d2d2d2d2d2d2d2', x'c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
	x'4d656d626572204f6e652f4d6174636865642f303120547261636b2e666c6163',
	1, 1, 'Track', 'Member One', 'track',
	x'07070707070707070707070707070707',
	x'0808080808080808080808080808080808080808080808080808080808080808',
	1100, 44100, 16, 2, 441000,
	'33333333-3333-4333-8333-333333333333', '44444444-4444-4444-8444-444444444444'
);

INSERT INTO artists (id, mb_artist_id, name, sort_name, sort_key)
VALUES (x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1', '55555555-5555-4555-8555-555555555555', 'Member One', 'One, Member', 'one, member');

INSERT INTO album_artists (id, album_id, artist_id, position)
VALUES (x'e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2', x'c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2', x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1', 0);

INSERT INTO track_artists (id, track_id, artist_id, position)
VALUES (x'e3e3e3e3e3e3e3e3e3e3e3e3e3e3e3e3', x'd2d2d2d2d2d2d2d2d2d2d2d2d2d2d2d2', x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1', 0);

-- A folder-admitted album, 6c6c..., admitted from submission 6a6a...,
-- which job 6e6e... handed the server for member a1a1... into collection
-- b1b1..., as 0012's fixture named them; the member and the collection
-- are inserted only where an earlier fixture did not run first. Its one
-- file 6b6b... is track 6d6d.... origin_dir and origin_path decode to
-- "/srv/music/Run Album" and "/srv/music/Run Album/01 Run.flac"; rel_dir
-- and rel_path to "Member One/Run Album" and its "01 Run.flac".
INSERT OR IGNORE INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 1, NULL, 1700000000000000, 1700000000000000);

INSERT OR IGNORE INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'Group Library', x'67726f75702f6d75736963', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server');

INSERT INTO submissions (
	id, user_id, collection_id, verdict_unit, container, state, source,
	declared_bytes, reserved_bytes, album_key, created_at, updated_at,
	job_id, requested_release_id, origin_dir
) VALUES (
	x'6a6a6a6a6a6a6a6a6a6a6a6a6a6a6a6a', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
	'album', 'files', 'admitted', 'folder_admit', 1024, 0,
	x'0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c',
	1700000000000000, 1700000000000000,
	x'6e6e6e6e6e6e6e6e6e6e6e6e6e6e6e6e', '00000000-0000-0000-0000-000000000015',
	x'2f7372762f6d757369632f52756e20416c62756d'
);

INSERT INTO submission_files (
	id, submission_id, rel_path, size, role, audio_key, file_hash, sample_rate, bits_per_sample, channels, samples,
	disc, track, origin_path
) VALUES (
	x'6b6b6b6b6b6b6b6b6b6b6b6b6b6b6b6b', x'6a6a6a6a6a6a6a6a6a6a6a6a6a6a6a6a', x'30312052756e2e666c6163', 1024, 'audio',
	x'0d0d0d0d0d0d0d0d0d0d0d0d0d0d0d0d', x'0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e0e',
	44100, 16, 2, 441000, 1, 1,
	x'2f7372762f6d757369632f52756e20416c62756d2f30312052756e2e666c6163'
);

INSERT INTO albums (
	id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir,
	title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at, origin_dir
) VALUES (
	x'6c6c6c6c6c6c6c6c6c6c6c6c6c6c6c6c', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', x'6a6a6a6a6a6a6a6a6a6a6a6a6a6a6a6a',
	'album', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'folder_admit',
	x'0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c',
	x'4d656d626572204f6e652f52756e20416c62756d',
	'Run Album', 'Member One', 'run album', 'member one', 1, 1700000000000000,
	x'2f7372762f6d757369632f52756e20416c62756d'
);

INSERT INTO tracks (
	id, album_id, collection_id, rel_path, disc, track, title, artist, title_sort_key,
	audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples, origin_path
) VALUES (
	x'6d6d6d6d6d6d6d6d6d6d6d6d6d6d6d6d', x'6c6c6c6c6c6c6c6c6c6c6c6c6c6c6c6c', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
	x'4d656d626572204f6e652f52756e20416c62756d2f30312052756e2e666c6163',
	1, 1, 'Run', 'Member One', 'run',
	x'0d0d0d0d0d0d0d0d0d0d0d0d0d0d0d0d',
	x'0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f',
	1100, 44100, 16, 2, 441000,
	x'2f7372762f6d757369632f52756e20416c62756d2f30312052756e2e666c6163'
);

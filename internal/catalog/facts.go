package catalog

// A fact is one thing admission computes and keeps: row names the row of
// the catalog design's "What is computed at admission" it answers, where
// is the table.column that holds it, or tag.<key> for a tag written into
// the file, and source says where admission takes it from.
type fact struct {
	row, where, source string
}

// admissionFacts are the facts admission keeps, for an unlisted album
// and for one matched to a release. The
// album and track inserts take their columns from this list, and
// TestAdmissionFacts holds each to a literal, so a fact added here
// without a check fails.
var admissionFacts = []fact{
	{"the audio key of each track", "tracks.audio_key", "submission_files.audio_key, the gate's decoded-audio MD5"},
	{"the album key", "albums.album_key", "submissions.album_key, the gate's key over the tracks' audio; for a separate track, the same key over its audio alone"},
	{"length, sample rate, bit depth, and channels", "tracks.samples", "submission_files.samples"},
	{"length, sample rate, bit depth, and channels", "tracks.sample_rate", "submission_files.sample_rate"},
	{"length, sample rate, bit depth, and channels", "tracks.bits_per_sample", "submission_files.bits_per_sample"},
	{"length, sample rate, bit depth, and channels", "tracks.channels", "submission_files.channels"},
	{"track loudness and true peak", "tracks.loudness", "submission_files.loudness, the gate's meter"},
	{"track loudness and true peak", "tracks.true_peak", "submission_files.true_peak, the gate's meter"},
	{"album loudness and true peak", "albums.loudness", "submissions.loudness, pooled by the gate; for a separate track, its own"},
	{"album loudness and true peak", "albums.true_peak", "submissions.true_peak, the gate's highest; for a separate track, its own"},
	{"the hash and size of the file as admitted", "tracks.file_hash", "the SHA-256 of the built file, its tags written"},
	{"the hash and size of the file as admitted", "tracks.size", "the built file's byte count"},
	{"the path within the collection", "albums.rel_dir", "record 0095's layout over the release's names, else the entered ones; for separate tracks, Tracks/ and the first 8 hex of the submission id"},
	{"the path within the collection", "tracks.rel_path", "record 0095's layout over the album and the track"},
	{"the release, release group, recording, and track ids", "albums.mb_release_id", "the stored release's mb_albumid; NULL with no release"},
	{"the release, release group, recording, and track ids", "albums.mb_release_group_id", "the stored release's mb_releasegroupid"},
	{"the release, release group, recording, and track ids", "tracks.mb_recording_id", "the paired track's mb_trackid"},
	{"the release, release group, recording, and track ids", "tracks.mb_track_id", "the paired track's mb_releasetrackid"},
	{"the release, release group, recording, and track ids", "album_artists.mb_artist_id", "the album's credited artists' ids, in order"},
	{"the release, release group, recording, and track ids", "track_artists.mb_artist_id", "the track's credited artists' ids, in order"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.title", "the release's album; else submissions.entered_album, or for a separate track its title"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.artist", "the release's albumartist; else submissions.entered_artist, or for a separate track its artist"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.year", "the release's year; else submissions.entered_year"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.month", "the release's month; NULL with no release"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.day", "the release's day; NULL with no release"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.original_year", "the release group's first year; NULL with no release"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.disc_total", "the release's disctotal; else the highest disc the gate read"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.missing_tracks", "the release's tracks no stored pair names"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.kind", "the main kind of the release's types; song for a separate track; else album"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.other_kinds", "the other kinds of the release's types; else none"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.compilation", "1 when the release is credited to Various Artists; else 0"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.disc_titles", "the release's disc titles; else none"},
	{"titles, artist credits, dates, and disc and track numbers", "tracks.title", "the paired track's title; else submission_files.entered_title, else the file's title tag"},
	{"titles, artist credits, dates, and disc and track numbers", "tracks.artist", "the paired track's artist; else submission_files.entered_artist, else the album's"},
	{"titles, artist credits, dates, and disc and track numbers", "tracks.disc", "the paired track's disc; else submission_files.disc, else 1"},
	{"titles, artist credits, dates, and disc and track numbers", "tracks.track", "the paired track's number on its disc; else submission_files.track"},
	{"titles, artist credits, dates, and disc and track numbers", "album_artists.name", "the album's credited artists' names"},
	{"titles, artist credits, dates, and disc and track numbers", "track_artists.name", "the track's credited artists' names"},
	{"artist sort names and folded sort keys", "albums.title_sort_key", "the album title, folded by SortKey"},
	{"artist sort names and folded sort keys", "albums.artist_sort_key", "the album artist's sort name, else its name, folded by SortKey"},
	{"artist sort names and folded sort keys", "tracks.title_sort_key", "the track title, folded by SortKey"},
	{"artist sort names and folded sort keys", "album_artists.sort_name", "the album's credited artists' sort names"},
	{"artist sort names and folded sort keys", "album_artists.sort_key", "each sort name, folded by SortKey"},
	{"artist sort names and folded sort keys", "track_artists.sort_name", "the track's credited artists' sort names"},
	{"artist sort names and folded sort keys", "track_artists.sort_key", "each sort name, folded by SortKey"},
	{"sort tags and gain tags inside the file", "tag.album", "the album's title"},
	{"sort tags and gain tags inside the file", "tag.albumartist", "the album's artist"},
	{"sort tags and gain tags inside the file", "tag.artist", "the track's artist"},
	{"sort tags and gain tags inside the file", "tag.title", "the track's title"},
	{"sort tags and gain tags inside the file", "tag.year", "the entered year"},
	{"sort tags and gain tags inside the file", "tag.mb_albumid", "the release's id; cleared with no release"},
	{"sort tags and gain tags inside the file", "tag.mb_releasegroupid", "the release group's id; cleared with no release"},
	{"sort tags and gain tags inside the file", "tag.albumartist_sort", "the release's album artist sort name (hook 13); cleared with no release"},
	{"sort tags and gain tags inside the file", "tag.artist_sort", "the paired track's artist sort name (hook 13); cleared with no release"},
	{"sort tags and gain tags inside the file", "tag.comp", "set on a various-artists release, else cleared"},
	{"sort tags and gain tags inside the file", "tag.comments", "kept: one of the ten keys that stay the file's"},
	{"sort tags and gain tags inside the file", "tag.lyrics", "kept: one of the ten keys that stay the file's"},
	{"sort tags and gain tags inside the file", "tag.rg_track_gain", "-18 LUFS less the track's loudness"},
	{"sort tags and gain tags inside the file", "tag.rg_track_peak", "the track's true peak as a linear amplitude"},
	{"sort tags and gain tags inside the file", "tag.rg_album_gain", "-18 LUFS less the album's loudness"},
	{"sort tags and gain tags inside the file", "tag.rg_album_peak", "the album's true peak as a linear amplitude"},
	{"sort tags and gain tags inside the file", "tag.r128_track_gain", "cleared"},
	{"sort tags and gain tags inside the file", "tag.r128_album_gain", "cleared"},
	{"genre", "tracks.genre", "the file's first genres tag"},
	{"the cover image, its hash, and cover.jpg", "albums.cover_hash", "the SHA-256 of the library's kept cover, embedded as each file's front cover and written as cover.jpg; NULL with none kept (record 0080)"},
	{"added by", "albums.user_id", "submissions.user_id (hook 17)"},
	{"the source answer and store link", "albums.source", "submissions.source (hook 21)"},
	{"the source answer and store link", "albums.store_url", "submissions.store_url (hook 21)"},
	{"the source answer and store link", "albums.release_links", "the release's purchase relations (#86)"},
	{"when it was admitted", "albums.admitted_at", "the admit transaction's instant"},
	{"where each folder-admitted file came from", "albums.origin_dir", "submissions.origin_dir, the directory a folder-admit run read; NULL for a member's upload"},
	{"where each folder-admitted file came from", "tracks.origin_path", "submission_files.origin_path, the file a folder-admit run read; NULL for a member's upload"},
}

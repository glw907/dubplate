package catalog

// A fact is one thing admission computes and keeps: row names the row of
// the catalog design's "What is computed at admission" it answers, where
// is the table.column that holds it, or tag.<key> for a tag written into
// the file, and source says where admission takes it from.
type fact struct {
	row, where, source string
}

// admissionFacts are the facts an unlisted album's admission keeps. The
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
	{"the path within the collection", "albums.rel_dir", "record 0081's layout over the entered names; for separate tracks, Tracks/ and the first 8 hex of the submission id"},
	{"the path within the collection", "tracks.rel_path", "record 0081's layout over the album and the track"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.title", "submissions.entered_album; for a separate track, its title"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.artist", "submissions.entered_artist; for a separate track, its artist"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.year", "submissions.entered_year"},
	{"titles, artist credits, dates, and disc and track numbers", "albums.disc_total", "the highest disc the gate read"},
	{"titles, artist credits, dates, and disc and track numbers", "tracks.title", "submission_files.entered_title, else the file's title tag"},
	{"titles, artist credits, dates, and disc and track numbers", "tracks.artist", "submission_files.entered_artist, else the album's"},
	{"titles, artist credits, dates, and disc and track numbers", "tracks.disc", "submission_files.disc, else 1"},
	{"titles, artist credits, dates, and disc and track numbers", "tracks.track", "submission_files.track"},
	{"artist sort names and folded sort keys", "albums.title_sort_key", "the album title, folded"},
	{"artist sort names and folded sort keys", "albums.artist_sort_key", "the album artist, folded"},
	{"artist sort names and folded sort keys", "tracks.title_sort_key", "the track title, folded"},
	{"sort tags and gain tags inside the file", "tag.album", "the album's title"},
	{"sort tags and gain tags inside the file", "tag.albumartist", "the album's artist"},
	{"sort tags and gain tags inside the file", "tag.artist", "the track's artist"},
	{"sort tags and gain tags inside the file", "tag.title", "the track's title"},
	{"sort tags and gain tags inside the file", "tag.year", "the entered year"},
	{"sort tags and gain tags inside the file", "tag.mb_albumid", "cleared: a release-owned key with no release"},
	{"sort tags and gain tags inside the file", "tag.comments", "kept: one of the ten keys that stay the file's"},
	{"sort tags and gain tags inside the file", "tag.rg_track_gain", "-18 LUFS less the track's loudness"},
	{"sort tags and gain tags inside the file", "tag.rg_track_peak", "the track's true peak as a linear amplitude"},
	{"sort tags and gain tags inside the file", "tag.rg_album_gain", "-18 LUFS less the album's loudness"},
	{"sort tags and gain tags inside the file", "tag.rg_album_peak", "the album's true peak as a linear amplitude"},
	{"sort tags and gain tags inside the file", "tag.r128_track_gain", "cleared"},
	{"sort tags and gain tags inside the file", "tag.r128_album_gain", "cleared"},
	{"genre", "tracks.genre", "the file's first genres tag"},
	{"added by", "albums.user_id", "submissions.user_id (hook 17)"},
	{"the source answer and store link", "albums.source", "submissions.source (hook 21)"},
	{"the source answer and store link", "albums.store_url", "submissions.store_url (hook 21)"},
	{"when it was admitted", "albums.admitted_at", "the admit transaction's instant"},
}

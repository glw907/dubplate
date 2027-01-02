package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// ErrAlbumHeld reports that the collection already holds an album of
// the same audio: the unique index on (collection_id, album_key)
// refused the row (record 0075).
var ErrAlbumHeld = errors.New("the collection already holds this album")

// An Album is one album row as admission writes it.
type Album struct {
	ID, Collection, Submission id.ID
	// User is the member who added the album.
	User identity.UserID
	// Source and StoreURL are the member's answer to where the music
	// came from; an empty StoreURL stores NULL.
	Source, StoreURL string
	// AlbumKey is the gate's key over the tracks' audio.
	AlbumKey []byte
	// RelDir is the album's directory under its collection's root.
	RelDir        string
	Title, Artist string
	// TitleSortKey and ArtistSortKey are the names folded by [SortKey],
	// the artist's from its sort name where it has one (hook 2).
	TitleSortKey, ArtistSortKey string
	// Year is nil when no year was given; Month, Day, and OriginalYear
	// are nil where the release gives none, and on an unlisted album.
	Year, Month, Day, OriginalYear *int
	DiscTotal                      int
	// ReleaseID and ReleaseGroupID are the MusicBrainz release's ids,
	// empty on an unlisted album, which stores NULL.
	ReleaseID, ReleaseGroupID string
	// MissingTracks are the release's tracks no file paired with, and
	// Links its purchase relations; each stores NULL when empty.
	MissingTracks []MissingTrack
	Links         []Link
	// Kind is the album's main kind and OtherKinds the rest, as [KindsOf]
	// gives them. An empty Kind stores album, and a OneTrack album is a
	// song with no others whatever these hold.
	Kind       string
	OtherKinds []string
	// Compilation reports a release credited to Various Artists.
	Compilation bool
	// DiscTitles are the discs that have a title, in order.
	DiscTitles []DiscTitle
	// Genres are the genre names MusicBrainz gave the release and its
	// artists, which the album's genres are picked from. It is nil on an
	// unlisted album, which stores NULL.
	Genres *musicbrainz.Genres
	// Artists are the artists the album credits, in order.
	Artists []Credit
	// Loudness, in LUFS, and TruePeak, in dBTP, are nil where the gate
	// measured none.
	Loudness, TruePeak *float64
	// CoverHash is the SHA-256 of the picture embedded in the album's
	// files and written as its cover.jpg, nil when it has none.
	CoverHash []byte
	// OneTrack marks the album of one track of a separate-tracks
	// upload, which shares its directory and its submission with the
	// upload's other tracks.
	OneTrack bool
	// OriginDir is the directory a folder-admit run read the album from,
	// empty for a member's upload, which stores NULL.
	OriginDir string
}

// A Track is one track row as admission writes it.
type Track struct {
	ID id.ID
	// RelPath is the file's path under its collection's root.
	RelPath       string
	Disc, Track   int
	Title, Artist string
	// TitleSortKey is the title folded by [SortKey].
	TitleSortKey string
	// RecordingID and TrackID are the MusicBrainz recording and the
	// track on the release, empty on an unlisted album.
	RecordingID, TrackID string
	// Artists are the artists the track credits, in order.
	Artists []Credit
	// Genre is the file's first genre tag, or empty.
	Genre string
	// AudioKey is the decoded-audio MD5 the gate recorded; FileHash and
	// Size are the SHA-256 and byte count of the file as admitted.
	AudioKey, FileHash                  []byte
	Size                                int64
	SampleRate, BitsPerSample, Channels int
	Samples                             int64
	Loudness, TruePeak                  *float64
	// OriginPath is the file a folder-admit run read the track from,
	// empty for a member's upload, which stores NULL.
	OriginPath string
}

// AddAlbum inserts a, its credits, and its genres in tx, admitted at at,
// in microseconds. An album with no credits is credited with its artist
// name. An album of the same audio or the same release in the
// same collection refuses it with an error wrapping [ErrAlbumHeld], and
// writes nothing.
func AddAlbum(ctx context.Context, tx *store.Tx, a Album, at int64) error {
	missing, err := jsonList(a.MissingTracks)
	if err != nil {
		return err
	}
	links, err := jsonList(a.Links)
	if err != nil {
		return err
	}
	kind, others, discs, err := kindColumns(a)
	if err != nil {
		return err
	}
	genres, err := genresColumn(a.Genres)
	if err != nil {
		return err
	}
	values := map[string]any{
		"albums.album_key":           a.AlbumKey,
		"albums.loudness":            a.Loudness,
		"albums.true_peak":           a.TruePeak,
		"albums.rel_dir":             []byte(a.RelDir),
		"albums.title":               a.Title,
		"albums.artist":              a.Artist,
		"albums.year":                a.Year,
		"albums.disc_total":          a.DiscTotal,
		"albums.title_sort_key":      a.TitleSortKey,
		"albums.artist_sort_key":     a.ArtistSortKey,
		"albums.month":               a.Month,
		"albums.day":                 a.Day,
		"albums.original_year":       a.OriginalYear,
		"albums.missing_tracks":      missing,
		"albums.kind":                kind,
		"albums.other_kinds":         others,
		"albums.compilation":         a.Compilation,
		"albums.disc_titles":         discs,
		"albums.mb_genres":           genres,
		"albums.release_links":       links,
		"albums.mb_release_id":       nullable(a.ReleaseID),
		"albums.mb_release_group_id": nullable(a.ReleaseGroupID),
		"albums.user_id":             a.User,
		"albums.source":              a.Source,
		"albums.store_url":           nullable(a.StoreURL),
		"albums.admitted_at":         at,
		"albums.cover_hash":          a.CoverHash,
		"albums.origin_dir":          nullBytes(a.OriginDir),
	}
	cols, args, err := factColumns("albums", values)
	if err != nil {
		return err
	}
	unit := "album"
	if a.OneTrack {
		unit = "track"
	}
	// The two upsert arms name the two indexes a held album meets, so a
	// directory or a submission taken twice still fails as an error.
	res, err := tx.Exec(ctx, `INSERT INTO albums (id, collection_id, submission_id, unit, `+cols+`)
		VALUES (?, ?, ?, ?`+strings.Repeat(", ?", len(args))+`)
		ON CONFLICT (collection_id, album_key) DO NOTHING
		ON CONFLICT (collection_id, mb_release_id) WHERE mb_release_id IS NOT NULL DO NOTHING`,
		append([]any{a.ID, a.Collection, a.Submission, unit}, args...)...)
	if err != nil {
		return fmt.Errorf("write album: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("write album: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("%w: album key %x, release %q", ErrAlbumHeld, a.AlbumKey, a.ReleaseID)
	}
	if err := FillGenres(ctx, tx, a.ID); err != nil {
		return err
	}
	return addCredits(ctx, tx, albumCredit, a.ID, albumCredits(a))
}

// AddTrack inserts t, a track of album a, and its credits in tx. Its
// genre tag counts toward the album's genres at the next [FillGenres].
func AddTrack(ctx context.Context, tx *store.Tx, a Album, t Track) error {
	values := map[string]any{
		"tracks.audio_key":       t.AudioKey,
		"tracks.samples":         t.Samples,
		"tracks.sample_rate":     t.SampleRate,
		"tracks.bits_per_sample": t.BitsPerSample,
		"tracks.channels":        t.Channels,
		"tracks.loudness":        t.Loudness,
		"tracks.true_peak":       t.TruePeak,
		"tracks.file_hash":       t.FileHash,
		"tracks.size":            t.Size,
		"tracks.rel_path":        []byte(t.RelPath),
		"tracks.title":           t.Title,
		"tracks.artist":          t.Artist,
		"tracks.disc":            t.Disc,
		"tracks.track":           t.Track,
		"tracks.title_sort_key":  t.TitleSortKey,
		"tracks.mb_recording_id": nullable(t.RecordingID),
		"tracks.mb_track_id":     nullable(t.TrackID),
		"tracks.genre":           nullable(t.Genre),
		"tracks.origin_path":     nullBytes(t.OriginPath),
	}
	cols, args, err := factColumns("tracks", values)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO tracks (id, album_id, collection_id, `+cols+`)
		VALUES (?, ?, ?`+strings.Repeat(", ?", len(args))+`)`,
		append([]any{t.ID, a.ID, a.Collection}, args...)...)
	if err != nil {
		return fmt.Errorf("write track %s: %w", t.RelPath, err)
	}
	return addCredits(ctx, tx, trackCredit, t.ID, t.Artists)
}

// factColumns returns the columns of table's admission facts, in list
// order, and each one's value from values, keyed table.column. A fact
// with no value, or a value no fact names, is an error, so the facts
// list and the rows admission writes cannot drift apart.
func factColumns(table string, values map[string]any) (string, []any, error) {
	var cols []string
	var args []any
	for _, f := range admissionFacts {
		t, col, _ := strings.Cut(f.where, ".")
		if t != table {
			continue
		}
		v, ok := values[f.where]
		if !ok {
			return "", nil, fmt.Errorf("admission fact %s has no value", f.where)
		}
		cols = append(cols, col)
		args = append(args, v)
	}
	if len(cols) != len(values) {
		return "", nil, fmt.Errorf("%d %s values for %d admission facts", len(values), table, len(cols))
	}
	return strings.Join(cols, ", "), args, nil
}

// nullBytes stores an empty path as NULL and any other as a blob, since
// a host path need not be UTF-8.
func nullBytes(s string) any {
	if s == "" {
		return nil
	}
	return []byte(s)
}

// nullable stores an empty string as NULL.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

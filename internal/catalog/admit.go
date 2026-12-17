package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"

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
	// Year is nil when no year was given.
	Year      *int
	DiscTotal int
	// Loudness, in LUFS, and TruePeak, in dBTP, are nil where the gate
	// measured none.
	Loudness, TruePeak *float64
	// OneTrack marks the album of one track of a separate-tracks
	// upload, which shares its directory and its submission with the
	// upload's other tracks.
	OneTrack bool
}

// A Track is one track row as admission writes it.
type Track struct {
	ID id.ID
	// RelPath is the file's path under its collection's root.
	RelPath       string
	Disc, Track   int
	Title, Artist string
	// Genre is the file's first genre tag, or empty.
	Genre string
	// AudioKey is the decoded-audio MD5 the gate recorded; FileHash and
	// Size are the SHA-256 and byte count of the file as admitted.
	AudioKey, FileHash                  []byte
	Size                                int64
	SampleRate, BitsPerSample, Channels int
	Samples                             int64
	Loudness, TruePeak                  *float64
}

// AddAlbum inserts a in tx, admitted at at, in microseconds. An album of
// the same audio in the same collection refuses it with an error
// wrapping [ErrAlbumHeld], and writes nothing.
func AddAlbum(ctx context.Context, tx *store.Tx, a Album, at int64) error {
	values := map[string]any{
		"albums.album_key":       a.AlbumKey,
		"albums.loudness":        a.Loudness,
		"albums.true_peak":       a.TruePeak,
		"albums.rel_dir":         []byte(a.RelDir),
		"albums.title":           a.Title,
		"albums.artist":          a.Artist,
		"albums.year":            a.Year,
		"albums.disc_total":      a.DiscTotal,
		"albums.title_sort_key":  sortKey(a.Title),
		"albums.artist_sort_key": sortKey(a.Artist),
		"albums.user_id":         a.User,
		"albums.source":          a.Source,
		"albums.store_url":       nullable(a.StoreURL),
		"albums.admitted_at":     at,
	}
	cols, args, err := factColumns("albums", values)
	if err != nil {
		return err
	}
	unit := "album"
	if a.OneTrack {
		unit = "track"
	}
	res, err := tx.Exec(ctx, `INSERT INTO albums (id, collection_id, submission_id, unit, `+cols+`)
		VALUES (?, ?, ?, ?`+strings.Repeat(", ?", len(args))+`)
		ON CONFLICT (collection_id, album_key) DO NOTHING`,
		append([]any{a.ID, a.Collection, a.Submission, unit}, args...)...)
	if err != nil {
		return fmt.Errorf("write album: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("write album: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("%w: album key %x", ErrAlbumHeld, a.AlbumKey)
	}
	return nil
}

// AddTrack inserts t, a track of album a, in tx.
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
		"tracks.title_sort_key":  sortKey(t.Title),
		"tracks.genre":           nullable(t.Genre),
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
	return nil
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

// sortKey is the folded key a name sorts by: lowercase, with its runs
// of white space made one space and its ends trimmed.
func sortKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// nullable stores an empty string as NULL.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

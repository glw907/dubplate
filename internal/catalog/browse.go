package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// A Viewer is the member a browse read answers for, named by username.
// A viewer sees every group collection and each private collection it
// owns, and nothing in any other.
type Viewer string

// ErrNotFound reports an id that names nothing the viewer can see: no
// row at all, or a row in a collection hidden from the viewer. The two
// are one error, so a caller cannot tell them apart.
var ErrNotFound = errors.New("nothing the viewer can see has that id")

// visible selects the ids of the collections the viewer bound to its
// one parameter can see. Every browse read filters through it.
const visible = `SELECT id FROM collections WHERE visibility = 'group'
	OR user_id IN (SELECT id FROM users WHERE username = ?)`

// A Folder is a collection as a music folder: its wire id and its name.
type Folder struct {
	WireID int64
	Name   string
}

// MusicFolders returns the collections v can see, in wire id order.
func MusicFolders(ctx context.Context, h *store.Handle, v Viewer) ([]Folder, error) {
	folders, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (Folder, error) {
		var f Folder
		return f, rows.Scan(&f.WireID, &f.Name)
	}, `SELECT wire_id, name FROM collections WHERE id IN (`+visible+`) ORDER BY wire_id`, string(v))
	if err != nil {
		return nil, fmt.Errorf("read music folders: %w", err)
	}
	return folders, nil
}

// An Artist is one artist row with the count of albums crediting it in
// the scope a read names. MBID is empty for an artist with none.
type Artist struct {
	ID                            id.ID
	Name, SortName, SortKey, MBID string
	AlbumCount                    int
}

// artistColumns are an Artist's columns over artists ar, counting the
// albums a joined to it.
const artistColumns = `ar.id, ar.name, ar.sort_name, ar.sort_key, coalesce(ar.mb_artist_id, ''), count(DISTINCT a.id)`

func scanArtist(rows *sql.Rows) (Artist, error) {
	var a Artist
	return a, rows.Scan(&a.ID, &a.Name, &a.SortName, &a.SortKey, &a.MBID, &a.AlbumCount)
}

// Artists returns every artist an album v can see credits, by sort key,
// each with the count of those albums. A folder other than 0 narrows
// the albums to the collection with that wire id; one v cannot see, or
// none, returns [ErrNotFound].
func Artists(ctx context.Context, h *store.Handle, v Viewer, folder int64) ([]Artist, error) {
	scope, args := visible, []any{string(v)}
	if folder != 0 {
		var coll id.ID
		err := h.QueryRow(ctx, `SELECT id FROM collections WHERE wire_id = ? AND id IN (`+visible+`)`, folder, string(v)).Scan(&coll)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("read music folder %d: %w", folder, err)
		}
		scope, args = `?`, []any{coll}
	}
	artists, err := store.QueryAll(ctx, h, scanArtist, `SELECT `+artistColumns+`
		FROM artists ar JOIN album_artists aa ON aa.artist_id = ar.id JOIN albums a ON a.id = aa.album_id
		WHERE a.collection_id IN (`+scope+`)
		GROUP BY ar.id ORDER BY ar.sort_key, ar.name, ar.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("read artists: %w", err)
	}
	return artists, nil
}

// An AlbumView is one album row as browsing shows it. Artist is the
// album's first credited artist, zero when it credits none, and Duration
// is in whole seconds. Year is 0 and Genre and MBID are empty where the
// album has none; Genre is its first track's that carries one.
type AlbumView struct {
	ID, Artist          id.ID
	Title, ArtistName   string
	SongCount, Duration int
	Admitted            time.Time
	Year                int
	Genre, MBID         string
}

// albumColumns are an AlbumView's columns over albums a. A track's
// length in seconds rounds half up, as [SongView]'s Duration does.
const albumColumns = `a.id,
	coalesce((SELECT aa.artist_id FROM album_artists aa WHERE aa.album_id = a.id ORDER BY aa.position LIMIT 1), zeroblob(16)),
	a.title, a.artist,
	(SELECT count(*) FROM tracks t WHERE t.album_id = a.id),
	(SELECT coalesce(sum((t.samples + t.sample_rate / 2) / nullif(t.sample_rate, 0)), 0) FROM tracks t WHERE t.album_id = a.id),
	a.admitted_at, coalesce(a.year, 0),
	coalesce((SELECT t.genre FROM tracks t WHERE t.album_id = a.id AND t.genre IS NOT NULL ORDER BY t.disc, t.track LIMIT 1), ''),
	coalesce(a.mb_release_id, '')`

func scanAlbum(rows *sql.Rows) (AlbumView, error) {
	var a AlbumView
	var admitted int64
	err := rows.Scan(&a.ID, &a.Artist, &a.Title, &a.ArtistName, &a.SongCount, &a.Duration, &admitted, &a.Year, &a.Genre, &a.MBID)
	a.Admitted = store.TimeFromMicros(admitted)
	return a, err
}

// ArtistAlbums returns artist and the albums crediting it that v can
// see, by year and title. An artist only a track v can see credits, as
// a featured artist is, has no album, so a song's artist id always
// resolves. An artist nothing v can see credits returns [ErrNotFound],
// so an artist only hidden music credits is not known.
func ArtistAlbums(ctx context.Context, h *store.Handle, v Viewer, artist id.ID) (Artist, []AlbumView, error) {
	albums, err := store.QueryAll(ctx, h, scanAlbum, `SELECT `+albumColumns+` FROM albums a
		WHERE a.id IN (SELECT album_id FROM album_artists WHERE artist_id = ?) AND a.collection_id IN (`+visible+`)
		ORDER BY coalesce(a.year, 0), a.title_sort_key, a.id`, artist, string(v))
	if err != nil {
		return Artist{}, nil, fmt.Errorf("read artist %s's albums: %w", artist, err)
	}
	if len(albums) == 0 {
		var credited bool
		err := h.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM track_artists ta JOIN tracks t ON t.id = ta.track_id
			WHERE ta.artist_id = ? AND t.collection_id IN (`+visible+`))`, artist, string(v)).Scan(&credited)
		if err != nil {
			return Artist{}, nil, fmt.Errorf("read artist %s's tracks: %w", artist, err)
		}
		if !credited {
			return Artist{}, nil, ErrNotFound
		}
	}
	a := Artist{ID: artist, AlbumCount: len(albums)}
	err = h.QueryRow(ctx, `SELECT name, sort_name, sort_key, coalesce(mb_artist_id, '') FROM artists WHERE id = ?`, artist).
		Scan(&a.Name, &a.SortName, &a.SortKey, &a.MBID)
	if err != nil {
		return Artist{}, nil, fmt.Errorf("read artist %s: %w", artist, err)
	}
	return a, albums, nil
}

// A SongView is one track as browsing shows it. Artist is the track's first
// credited artist, or its album's where the track credits none, zero
// when neither does, and Credits every artist the track credits, in
// credit order, or its album's when it credits none. AlbumArtist is the
// album's first credited artist, zero when it credits none, and
// AlbumArtistName the album's artist as its tags name it. Duration is in whole seconds, rounded half up, and
// BitRate in kilobits a second over the whole file. Suffix is the
// file's extension, lowercase, with no dot.
type SongView struct {
	ID, Album, Artist, AlbumArtist id.ID
	Title, AlbumTitle, ArtistName  string
	AlbumArtistName                string
	Credits                        []CreditedArtist
	Track, Disc, Year              int
	Genre                          string
	Size                           int64
	Suffix                         string
	Duration, BitRate              int
	BitDepth, SampleRate, Channels int
	Admitted                       time.Time
	MBID                           string
}

// A CreditedArtist is one artist a track or an album credits.
type CreditedArtist struct {
	ID   id.ID
	Name string
}

// songColumns are a SongView's columns over tracks t and their albums a.
const songColumns = `t.id, t.album_id,
	coalesce((SELECT ta.artist_id FROM track_artists ta WHERE ta.track_id = t.id ORDER BY ta.position LIMIT 1),
		(SELECT aa.artist_id FROM album_artists aa WHERE aa.album_id = t.album_id ORDER BY aa.position LIMIT 1), zeroblob(16)),
	coalesce((SELECT aa.artist_id FROM album_artists aa WHERE aa.album_id = t.album_id ORDER BY aa.position LIMIT 1), zeroblob(16)),
	t.title, a.title, t.artist, a.artist, t.track, t.disc, coalesce(a.year, 0), coalesce(t.genre, ''), t.size, t.rel_path,
	t.samples, t.bits_per_sample, t.sample_rate, t.channels, a.admitted_at, coalesce(t.mb_recording_id, ''),
	coalesce(nullif((SELECT json_group_array(json_object('id', lower(hex(ar.id)), 'name', ar.name) ORDER BY ta.position)
			FROM track_artists ta JOIN artists ar ON ar.id = ta.artist_id WHERE ta.track_id = t.id), '[]'),
		(SELECT json_group_array(json_object('id', lower(hex(ar.id)), 'name', ar.name) ORDER BY aa.position)
			FROM album_artists aa JOIN artists ar ON ar.id = aa.artist_id WHERE aa.album_id = t.album_id))`

// scanSong scans one of a query's rows, or the one row QueryRow found.
func scanSong(rows interface{ Scan(dest ...any) error }) (SongView, error) {
	var s SongView
	var rel []byte
	var samples, admitted int64
	var credits string
	err := rows.Scan(&s.ID, &s.Album, &s.Artist, &s.AlbumArtist, &s.Title, &s.AlbumTitle, &s.ArtistName,
		&s.AlbumArtistName, &s.Track, &s.Disc, &s.Year,
		&s.Genre, &s.Size, &rel, &samples, &s.BitDepth, &s.SampleRate, &s.Channels, &admitted, &s.MBID, &credits)
	if err != nil {
		return s, err
	}
	if s.Credits, err = decodeCredits(credits); err != nil {
		return s, fmt.Errorf("track %s: %w", s.ID, err)
	}
	s.Suffix = strings.ToLower(strings.TrimPrefix(path.Ext(string(rel)), "."))
	if s.SampleRate > 0 && samples > 0 {
		s.Duration = int((samples + int64(s.SampleRate)/2) / int64(s.SampleRate))
		s.BitRate = int(math.Round(float64(s.Size) * 8 * float64(s.SampleRate) / float64(samples) / 1000))
	}
	s.Admitted = store.TimeFromMicros(admitted)
	return s, nil
}

// decodeCredits reads the credits column of songColumns, a JSON array of
// objects each naming an artist's id in hex and its name.
func decodeCredits(raw string) ([]CreditedArtist, error) {
	var wire []struct{ ID, Name string }
	if err := json.Unmarshal([]byte(raw), &wire); err != nil {
		return nil, fmt.Errorf("decode credits: %w", err)
	}
	credits := make([]CreditedArtist, len(wire))
	for i, w := range wire {
		v, err := id.Parse(w.ID)
		if err != nil {
			return nil, fmt.Errorf("credit %q: %w", w.ID, err)
		}
		credits[i] = CreditedArtist{ID: v, Name: w.Name}
	}
	return credits, nil
}

// AlbumSongs returns album and its tracks, by disc and track, when v can
// see it, and [ErrNotFound] when not.
func AlbumSongs(ctx context.Context, h *store.Handle, v Viewer, album id.ID) (AlbumView, []SongView, error) {
	albums, err := store.QueryAll(ctx, h, scanAlbum, `SELECT `+albumColumns+` FROM albums a
		WHERE a.id = ? AND a.collection_id IN (`+visible+`)`, album, string(v))
	if err != nil {
		return AlbumView{}, nil, fmt.Errorf("read album %s: %w", album, err)
	}
	if len(albums) == 0 {
		return AlbumView{}, nil, ErrNotFound
	}
	songs, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (SongView, error) { return scanSong(rows) },
		`SELECT `+songColumns+` FROM tracks t JOIN albums a ON a.id = t.album_id
		WHERE t.album_id = ? ORDER BY t.disc, t.track, t.id`, album)
	if err != nil {
		return AlbumView{}, nil, fmt.Errorf("read album %s's tracks: %w", album, err)
	}
	return albums[0], songs, nil
}

// ReadSong returns track when v can see it, and [ErrNotFound] when not.
func ReadSong(ctx context.Context, h *store.Handle, v Viewer, track id.ID) (SongView, error) {
	s, err := scanSong(h.QueryRow(ctx, `SELECT `+songColumns+` FROM tracks t JOIN albums a ON a.id = t.album_id
		WHERE t.id = ? AND t.collection_id IN (`+visible+`)`, track, string(v)))
	if errors.Is(err, sql.ErrNoRows) {
		return SongView{}, ErrNotFound
	}
	if err != nil {
		return SongView{}, fmt.Errorf("read track %s: %w", track, err)
	}
	return s, nil
}

// A Genre is one genre tag the tracks v can see carry, with the count
// of those tracks and of their albums.
type Genre struct {
	Name                  string
	SongCount, AlbumCount int
}

// Genres returns the genres of the tracks v can see, by name.
func Genres(ctx context.Context, h *store.Handle, v Viewer) ([]Genre, error) {
	genres, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (Genre, error) {
		var g Genre
		return g, rows.Scan(&g.Name, &g.SongCount, &g.AlbumCount)
	}, `SELECT genre, count(*), count(DISTINCT album_id) FROM tracks
		WHERE genre IS NOT NULL AND collection_id IN (`+visible+`) GROUP BY genre ORDER BY genre`, string(v))
	if err != nil {
		return nil, fmt.Errorf("read genres: %w", err)
	}
	return genres, nil
}

// A ScanState is the catalog's state as a scan status reports it: the
// tracks v can see, and when the newest of their albums was admitted,
// the zero time when there is none. The catalog is the index, so no
// scan ever runs.
type ScanState struct {
	Tracks     int
	LastChange time.Time
}

// LibraryScan returns the catalog's state as v sees it.
func LibraryScan(ctx context.Context, h *store.Handle, v Viewer) (ScanState, error) {
	var s ScanState
	var last sql.NullInt64
	err := h.QueryRow(ctx, `SELECT (SELECT count(*) FROM tracks WHERE collection_id IN (`+visible+`)),
		(SELECT max(admitted_at) FROM albums WHERE collection_id IN (`+visible+`))`, string(v), string(v)).Scan(&s.Tracks, &last)
	if err != nil {
		return ScanState{}, fmt.Errorf("read the library's state: %w", err)
	}
	if last.Valid {
		s.LastChange = store.TimeFromMicros(last.Int64)
	}
	return s, nil
}

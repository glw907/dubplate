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

// artistIdentity are an Artist's columns over artists ar before its
// album count.
const artistIdentity = `ar.id, ar.name, ar.sort_name, ar.sort_key, coalesce(ar.mb_artist_id, '')`

// artistColumns are an Artist's columns over artists ar, counting the
// albums a joined to it.
const artistColumns = artistIdentity + `, count(DISTINCT a.id)`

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
// is in whole seconds. Year, Month, and Day are the original release
// date, or the matched release's own where MusicBrainz gives no original,
// each 0 where the album has none. Genres are the names of its genres, the
// main one first, then of its ticked styles, and MBID is empty for an
// album with no release. Kind is the main kind as the row stores it, and
// OtherKinds the rest in the order they are shown. Compilation reports a
// release credited to Various Artists.
type AlbumView struct {
	ID, Artist          id.ID
	Title, ArtistName   string
	SongCount, Duration int
	Admitted            time.Time
	Year, Month, Day    int
	Genres              []string
	MBID, Kind          string
	OtherKinds          []string
	Compilation         bool
	DiscTitles          []DiscTitle
}

// shownGenres joins albums to the genres g they show: every genre, which
// is always ticked, and each style an admin has ticked. An album stores
// its unticked styles too, so a read for an app goes through this join.
const shownGenres = `album_genres ag JOIN genres g ON g.id = ag.genre_id AND g.ticked = 1`

// genresJSON is the JSON array of the names of the genres album a shows,
// in the order it stores them.
const genresJSON = `(SELECT json_group_array(g.name ORDER BY ag.position)
		FROM ` + shownGenres + ` WHERE ag.album_id = a.id)`

// albumColumns are an AlbumView's columns over albums a. A track's
// length in seconds rounds half up, as [SongView]'s Duration does.
const albumColumns = `a.id,
	coalesce((SELECT aa.artist_id FROM album_artists aa WHERE aa.album_id = a.id ORDER BY aa.position LIMIT 1), zeroblob(16)),
	a.title, a.artist,
	(SELECT count(*) FROM tracks t WHERE t.album_id = a.id),
	(SELECT coalesce(sum((t.samples + t.sample_rate / 2) / nullif(t.sample_rate, 0)), 0) FROM tracks t WHERE t.album_id = a.id),
	a.admitted_at, coalesce(a.year, 0), coalesce(a.month, 0), coalesce(a.day, 0),
	` + genresJSON + `, coalesce(a.mb_release_id, ''), a.kind, a.other_kinds, a.compilation, a.disc_titles`

func scanAlbum(rows *sql.Rows) (AlbumView, error) {
	var a AlbumView
	var admitted int64
	var genres, others, discs string
	err := rows.Scan(&a.ID, &a.Artist, &a.Title, &a.ArtistName, &a.SongCount, &a.Duration, &admitted,
		&a.Year, &a.Month, &a.Day, &genres, &a.MBID, &a.Kind, &others, &a.Compilation, &discs)
	if err != nil {
		return a, err
	}
	if err := json.Unmarshal([]byte(genres), &a.Genres); err != nil {
		return a, fmt.Errorf("decode album %s's genres: %w", a.ID, err)
	}
	if err := json.Unmarshal([]byte(others), &a.OtherKinds); err != nil {
		return a, fmt.Errorf("decode album %s's other kinds: %w", a.ID, err)
	}
	if err := json.Unmarshal([]byte(discs), &a.DiscTitles); err != nil {
		return a, fmt.Errorf("decode album %s's disc titles: %w", a.ID, err)
	}
	a.Admitted = store.TimeFromMicros(admitted)
	return a, nil
}

// ArtistAlbums returns artist and the albums crediting it that v can
// see, by original year and title, those with no year last. An artist
// only a track v can see credits, as a featured artist is, has no album,
// so a song's artist id always resolves. An artist nothing v can see
// credits returns [ErrNotFound], so an artist only hidden music credits
// is not known.
func ArtistAlbums(ctx context.Context, h *store.Handle, v Viewer, artist id.ID) (Artist, []AlbumView, error) {
	artists, err := ArtistsByID(ctx, h, v, []id.ID{artist})
	if err != nil {
		return Artist{}, nil, err
	}
	if len(artists) == 0 {
		return Artist{}, nil, ErrNotFound
	}
	albums, err := store.QueryAll(ctx, h, scanAlbum, `SELECT `+albumColumns+` FROM albums a
		WHERE a.id IN (SELECT album_id FROM album_artists WHERE artist_id = ?) AND a.collection_id IN (`+visible+`)
		ORDER BY coalesce(a.original_year, a.year) NULLS LAST, a.title_sort_key, a.id`, artist, string(v))
	if err != nil {
		return Artist{}, nil, fmt.Errorf("read artist %s's albums: %w", artist, err)
	}
	// The count comes from the list, so the two agree even when an
	// album changes between the reads.
	a := artists[0]
	a.AlbumCount = len(albums)
	return a, albums, nil
}

// A SongView is one track as browsing shows it. Credits are every artist
// the track credits, in credit order, or its album's where the track
// credits none, and Artist is the first of them, zero when there is none.
// AlbumArtist is the album's first credited artist, zero when it credits
// none, and AlbumArtistName the album's artist as its tags name it.
// Genres are the album's, as an [AlbumView] has them. Duration is in
// whole seconds, rounded half up, and BitRate in kilobits a second over
// the whole file. Suffix is the file's extension, lowercase, with no dot.
type SongView struct {
	ID, Album, Artist, AlbumArtist id.ID
	Title, AlbumTitle, ArtistName  string
	AlbumArtistName                string
	Credits                        []CreditedArtist
	Track, Disc, Year              int
	Genres                         []string
	Size                           int64
	Suffix                         string
	Duration, BitRate              int
	BitDepth, SampleRate, Channels int
	Admitted                       time.Time
	MBID                           string
}

// A CreditedArtist is one artist a track or an album credits.
type CreditedArtist struct {
	ID   id.ID  `json:"id"`
	Name string `json:"name"`
}

// songColumns are a SongView's columns over tracks t and their albums a.
// The last is the credits, a JSON array of CreditedArtist.
const songColumns = `t.id, t.album_id,
	coalesce((SELECT aa.artist_id FROM album_artists aa WHERE aa.album_id = t.album_id ORDER BY aa.position LIMIT 1), zeroblob(16)),
	t.title, a.title, t.artist, a.artist, t.track, t.disc, coalesce(a.year, 0), ` + genresJSON + `, t.size, t.rel_path,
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
	var genres, credits string
	err := rows.Scan(&s.ID, &s.Album, &s.AlbumArtist, &s.Title, &s.AlbumTitle, &s.ArtistName,
		&s.AlbumArtistName, &s.Track, &s.Disc, &s.Year,
		&genres, &s.Size, &rel, &samples, &s.BitDepth, &s.SampleRate, &s.Channels, &admitted, &s.MBID, &credits)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal([]byte(genres), &s.Genres); err != nil {
		return s, fmt.Errorf("decode track %s's genres: %w", s.ID, err)
	}
	if err := json.Unmarshal([]byte(credits), &s.Credits); err != nil {
		return s, fmt.Errorf("decode track %s's credits: %w", s.ID, err)
	}
	if len(s.Credits) > 0 {
		s.Artist = s.Credits[0].ID
	}
	s.Suffix = strings.ToLower(strings.TrimPrefix(path.Ext(string(rel)), "."))
	if s.SampleRate > 0 && samples > 0 {
		s.Duration = int((samples + int64(s.SampleRate)/2) / int64(s.SampleRate))
		s.BitRate = int(math.Round(float64(s.Size) * 8 * float64(s.SampleRate) / float64(samples) / 1000))
	}
	s.Admitted = store.TimeFromMicros(admitted)
	return s, nil
}

// AlbumSongs returns album and its tracks, by disc and track, when v can
// see it, and [ErrNotFound] when not.
func AlbumSongs(ctx context.Context, h *store.Handle, v Viewer, album id.ID) (AlbumView, []SongView, error) {
	albums, err := AlbumsByID(ctx, h, v, []id.ID{album})
	if err != nil {
		return AlbumView{}, nil, err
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
	songs, err := SongsByID(ctx, h, v, []id.ID{track})
	if err != nil {
		return SongView{}, err
	}
	if len(songs) == 0 {
		return SongView{}, ErrNotFound
	}
	return songs[0], nil
}

// A Genre is one genre or ticked style that an album v can see has, with
// the count of those albums and of their tracks.
type Genre struct {
	Name                  string
	SongCount, AlbumCount int
}

// Genres returns the genres and ticked styles of the albums v can see,
// by name.
func Genres(ctx context.Context, h *store.Handle, v Viewer) ([]Genre, error) {
	genres, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (Genre, error) {
		var g Genre
		return g, rows.Scan(&g.Name, &g.SongCount, &g.AlbumCount)
	}, `SELECT g.name, sum((SELECT count(*) FROM tracks t WHERE t.album_id = a.id)), count(*)
		FROM `+shownGenres+` JOIN albums a ON a.id = ag.album_id
		WHERE a.collection_id IN (`+visible+`) GROUP BY g.id ORDER BY g.name`, string(v))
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

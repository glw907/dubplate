package genreops

import (
	"context"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// A fixture is a store whose two collections lie under root: the
// group's library, and mara's private shelf, which june, the admin,
// can't see.
type fixture struct {
	s              *Service
	h              *store.Handle
	root           string
	mara, june     identity.UserID
	library, shelf id.ID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	h, err := store.OpenServe(t.Context(), t.TempDir(), store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	f := &fixture{s: New(h), h: h, root: t.TempDir(), library: id.New(), shelf: id.New()}
	f.mara, f.june = f.person(t, "mara", false), f.person(t, "june", true)
	f.write(t, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
		VALUES (?, 'Library', ?, ?, 'group', 'server')`, f.library, []byte("library"), f.june)
	f.write(t, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
		VALUES (?, 'Shelf', ?, ?, 'private', 'server')`, f.shelf, []byte("shelf"), f.mara)
	return f
}

func (f *fixture) update(t *testing.T, fn func(ctx context.Context, tx *store.Tx) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := f.h.Update(ctx, fn); err != nil {
		t.Fatalf("update: %v", err)
	}
}

func (f *fixture) write(t *testing.T, query string, args ...any) {
	t.Helper()
	f.update(t, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, query, args...)
		return err
	})
}

func (f *fixture) person(t *testing.T, username string, admin bool) identity.UserID {
	t.Helper()
	uid := id.New()
	f.write(t, `INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 1, 1)`, uid, username+"@example.invalid", username, username, admin)
	return identity.UserID(uid)
}

// album adds an album of one track to coll, with the file both name. Its
// release gave it names, one vote each, and its file's genre tag is tag.
func (f *fixture) album(t *testing.T, coll id.ID, title, tag string, names ...string) id.ID {
	t.Helper()
	album, sub, track := id.New(), id.New(), id.New()
	f.write(t, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
		declared_bytes, reserved_bytes, created_at, updated_at) VALUES (?, ?, ?, 'album', 'files', 'admitted', 'vinyl', 1, 0, 1, 1)`, sub, f.mara, coll)
	a := catalog.Album{ID: album, Collection: coll, Submission: sub, User: f.mara, Source: "vinyl",
		AlbumKey: append(album[:], album[:]...), RelDir: title, Title: title, Artist: "The Pines", DiscTotal: 1,
		Genres: &musicbrainz.Genres{}}
	for _, name := range names {
		a.Genres.Album = append(a.Genres.Album, musicbrainz.GenreCount{Name: name, Count: 1})
	}
	rel := filepath.Join(title, "01.flac")
	f.update(t, func(ctx context.Context, tx *store.Tx) error {
		if err := catalog.AddAlbum(ctx, tx, a, 1); err != nil {
			return err
		}
		if err := catalog.AddTrack(ctx, tx, a, catalog.Track{ID: track, RelPath: rel, Disc: 1, Track: 1, Title: "One", Artist: "The Pines",
			Genre: tag, AudioKey: track[:], FileHash: append(track[:], track[:]...), Size: 1,
			SampleRate: 44100, BitsPerSample: 16, Channels: 2, Samples: 1}); err != nil {
			return err
		}
		return catalog.FillGenres(ctx, tx, album)
	})
	var collRoot []byte
	if err := f.h.QueryRow(t.Context(), `SELECT root_path FROM collections WHERE id = ?`, coll).Scan(&collRoot); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.root, string(collRoot), rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("GENRE="+tag), 0o644); err != nil {
		t.Fatal(err)
	}
	// An hour-old file shows a write that puts the same bytes back.
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	return album
}

// A fileState is what a write to a file would change.
type fileState struct {
	bytes    string
	modified time.Time
}

// files reads every file under the two collections, by path.
func (f *fixture) files(t *testing.T) map[string]fileState {
	t.Helper()
	found := map[string]fileState{}
	err := filepath.WalkDir(f.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		found[path] = fileState{string(b), info.ModTime()}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// TestGenreChangesWriteNoFile: a change to the genre list leaves every
// file under the library, and each track's stored genre tag, as they
// were. Fixture state: one album whose genre comes from its release and
// one whose genre comes from its file's tag, both of which a new style
// reaches.
//
// Mutation: retag-on-add, an add writes the new name into a file's tag.
func TestGenreChangesWriteNoFile(t *testing.T) {
	f := newFixture(t)
	// A stored path is relative to the library's root, so from there a
	// write that follows one reaches its file.
	t.Chdir(f.root)
	f.album(t, f.library, "Named", "Rock", "zamrock")
	f.album(t, f.library, "Tagged", "Zamrock")
	before := f.files(t)
	if len(before) != 2 {
		t.Fatalf("the library holds %d files, want 2", len(before))
	}

	style := f.add(t, ops.AddGenreRequest{Name: "Zamrock", GenreID: new(int64(14))})
	f.tick(t, style.ID, false)

	var filled int
	if err := f.h.QueryRow(t.Context(), `SELECT count(*) FROM album_genres WHERE genre_id = ?`, style.ID).Scan(&filled); err != nil {
		t.Fatal(err)
	}
	if filled != 2 {
		t.Errorf("%d albums have the new style, want 2", filled)
	}
	if after := f.files(t); !maps.Equal(after, before) {
		t.Errorf("the library's files are %v, want %v", after, before)
	}
	if got, want := f.strs(t, `SELECT a.title || ' ' || t.genre FROM tracks t JOIN albums a ON a.id = t.album_id ORDER BY a.title`),
		[]string{"Named Rock", "Tagged Zamrock"}; !slices.Equal(got, want) {
		t.Errorf("the stored tags are %v, want %v", got, want)
	}
}

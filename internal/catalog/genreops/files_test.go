package genreops

import (
	"context"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// A fixture is a store whose two collections lie under root: the
// group's library, and mara's private shelf, which june, the admin,
// can't see.
type fixture struct {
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
	f := &fixture{h: h, root: t.TempDir(), library: id.New(), shelf: id.New()}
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

// tags reads tracks.genre by its album's title.
func (f *fixture) tags(t *testing.T) map[string]string {
	t.Helper()
	rows, err := f.h.Query(t.Context(), `SELECT a.title, coalesce(t.genre, '') FROM tracks t JOIN albums a ON a.id = t.album_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	got := map[string]string{}
	for rows.Next() {
		var title, tag string
		if err := rows.Scan(&title, &tag); err != nil {
			t.Fatal(err)
		}
		got[title] = tag
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}

// TestGenreChangesWriteNoFile: a change to the genre list leaves every
// file under the library, and each track's stored genre tag, as they
// were. Fixture state: one album whose genre comes from its release and
// one whose genre comes from its file's tag, which a new style renames.
func TestGenreChangesWriteNoFile(t *testing.T) {
	f := newFixture(t)
	// A stored path is relative to the library's root, so from there a
	// write that follows one reaches its file.
	t.Chdir(f.root)
	named := f.album(t, f.library, "Named", "Rock", "zamrock")
	tagged := f.album(t, f.library, "Tagged", "Zamrock")
	before := f.files(t)
	if len(before) != 2 {
		t.Fatalf("the library holds %d files, want 2", len(before))
	}

	f.update(t, func(ctx context.Context, tx *store.Tx) error {
		for _, change := range []string{
			`INSERT INTO genres (id, name, name_key, style_of_genre_id, ticked) VALUES (768, 'Zamrock', 'zamrock', 14, 1)`,
			`INSERT INTO genre_names (name_key, genre_id) VALUES ('zamrock', 768)`,
			`UPDATE genres SET ticked = 0 WHERE id = 768`,
		} {
			if _, err := tx.Exec(ctx, change); err != nil {
				return err
			}
		}
		for _, album := range []id.ID{named, tagged} {
			if err := catalog.FillGenres(ctx, tx, album); err != nil {
				return err
			}
		}
		return nil
	})

	var filled int
	if err := f.h.QueryRow(t.Context(), `SELECT count(*) FROM album_genres WHERE genre_id = 768`).Scan(&filled); err != nil {
		t.Fatal(err)
	}
	if filled != 2 {
		t.Errorf("%d albums have the new style, want 2", filled)
	}
	if after := f.files(t); !maps.Equal(after, before) {
		t.Errorf("the library's files are %v, want %v", after, before)
	}
	if got, want := f.tags(t), map[string]string{"Named": "Rock", "Tagged": "Zamrock"}; !maps.Equal(got, want) {
		t.Errorf("the stored tags are %v, want %v", got, want)
	}
}

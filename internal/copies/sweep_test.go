package copies

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// TestReadTracks plants three tracks in one collection, the first and
// the third sharing an audio key, and reads one track a key: the first
// written for each, under the library root.
func TestReadTracks(t *testing.T) {
	h, err := store.OpenServe(t.Context(), t.TempDir(), store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1,
		Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })

	shared, other := bytes.Repeat([]byte{0x11}, 16), bytes.Repeat([]byte{0x22}, 16)
	planted := []struct {
		rel string
		key []byte
	}{
		{"Artist/Album/01 One.flac", shared},
		{"Artist/Album/02 Two.flac", other},
		{"Artist/Album/03 One again.flac", shared},
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err = h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		user, coll, sub, album := id.New(), id.New(), id.New(), id.New()
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
			VALUES (?, 'a@example.invalid', 'Member', 'member', 1, 1, 1)`, user); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, 'lib', CAST('lib' AS BLOB), ?, 'group', 'server')`, coll, user); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
			source, declared_bytes, reserved_bytes, created_at, updated_at)
			VALUES (?, ?, ?, 'album', 'files', 'admitted', 'own_recording', 0, 0, 1, 1)`, sub, user, coll); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key,
			rel_dir, title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at)
			VALUES (?, ?, ?, 'album', ?, 'own_recording', zeroblob(32), CAST('Artist/Album' AS BLOB), 'Album', 'Artist',
				'album', 'artist', 1, 1)`, album, coll, sub, user); err != nil {
			return err
		}
		for i, p := range planted {
			if _, err := tx.Exec(ctx, `INSERT INTO tracks (id, album_id, collection_id, rel_path, disc, track, title, artist,
				title_sort_key, audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples)
				VALUES (?, ?, ?, ?, 1, ?, 'Title', 'Artist', 'title', ?, zeroblob(32), 0, 44100, 16, 2, 0)`,
				id.New(), album, coll, []byte(p.rel), i+1, p.key); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("plant tracks: %v", err)
	}

	got, err := readTracks(t.Context(), h, "/music")
	if err != nil {
		t.Fatalf("readTracks: %v", err)
	}
	want := []track{
		{key: shared, path: "/music/lib/Artist/Album/01 One.flac"},
		{key: other, path: "/music/lib/Artist/Album/02 Two.flac"},
	}
	if len(got) != len(want) {
		t.Fatalf("readTracks = %d tracks %v, want %v", len(got), got, want)
	}
	for i := range want {
		if !bytes.Equal(got[i].key, want[i].key) || got[i].path != want[i].path {
			t.Errorf("track %d = %x %q, want %x %q", i, got[i].key, got[i].path, want[i].key, want[i].path)
		}
	}
}

// Where the song of a [songLibrary] is listed at first, and where a test
// moves it.
const (
	songAt    = "Artist/Album/01 One.flac"
	songMoved = "Artist/Album (Deluxe)/01 One.flac"
)

// A songLibrary is a store that lists one song at songAt, a library root
// that holds no file yet, and an Encoder over both. Its stand-in for
// ffmpeg fails on a source that does not exist.
type songLibrary struct {
	h    *store.Handle
	root string
	leaf string
	key  []byte
	e    *Encoder
	runs string
	// While hold exists, a run removes it, makes started, and waits for
	// resume before it opens its source.
	hold, started, resume string
}

func newSongLibrary(t *testing.T) *songLibrary {
	t.Helper()
	h, err := store.OpenServe(t.Context(), t.TempDir(), store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1,
		Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	signals := t.TempDir()
	l := &songLibrary{h: h, root: t.TempDir(), leaf: t.TempDir(), key: bytes.Repeat([]byte{0x11}, 16),
		hold: filepath.Join(signals, "hold"), started: filepath.Join(signals, "started"),
		resume: filepath.Join(signals, "resume")}

	user, coll, sub, album := id.New(), id.New(), id.New(), id.New()
	l.exec(t, `INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
		VALUES (?, 'a@example.invalid', 'Member', 'member', 1, 1, 1)`, user)
	l.exec(t, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
		VALUES (?, 'lib', CAST('lib' AS BLOB), ?, 'group', 'server')`, coll, user)
	l.exec(t, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
		source, declared_bytes, reserved_bytes, created_at, updated_at)
		VALUES (?, ?, ?, 'album', 'files', 'admitted', 'own_recording', 0, 0, 1, 1)`, sub, user, coll)
	l.exec(t, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key,
		rel_dir, title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at)
		VALUES (?, ?, ?, 'album', ?, 'own_recording', zeroblob(32), CAST('Artist/Album' AS BLOB), 'Album', 'Artist',
			'album', 'artist', 1, 1)`, album, coll, sub, user)
	l.exec(t, `INSERT INTO tracks (id, album_id, collection_id, rel_path, disc, track, title, artist,
		title_sort_key, audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples)
		VALUES (?, ?, ?, ?, 1, 1, 'Title', 'Artist', 'title', ?, zeroblob(32), 0, 44100, 16, 2, 0)`,
		id.New(), album, coll, []byte(songAt), l.key)

	program, runs := fakeFFmpeg(t, "if rm '"+l.hold+"' 2>/dev/null; then : > '"+l.started+
		"'; until [ -e '"+l.resume+"' ]; do sleep 0.01; done; fi\n"+
		`for a; do case $a in file:*) [ -f "${a#file:}" ] || exit 1;; esac; done`)
	l.runs = runs
	l.e = NewEncoder(EncoderConfig{Leaf: &Leaf{dir: l.leaf}, Store: h, LibraryRoot: l.root,
		Logger: slog.New(slog.DiscardHandler)})
	l.e.program, l.e.readSpace = program, copyCapRoomy
	return l
}

// exec runs one write in a transaction of its own.
func (l *songLibrary) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err := l.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, query, args...)
		return err
	})
	if err != nil {
		t.Fatalf("%.40s: %v", query, err)
	}
}

// relist makes the library list the song at songMoved.
func (l *songLibrary) relist(t *testing.T) {
	t.Helper()
	l.exec(t, `UPDATE tracks SET rel_path = ?`, []byte(songMoved))
}

// put writes the song's file at rel.
func (l *songLibrary) put(t *testing.T, rel string) {
	t.Helper()
	path := filepath.Join(l.root, "lib", rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	touch(t, path)
}

// remove removes the song's file at rel.
func (l *songLibrary) remove(t *testing.T, rel string) {
	t.Helper()
	if err := os.Remove(filepath.Join(l.root, "lib", rel)); err != nil {
		t.Fatal(err)
	}
}

func (l *songLibrary) tracks(t *testing.T) []track {
	t.Helper()
	tracks, err := readTracks(t.Context(), l.h, l.root)
	if err != nil {
		t.Fatalf("readTracks: %v", err)
	}
	return tracks
}

func (l *songLibrary) sweep(t *testing.T) {
	t.Helper()
	l.e.sweepTracks(t.Context(), l.tracks(t))
}

// sweepDuring sweeps, and calls during once ffmpeg has started and
// before it opens the song.
func (l *songLibrary) sweepDuring(t *testing.T, during func()) {
	t.Helper()
	touch(t, l.hold)
	tracks, swept := l.tracks(t), make(chan struct{})
	go func() {
		defer close(swept)
		l.e.sweepTracks(t.Context(), tracks)
	}()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(l.started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("ffmpeg never started")
		}
	}
	during()
	touch(t, l.resume)
	<-swept
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// want fails t unless the song's copies directory reads state, one of
// "copied", "marked", and "unmarked", and ffmpeg has run once for each
// of sources, in order.
func (l *songLibrary) want(t *testing.T, when, state string, sources ...string) {
	t.Helper()
	got := "unmarked"
	switch files := copyCapFiles(t, l.leaf, l.key); {
	case slices.Equal(files, allSix):
		got = "copied"
	case slices.Equal(files, []string{"failed"}):
		got = "marked"
	case len(files) != 0:
		t.Errorf("%s, the song's copies directory holds %q", when, files)
	}
	if got != state {
		t.Errorf("%s, the song is %s, want %s", when, got, state)
	}
	var read []string
	for _, run := range copyCapRuns(t, l.runs) {
		_, rest, _ := strings.Cut(run, " -i file:"+l.root+"/lib/")
		source, _, _ := strings.Cut(rest, " -map ")
		read = append(read, source)
	}
	if !slices.Equal(read, sources) {
		t.Errorf("%s, ffmpeg has read %q, want %q", when, read, sources)
	}
}

// TestReadPath reads one song's path as two collections list it and then
// as none does. The first written track is in the collection written
// last, so the order of the collections can't pick the right one.
func TestReadPath(t *testing.T) {
	l := newSongLibrary(t)
	coll, sub, album := id.New(), id.New(), id.New()
	l.exec(t, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
		SELECT ?, 'second', CAST('second' AS BLOB), user_id, visibility, writer FROM collections`, coll)
	l.exec(t, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
		source, declared_bytes, reserved_bytes, created_at, updated_at)
		SELECT ?, user_id, ?, verdict_unit, container, state,
			source, declared_bytes, reserved_bytes, created_at, updated_at FROM submissions`, sub, coll)
	l.exec(t, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key,
		rel_dir, title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at)
		SELECT ?, ?, ?, unit, user_id, source, album_key,
			rel_dir, title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at FROM albums`, album, coll, sub)
	l.exec(t, `INSERT INTO tracks (rowid, id, album_id, collection_id, rel_path, disc, track, title, artist,
		title_sort_key, audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples)
		SELECT 0, ?, ?, ?, rel_path, disc, track, title, artist,
			title_sort_key, audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples FROM tracks`,
		id.New(), album, coll)

	for _, tt := range []struct {
		name string
		key  []byte
		want string
	}{
		{"listed twice", l.key, "/music/second/Artist/Album/01 One.flac"},
		{"not listed", bytes.Repeat([]byte{0x22}, 16), ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readPath(t.Context(), l.h, "/music", tt.key)
			if err != nil || got != tt.want {
				t.Errorf("readPath = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

// TestSweepFollowsAMovedTrack moves a song while a sweep that listed it
// runs. A repair renames the files before it commits the rows, so a song
// moves on disk alone, or on disk and in its row.
func TestSweepFollowsAMovedTrack(t *testing.T) {
	t.Run("before the encode", func(t *testing.T) {
		l := newSongLibrary(t)
		listed := l.tracks(t)
		l.put(t, songMoved)
		l.relist(t)
		l.e.sweepTracks(t.Context(), listed)
		l.want(t, "after the sweep", "copied", songMoved)
	})

	t.Run("during the encode", func(t *testing.T) {
		l := newSongLibrary(t)
		l.put(t, songAt)
		l.sweepDuring(t, func() {
			l.remove(t, songAt)
			l.put(t, songMoved)
			l.relist(t)
		})
		l.want(t, "after the sweep", "unmarked", songAt)
		l.sweep(t)
		l.want(t, "after the next sweep", "copied", songAt, songMoved)
	})

	t.Run("during the encode, on disk alone", func(t *testing.T) {
		l := newSongLibrary(t)
		l.put(t, songAt)
		l.sweepDuring(t, func() {
			l.remove(t, songAt)
			l.put(t, songMoved)
		})
		l.want(t, "after the sweep", "unmarked", songAt)
		l.relist(t)
		l.sweep(t)
		l.want(t, "after the next sweep", "copied", songAt, songMoved)
	})

	// The file was missing at this path a sweep ago too, so only the
	// changed row tells a move from a song that is gone.
	t.Run("during the encode, in its row alone", func(t *testing.T) {
		l := newSongLibrary(t)
		l.sweep(t)
		l.sweepDuring(t, func() { l.relist(t) })
		l.want(t, "after the second sweep", "unmarked", songAt, songAt)
		l.put(t, songMoved)
		l.sweep(t)
		l.want(t, "after the next sweep", "copied", songAt, songAt, songMoved)
	})

	t.Run("out of the library", func(t *testing.T) {
		l := newSongLibrary(t)
		listed := l.tracks(t)
		l.exec(t, `DELETE FROM tracks`)
		l.e.sweepTracks(t.Context(), listed)
		l.want(t, "after the sweep", "unmarked")
	})
}

// TestSweepMarksAMissingTrackAtTheSecond sweeps over a song whose file
// is not there: only a second miss in a row at one path marks it.
func TestSweepMarksAMissingTrackAtTheSecond(t *testing.T) {
	t.Run("gone", func(t *testing.T) {
		l := newSongLibrary(t)
		l.sweep(t)
		l.want(t, "after one sweep", "unmarked", songAt)
		l.sweep(t)
		l.want(t, "after two sweeps", "marked", songAt, songAt)
		l.sweep(t)
		l.want(t, "after three sweeps", "marked", songAt, songAt)
	})

	t.Run("back between the sweeps", func(t *testing.T) {
		l := newSongLibrary(t)
		l.sweep(t)
		l.want(t, "after one sweep", "unmarked", songAt)
		l.put(t, songAt)
		l.sweep(t)
		l.want(t, "after two sweeps", "copied", songAt, songAt)
	})

	t.Run("missing at two paths", func(t *testing.T) {
		l := newSongLibrary(t)
		l.sweep(t)
		l.relist(t)
		l.sweep(t)
		l.want(t, "after a miss at each path", "unmarked", songAt, songMoved)
		l.sweep(t)
		l.want(t, "after a second miss at the new path", "marked", songAt, songMoved, songMoved)
	})
}

// TestSweepStopsWhenAPathIsUnread fails the read of a song's path, once
// before its encode and once after it failed. Neither marks the song, and
// neither lets the sweep go on to the next.
func TestSweepStopsWhenAPathIsUnread(t *testing.T) {
	for _, tt := range []struct {
		name string
		// reads is how many reads answer before one fails.
		reads, runs int
	}{
		{"before the encode", 0, 0},
		{"after a failed encode", 1, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			leaf := t.TempDir()
			program, log := fakeFFmpeg(t, "exit 3")
			e := copyCapEncoder(leaf, program)
			logged := copyCapLog(e)
			src := filepath.Join(t.TempDir(), "PLANTEDNAME.flac")
			touch(t, src)
			reads := 0
			e.readPath = func(context.Context, track) (string, error) {
				reads++
				if reads > tt.reads {
					return "", errors.New("planted")
				}
				return src, nil
			}
			tracks := []track{{key: bytes.Repeat([]byte{0x01}, 16)}, {key: bytes.Repeat([]byte{0x02}, 16)}}
			e.sweepTracks(t.Context(), tracks)

			if got := len(copyCapRuns(t, log)); got != tt.runs {
				t.Errorf("%d ffmpeg runs, want %d", got, tt.runs)
			}
			for _, tr := range tracks {
				if got := copyCapFiles(t, leaf, tr.key); len(got) != 0 {
					t.Errorf("the directory of %x holds %q, want nothing", tr.key, got)
				}
			}
			copyCapWantRecords(t, logged, 1, "after the sweep")
			if !strings.Contains(logged.String(), "planted") {
				t.Errorf("the record does not name the error:\n%s", logged)
			}
			if strings.Contains(logged.String(), "PLANTEDNAME") {
				t.Errorf("the log names the song's file:\n%s", logged)
			}
		})
	}
}

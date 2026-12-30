package intake

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// A cutRepair is a repair whose build is whole and whose entry is open,
// with nothing moved yet: the point from which a test moves directories
// as a repair cut short leaves them.
type cutRepair struct {
	sub id.ID
	// from and final are the album's directory in the library and the
	// place its entry gives the build. old and build are the two under the
	// repair's staging directory.
	from, final, old, build string
	// before and built are the files of the album and of its build.
	before, built map[string]string
	cover         Cover
}

// cutShort admits an album, changes its kept cover, and runs its repair
// up to its open entry. With renamed set, the entry gives the album
// another directory, under an artist the library doesn't hold yet.
func cutShort(t *testing.T, f *admitFixture, shelf *coverShelf, sub id.ID, renamed bool) *cutRepair {
	t.Helper()
	c := &cutRepair{sub: sub, from: f.albumDir(t, sub)}
	c.final, c.before = c.from, fileSums(t, c.from)
	c.cover, _ = keptPicture(t, 200)
	shelf.set(sub, c.cover)
	if err := f.in.queueCovers(deadline(t)); err != nil {
		t.Fatal(err)
	}
	r, ok, err := catalog.NextRepair(deadline(t), f.h)
	if err != nil || !ok {
		t.Fatalf("next repair = %v, %v, want the album's", ok, err)
	}
	lib, err := os.OpenRoot(f.library)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lib.Close() }()
	if _, err := f.in.buildRepair(deadline(t), lib, r); err != nil {
		t.Fatalf("build the repair: %v", err)
	}
	staged := f.path(filepath.Join("repair", r.ID.String()))
	c.old, c.build = filepath.Join(staged, "old"), filepath.Join(staged, "new")
	c.built = fileSums(t, c.build)
	if len(c.built) != 4 || c.built["cover.jpg"] != fmt.Sprintf("%x", c.cover.Hash) {
		t.Fatalf("the build holds %v, want two tracks, a scan, and the new cover", c.built)
	}
	if renamed {
		c.final = filepath.Join(f.rootOf(t, sub), "Beth Gibbons", "Dummy")
		f.exec(t, `UPDATE album_repairs SET final_dir = ? WHERE id = ?`, []byte("Beth Gibbons/Dummy"), r.ID)
	}
	assertRepairs(t, f, sub, repairLine("cover", "open", c.cover.Hash))
	return c
}

// exec runs one write over f's store.
func (f *admitFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if err := f.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, query, args...)
		return err
	}); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// rename moves directory from to to, whose parent it makes.
func rename(t *testing.T, from, to string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

func removeAll(t *testing.T, dir string) {
	t.Helper()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
}

// damage changes one byte of a track in dir, keeping its size.
func (f *admitFixture) damage(t *testing.T, dir string) {
	t.Helper()
	name := filepath.Join(dir, "02 Sour Times.flac")
	data, err := os.ReadFile(name) //nolint:gosec // The path is the fixture's album.
	if err != nil {
		t.Fatal(err)
	}
	f.overwrite(t, name, flipped(data))
}

// inLibrary keys sums, the files of album directory dir, by their paths
// under the library.
func (f *admitFixture) inLibrary(t *testing.T, dir string, sums map[string]string) map[string]string {
	t.Helper()
	under, err := filepath.Rel(f.library, dir)
	if err != nil {
		t.Fatal(err)
	}
	keyed := map[string]string{}
	for name, sum := range sums {
		keyed[filepath.Join(under, name)] = sum
	}
	return keyed
}

// assertOneCopy checks that the library holds want at dir, the files in
// others, and nothing else, and that c's rows name each of its files
// where it lies, by its size and hash.
func (c *cutRepair) assertOneCopy(t *testing.T, f *admitFixture, dir string, want, others map[string]string) {
	t.Helper()
	all := f.inLibrary(t, dir, want)
	maps.Copy(all, others)
	if got := fileSums(t, f.library); !maps.Equal(got, all) {
		t.Errorf("the library holds %v, want %v", got, all)
	}
	if got := f.albumDir(t, c.sub); got != dir {
		t.Errorf("the album's row names %s, want %s", got, dir)
	}
	if got := fmt.Sprintf("%x", coverHash(t, f.h, c.sub)); got != want["cover.jpg"] {
		t.Errorf("the album's row holds cover %s, want %s", got, want["cover.jpg"])
	}
	rows := readTracks(t, f, c.sub)
	if len(rows) != 2 {
		t.Fatalf("%d track rows, want 2", len(rows))
	}
	for i, name := range []string{"01 Mysterons.flac", "02 Sour Times.flac"} {
		file := filepath.Join(f.rootOf(t, c.sub), string(rows[i].relPath))
		if file != filepath.Join(dir, name) {
			t.Errorf("track %d's row names %s, want %s in %s", i+1, file, name, dir)
			continue
		}
		info, err := os.Stat(file)
		if err != nil {
			t.Errorf("track %d: %v", i+1, err)
			continue
		}
		if got := fmt.Sprintf("%x", rows[i].fileHash); got != want[name] || rows[i].size != info.Size() {
			t.Errorf("%s's row holds %d bytes and %s, the file %d and %s", name, rows[i].size, got, info.Size(), want[name])
		}
	}
	if !t.Failed() {
		assertBuiltRecorded(t, f, c.sub, dir, want)
	}
}

// TestRepairRecovery: the pass after a repair was cut short finishes it
// or undoes it by where its directories lie, and the album ends as one
// whole copy. Fixture state for each: an album of two tracks and a scan
// whose repair is built and open, its directories then moved as the case
// says, for a repair that keeps the directory's name and one that
// changes it.
//
// Mutation: no-recovery, a pass doesn't settle the open entry.
// Mutation: built-unchecked, a build is taken without a check.
// Mutation: old-read-from-library, the old directory counts as in the
// library when its path there holds one.
// Mutation: other-album-removed, an undo removes what lies at the new
// place whoever's it is.
// Mutation: unfinished-removed, a pass removes a folder whose repair is
// unfinished or unknown.
// Mutation: kept-folder-reused, a repair whose folder holds an old copy
// runs in that folder.
func TestRepairRecovery(t *testing.T) {
	first, _ := keptPicture(t, 40)
	const (
		rerun    = "rerun"    // Back to waiting, and run whole in the same pass.
		finished = "finished" // The build is in, where the entry says.
		undone   = "undone"   // The old directory is back.
	)
	for _, tc := range []struct {
		name string
		cut  func(t *testing.T, f *admitFixture, c *cutRepair)
		ends string
		// renamedOnly marks a case whose two places must differ.
		renamedOnly bool
	}{
		{name: "old in the library, new in staging", ends: rerun,
			cut: func(*testing.T, *admitFixture, *cutRepair) {}},
		{name: "old in the library, new lost", ends: rerun,
			cut: func(t *testing.T, _ *admitFixture, c *cutRepair) { removeAll(t, c.build) }},
		{name: "old in the library, its staging directory lost", ends: rerun,
			cut: func(t *testing.T, _ *admitFixture, c *cutRepair) { removeAll(t, filepath.Dir(c.build)) }},
		{name: "old in staging, new in staging", ends: finished,
			cut: func(t *testing.T, _ *admitFixture, c *cutRepair) { rename(t, c.from, c.old) }},
		{name: "old in staging, new in the library", ends: finished,
			cut: func(t *testing.T, _ *admitFixture, c *cutRepair) {
				rename(t, c.from, c.old)
				rename(t, c.build, c.final)
			}},
		{name: "old in staging, new lost", ends: undone,
			cut: func(t *testing.T, _ *admitFixture, c *cutRepair) {
				rename(t, c.from, c.old)
				removeAll(t, c.build)
			}},
		{name: "old in staging, new changed in staging", ends: undone,
			cut: func(t *testing.T, f *admitFixture, c *cutRepair) {
				rename(t, c.from, c.old)
				f.damage(t, c.build)
			}},
		{name: "old in staging, new short of a file in staging", ends: undone,
			cut: func(t *testing.T, _ *admitFixture, c *cutRepair) {
				rename(t, c.from, c.old)
				removeAll(t, filepath.Join(c.build, "cover.jpg"))
			}},
		{name: "old in staging, new changed in the library", ends: undone,
			cut: func(t *testing.T, f *admitFixture, c *cutRepair) {
				rename(t, c.from, c.old)
				rename(t, c.build, c.final)
				f.damage(t, c.final)
			}},
		{name: "old in staging, new in the library with a file more", ends: undone,
			cut: func(t *testing.T, f *admitFixture, c *cutRepair) {
				rename(t, c.from, c.old)
				rename(t, c.build, c.final)
				f.overwrite(t, filepath.Join(c.final, "notes.txt"), []byte("stray"))
			}},
		{name: "old in staging, new in staging, another album at its place", ends: undone, renamedOnly: true,
			cut: func(t *testing.T, f *admitFixture, c *cutRepair) {
				rename(t, c.from, c.old)
				f.anotherAt(t, c)
			}},
		{name: "old in staging, new lost, another album at its place", ends: undone, renamedOnly: true,
			cut: func(t *testing.T, f *admitFixture, c *cutRepair) {
				rename(t, c.from, c.old)
				removeAll(t, c.build)
				f.anotherAt(t, c)
			}},
	} {
		for _, renamed := range []bool{false, true} {
			if tc.renamedOnly && !renamed {
				continue
			}
			name := tc.name + ", the name kept"
			if renamed {
				name = tc.name + ", the name changed"
			}
			t.Run(name, func(t *testing.T) {
				f, shelf, m := coverFixture(t)
				sub := f.admittedWith(t, shelf, m, 1, first)
				other := f.admittedWith(t, shelf, m, 20, first)
				c := cutShort(t, f, shelf, sub, renamed)
				tc.cut(t, f, c)
				otherDir := f.albumDir(t, other)
				others := f.inLibrary(t, otherDir, fileSums(t, otherDir))
				if len(others) != 4 {
					t.Fatalf("the other album holds %v, want 4 files", others)
				}
				otherRows := rowsOfAlbum(t, f, other)
				var logged bytes.Buffer
				f.in.cfg.Log = slog.New(slog.NewTextHandler(&logged, nil))

				f.pass(t)
				dir, want, state := c.from, c.built, "done"
				switch tc.ends {
				case finished:
					dir = c.final
				case undone:
					want, state = c.before, "refused"
				}
				for _, pass := range []string{"first", "next"} {
					assertRepairs(t, f, sub, repairLine("cover", state, c.cover.Hash))
					c.assertOneCopy(t, f, dir, want, others)
					if got := rowsOfAlbum(t, f, other); !slices.Equal(got, otherRows) {
						t.Errorf("the other album's rows = %q, want %q", got, otherRows)
					}
					if t.Failed() {
						t.Fatalf("after the %s pass", pass)
					}
					f.pass(t)
				}
				f.assertNoRepairFiles(t)
				if strings.Contains(logged.String(), "folder=repair/") {
					t.Errorf("a pass kept the folder of a repair it settled:\n%s", logged.String())
				}
			})
		}
	}

	// Dropping the artist's only other album removes the directory a
	// repair took its album from.
	for _, tc := range []struct {
		name, state string
		lost        bool
	}{
		{"the artist's directory gone, new in staging", "done", false},
		{"the artist's directory gone, new lost", "refused", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, shelf, m := coverFixture(t)
			sub := f.admittedWith(t, shelf, m, 1, first)
			c := cutShort(t, f, shelf, sub, false)
			rename(t, c.from, c.old)
			if err := os.Remove(filepath.Dir(c.from)); err != nil {
				t.Fatal(err)
			}
			want := c.built
			if tc.lost {
				removeAll(t, c.build)
				want = c.before
			}

			f.pass(t)
			assertRepairs(t, f, sub, repairLine("cover", tc.state, c.cover.Hash))
			c.assertOneCopy(t, f, c.from, want, nil)
		})
	}

	// A repair stopped while it builds has moved nothing, and its build
	// directory is part written.
	t.Run("stopped while building", func(t *testing.T) {
		f, shelf, m := coverFixture(t)
		sub := f.admittedWith(t, shelf, m, 1, first)
		c := cutShort(t, f, shelf, sub, false)
		f.exec(t, `UPDATE album_repairs SET state = 'building', from_dir = NULL, build_dir = NULL, final_dir = NULL, built = NULL`)
		removeAll(t, filepath.Join(c.build, "02 Sour Times.flac"))

		f.pass(t)
		assertRepairs(t, f, sub, repairLine("cover", "done", c.cover.Hash))
		c.assertOneCopy(t, f, c.from, c.built, nil)
		f.pass(t)
		f.assertNoRepairFiles(t)
	})

	// With the album in neither place, the build may be the last copy of
	// it, so the entry stays open over it.
	t.Run("the album in neither place", func(t *testing.T) {
		f, shelf, m := coverFixture(t)
		sub := f.admittedWith(t, shelf, m, 1, first)
		c := cutShort(t, f, shelf, sub, false)
		away := filepath.Join(t.TempDir(), "away")
		rename(t, c.from, away)

		f.pass(t)
		assertRepairs(t, f, sub, repairLine("cover", "open", c.cover.Hash))
		if got := fileSums(t, c.build); !maps.Equal(got, c.built) {
			t.Errorf("the build holds %v, want %v whole", got, c.built)
		}
		rename(t, away, c.from)
		f.pass(t)
		assertRepairs(t, f, sub, repairLine("cover", "done", c.cover.Hash))
		c.assertOneCopy(t, f, c.from, c.built, nil)
	})

	// A repair closes before its files are removed, so a crash between the
	// two leaves them.
	t.Run("the folder of a closed repair", func(t *testing.T) {
		f, shelf, m := coverFixture(t)
		album := albumIDOf(t, f, f.admittedWith(t, shelf, m, 1, first))
		for _, state := range []string{"done", "refused"} {
			repair := id.New()
			f.exec(t, `INSERT INTO album_repairs (id, album_id, kind, cover_hash, state, requested_at, at)
				VALUES (?, ?, 'cover', ?, ?, 1, 1)`, repair, album, first.Hash, state)
			f.write(t, "repair/"+repair.String()+"/old/01 Gone.flac", []byte("debris"))
		}
		f.pass(t)
		f.assertNoRepairFiles(t)
	})

	// Restoring a database from before the repair was asked for leaves its
	// folder with no row.
	t.Run("a folder the database has no repair for", func(t *testing.T) {
		f, shelf, m := coverFixture(t)
		sub := f.admittedWith(t, shelf, m, 1, first)
		c := cutShort(t, f, shelf, sub, false)
		rename(t, c.from, c.old)
		f.exec(t, `DELETE FROM album_repairs`)
		for range 3 {
			f.assertKept(t, c, c.built)
		}
		assertRepairs(t, f, sub, repairLine("cover", "refused", c.cover.Hash))
	})

	// Restoring a database from before the repair's entry opened leaves
	// its folder with a row that never says the album moved. The repair
	// may then run, end, and run again, and the old copy outlasts each.
	for _, tc := range []struct {
		name, state string
		// library puts in the library what it holds after the restore.
		library func(t *testing.T, c *cutRepair)
		ends    string
	}{
		{name: "the album gone from the library", state: "waiting", ends: "refused",
			library: func(*testing.T, *cutRepair) {}},
		{name: "stopped while building", state: "building", ends: "refused",
			library: func(*testing.T, *cutRepair) {}},
		{name: "its build in the library", state: "waiting", ends: "refused",
			library: func(t *testing.T, c *cutRepair) { rename(t, c.build, c.from) }},
		{name: "the album restored to the library", state: "waiting", ends: "done",
			library: func(t *testing.T, c *cutRepair) {
				if err := os.CopyFS(c.from, os.DirFS(c.old)); err != nil {
					t.Fatal(err)
				}
			}},
	} {
		t.Run("the folder of an unfinished repair, "+tc.name, func(t *testing.T) {
			f, shelf, m := coverFixture(t)
			sub := f.admittedWith(t, shelf, m, 1, first)
			c := cutShort(t, f, shelf, sub, false)
			rename(t, c.from, c.old)
			tc.library(t, c)
			build := fileSums(t, c.build)
			f.exec(t, `UPDATE album_repairs SET state = ?, from_dir = NULL, build_dir = NULL, final_dir = NULL, built = NULL`, tc.state)

			f.assertKept(t, c, build)
			assertRepairs(t, f, sub, repairLine("cover", tc.ends, c.cover.Hash))
			f.assertKept(t, c, build)
			if tc.ends == "done" {
				if got := fileSums(t, c.from); !maps.Equal(got, c.built) {
					t.Errorf("the album holds %v, want the build %v", got, c.built)
				}
			}
			next, _ := keptPicture(t, 90)
			shelf.set(sub, next)
			f.assertKept(t, c, build)
			assertRepairs(t, f, sub, repairLine("cover", tc.ends, c.cover.Hash), repairLine("cover", tc.ends, next.Hash))
			f.assertKept(t, c, build)
			if n := f.entries(t, "repair"); n != 1 {
				t.Errorf("staging holds %d directories under repair/, want the kept one alone", n)
			}
		})
	}
}

// TestKeepRepairOfAMissingAlbum: a pass removes the folder of a closed
// repair only while every track the database lists for its album lies in
// the library as a file that isn't empty. Fixture state for each: an album whose
// repair ended done, which gave it another directory, or refused, and
// that repair's folder back in staging with the old copy and the build,
// as after a newer database is restored over a repair cut short. The
// library is then changed as the case says.
//
// Mutation: no-look, a pass removes a closed repair's folder without a
// look in the library.
// Mutation: folder-only, an album counts as in the library when its
// directory exists.
func TestKeepRepairOfAMissingAlbum(t *testing.T) {
	first, _ := keptPicture(t, 40)
	const song = "02 Sour Times.flac"
	for _, tc := range []struct {
		name string
		// library changes the library, where the album lies at c.final.
		library func(t *testing.T, f *admitFixture, c *cutRepair)
		// back is what the album holds once its files are put back, nil
		// when they aren't and the folder stays.
		back func(c *cutRepair) map[string]string
	}{
		{name: "album folder gone",
			library: func(t *testing.T, _ *admitFixture, c *cutRepair) { removeAll(t, c.final) }},
		{name: "folder empty",
			library: func(t *testing.T, _ *admitFixture, c *cutRepair) {
				removeAll(t, c.final)
				if err := os.Mkdir(c.final, 0o750); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "one song gone",
			library: func(t *testing.T, _ *admitFixture, c *cutRepair) { removeAll(t, filepath.Join(c.final, song)) }},
		{name: "a directory at a song's place",
			library: func(t *testing.T, _ *admitFixture, c *cutRepair) {
				removeAll(t, filepath.Join(c.final, song))
				if err := os.Mkdir(filepath.Join(c.final, song), 0o750); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "one song empty",
			library: func(t *testing.T, f *admitFixture, c *cutRepair) {
				removeAll(t, filepath.Join(c.final, song))
				f.overwrite(t, filepath.Join(c.final, song), nil)
			}},
		{name: "library unreadable",
			library: func(t *testing.T, f *admitFixture, _ *cutRepair) {
				if err := os.Chmod(f.library, 0); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(f.library, 0o750) }) //nolint:gosec // As the server makes it.
			}},
		{name: "put back", back: func(c *cutRepair) map[string]string { return c.built },
			library: func(t *testing.T, _ *admitFixture, c *cutRepair) {
				removeAll(t, c.final)
				rename(t, c.build, c.final)
			}},
		{name: "old copy put back", back: func(c *cutRepair) map[string]string { return c.before },
			library: func(t *testing.T, _ *admitFixture, c *cutRepair) {
				removeAll(t, c.final)
				rename(t, c.old, c.final)
			}},
	} {
		for _, state := range []string{"done", "refused"} {
			t.Run(tc.name+"/"+state, func(t *testing.T) {
				f, shelf, m := coverFixture(t)
				sub := f.admittedWith(t, shelf, m, 1, first)
				c := cutShort(t, f, shelf, sub, state == "done")
				rename(t, c.from, c.old)
				folder := filepath.Dir(c.old)
				aside := filepath.Join(t.TempDir(), "aside")
				if err := os.CopyFS(aside, os.DirFS(folder)); err != nil {
					t.Fatal(err)
				}
				if state == "refused" {
					removeAll(t, c.build)
				}
				f.pass(t)
				assertRepairs(t, f, sub, repairLine("cover", state, c.cover.Hash))
				if got := f.albumDir(t, sub); got != c.final {
					t.Fatalf("the album lies at %s, want %s", got, c.final)
				}
				f.assertNoRepairFiles(t)
				rename(t, aside, folder)
				tc.library(t, f, c)

				if tc.back != nil {
					f.pass(t)
					f.assertNoRepairFiles(t)
					if got, want := fileSums(t, c.final), tc.back(c); !maps.Equal(got, want) {
						t.Errorf("the album holds %v, want %v", got, want)
					}
					return
				}
				for range 2 {
					record := strings.ReplaceAll(f.assertKept(t, c, c.built), `"`, "") // A value with a space is quoted.
					if !strings.Contains(record, " state="+state+" place="+c.final+" cause=") {
						t.Errorf("the record %q doesn't name the state %s and the place %s", record, state, c.final)
					}
				}
			})
		}
	}
}

// TestKeepBuildOfAMissingAlbum: a repair that isn't closed yet keeps its
// build while the library lacks a track of its album, whether a pass
// queues it again or refuses it. Fixture state for each: a repair whose
// build is whole in staging with no old copy beside it, under a row in
// the state named, as after an older database is restored without its
// library. The library is then changed as the case says.
//
// Mutations: build-unlooked, a repair's build is removed without a look
// in the library; build-cleared, a new build clears the last one without
// that look.
func TestKeepBuildOfAMissingAlbum(t *testing.T) {
	first, _ := keptPicture(t, 40)
	for _, tc := range []struct {
		name    string
		library func(t *testing.T, dir string)
	}{
		{"album folder gone", removeAll},
		{"folder empty", func(t *testing.T, dir string) {
			removeAll(t, dir)
			if err := os.Mkdir(dir, 0o750); err != nil {
				t.Fatal(err)
			}
		}},
		{"one song gone", func(t *testing.T, dir string) { removeAll(t, filepath.Join(dir, "02 Sour Times.flac")) }},
		{"one song empty", func(t *testing.T, dir string) {
			if err := os.Truncate(filepath.Join(dir, "02 Sour Times.flac"), 0); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		for _, state := range []string{"waiting", "building", "open"} {
			t.Run(tc.name+"/"+state, func(t *testing.T) {
				f, shelf, m := coverFixture(t)
				c := cutShort(t, f, shelf, f.admittedWith(t, shelf, m, 1, first), false)
				if state != "open" {
					f.exec(t, `UPDATE album_repairs SET state = ?, from_dir = NULL, build_dir = NULL, final_dir = NULL, built = NULL`, state)
				}
				tc.library(t, c.from)
				repair := filepath.Base(filepath.Dir(c.build))

				for _, pass := range []string{"first", "next"} {
					var logged bytes.Buffer
					f.in.cfg.Log = slog.New(slog.NewTextHandler(&logged, nil))
					f.pass(t)
					if got := fileSums(t, c.build); !maps.Equal(got, c.built) {
						t.Fatalf("after the %s pass the build holds %v, want %v", pass, got, c.built)
					}
					if !strings.Contains(logged.String(), repair) {
						t.Errorf("the %s pass logged nothing of repair %s:\n%s", pass, repair, logged.String())
					}
				}
			})
		}
	}
}

// assertKept runs one pass and checks that c's folder in staging still
// holds the album's old copy whole, and build beside it, and that one
// record says the folder is kept, which it returns.
func (f *admitFixture) assertKept(t *testing.T, c *cutRepair, build map[string]string) (record string) {
	t.Helper()
	var logged bytes.Buffer
	was := f.in.cfg.Log
	f.in.cfg.Log = slog.New(slog.NewTextHandler(&logged, nil))
	defer func() { f.in.cfg.Log = was }()
	f.pass(t)
	if got := fileSums(t, c.old); !maps.Equal(got, c.before) {
		t.Errorf("the kept folder's old copy holds %v, want %v whole", got, c.before)
	}
	if got := fileSums(t, c.build); !maps.Equal(got, build) {
		t.Errorf("the kept folder's build holds %v, want %v", got, build)
	}
	kept, folder := 0, "folder=repair/"+filepath.Base(filepath.Dir(c.old))
	for line := range strings.Lines(logged.String()) {
		if strings.Contains(line, folder) {
			kept++
			record = line
		}
	}
	if kept != 1 {
		t.Errorf("%d records name the kept folder, want 1:\n%s", kept, logged.String())
	}
	return record
}

// anotherAt moves the fixture's other album, rows and files, to the place
// c's entry gives its build, as an admission there would leave it.
func (f *admitFixture) anotherAt(t *testing.T, c *cutRepair) {
	t.Helper()
	var other id.ID
	if err := f.h.QueryRow(deadline(t), `SELECT submission_id FROM albums WHERE submission_id != ?`, c.sub).Scan(&other); err != nil {
		t.Fatal(err)
	}
	rename(t, f.albumDir(t, other), c.final)
	album := albumIDOf(t, f, other)
	f.exec(t, `UPDATE tracks SET rel_path = CAST('Beth Gibbons/Dummy/' || CAST(substr(rel_path, ?) AS TEXT) AS BLOB) WHERE album_id = ?`,
		len(readAlbum(t, f, other).relDir)+2, album)
	f.exec(t, `UPDATE albums SET rel_dir = ? WHERE id = ?`, []byte("Beth Gibbons/Dummy"), album)
}

// assertNoRepairFiles checks that staging's repair directory holds
// nothing, empty directories included.
func (f *admitFixture) assertNoRepairFiles(t *testing.T) {
	t.Helper()
	if n := f.entries(t, "repair"); n != 0 {
		t.Errorf("staging still holds %d directories under repair/", n)
	}
}

// TestRepairNeverBlocksAdmission: a repair that no pass can settle is
// logged and holds up repairs alone. Fixture state: an album whose
// repair lost its build with the old directory in staging, which refuses
// to give it up; a second album whose kept cover changed; and a third
// accepted.
//
// Mutation: recovery-error-returned, a pass ends on a failed recovery.
func TestRepairNeverBlocksAdmission(t *testing.T) {
	f, shelf, m := coverFixture(t)
	var logged bytes.Buffer
	f.in.cfg.Log = slog.New(slog.NewTextHandler(&logged, nil))
	first, _ := keptPicture(t, 40)
	second, _ := keptPicture(t, 200)
	stuck := f.admittedWith(t, shelf, m, 1, first)
	waiting := f.admittedWith(t, shelf, m, 20, first)
	c := cutShort(t, f, shelf, stuck, false)
	rename(t, c.from, c.old)
	removeAll(t, c.build)
	staged := filepath.Dir(c.old)
	if err := os.Chmod(staged, 0o500); err != nil { //nolint:gosec // The test takes write permission away.
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(staged, 0o750) }) //nolint:gosec // As the server makes it.
	shelf.set(waiting, second)
	repair := filepath.Base(staged)

	for n, seed := range []uint64{40, 60} {
		accepted := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, seed), scan(t))...).id
		shelf.set(accepted, first)
		logged.Reset()
		took, _, err := f.in.admitPass(deadline(t))
		if err != nil {
			t.Errorf("pass %d: %v", n+1, err)
		}
		f.clock.advance(1)
		if got := stateOf(t, f.h, accepted); took != 1 || got != "admitted" {
			t.Errorf("pass %d took %d albums and left the accepted one %s, want it admitted", n+1, took, got)
		}
		assertRepairs(t, f, stuck, repairLine("cover", "open", c.cover.Hash))
		assertRepairs(t, f, waiting, repairLine("cover", "waiting", second.Hash))
		named := 0
		for line := range strings.Lines(logged.String()) {
			if strings.Contains(line, repair) {
				named++
			}
		}
		if named != 1 {
			t.Errorf("pass %d logged %d records naming the repair, want 1:\n%s", n+1, named, logged.String())
		}
	}
	if got := fileSums(t, c.old); !maps.Equal(got, c.before) {
		t.Errorf("the old directory holds %v, want %v whole", got, c.before)
	}

	if err := os.Chmod(staged, 0o750); err != nil { //nolint:gosec // As the server makes it.
		t.Fatal(err)
	}
	f.pass(t)
	assertRepairs(t, f, stuck, repairLine("cover", "refused", c.cover.Hash))
	assertRepairs(t, f, waiting, repairLine("cover", "done", second.Hash))
	if got := fileSums(t, c.from); !maps.Equal(got, c.before) {
		t.Errorf("the album holds %v, want %v back", got, c.before)
	}
}

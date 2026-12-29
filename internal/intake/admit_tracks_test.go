package intake

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/store"
)

// enteredTracks is a loose-files separate-tracks upload, each data one
// FLAC file named NN.flac, credited to Portishead and titled in order
// from titles.
func enteredTracks(titles []string, data ...[]byte) submissionRequest {
	n := tracksOf(data...)
	for i := range n.manifest.Files {
		n.files = append(n.files, fileNames{artist: "Portishead", title: titles[i]})
	}
	return n
}

// acceptedTracks checks a separate-tracks upload through the real gate
// and fails the test unless it lands accepted.
func (f *admitFixture) acceptedTracks(t *testing.T, m identity.UserID, titles []string, data ...[]byte) createdSubmission {
	t.Helper()
	c := f.checkingWith(t, m, enteredTracks(titles, data...), data...)
	f.in.check(deadline(t), c.id)
	if got := stateOf(t, f.h, c.id); got != "accepted" {
		t.Fatalf("fixture state %q (%s), want accepted", got, eventKinds(t, f.h, c.id))
	}
	f.clock.advance(time.Second)
	return c
}

// wantOneTrackKey is the album key of an album of the one track whose
// audio key is audio, worked out here apart from the code under test:
// the SHA-256 over the count 1, as eight big-endian bytes, then the
// audio key, as the gate keys an album.
func wantOneTrackKey(audio []byte) []byte {
	h := sha256.New()
	h.Write([]byte{0, 0, 0, 0, 0, 0, 0, 1})
	h.Write(audio)
	return h.Sum(nil)
}

// tracksDir is where separate-tracks upload sub lands under its
// collection's root.
func tracksDir(sub id.ID) string {
	return "Tracks/" + hex.EncodeToString(sub[:4])
}

// verdictOf is the verdict on sub's file at rel, or "" for none.
func verdictOf(t *testing.T, f *admitFixture, sub id.ID, rel string) string {
	t.Helper()
	var v sql.NullString
	if err := f.h.QueryRow(deadline(t), `SELECT verdict FROM submission_files WHERE submission_id = ? AND rel_path = ?`,
		sub, []byte(rel)).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v.String
}

// oneTrackAlbum is one album row of a separate-tracks upload with its
// one track.
type oneTrackAlbum struct {
	unit, title, artist string
	relDir, relPath     []byte
	albumKey, audioKey  []byte
	tracks              int
}

// oneTrackAlbums reads sub's album rows, by title, each with its track.
func oneTrackAlbums(t *testing.T, f *admitFixture, sub id.ID) []oneTrackAlbum {
	t.Helper()
	got, err := store.QueryAll(deadline(t), f.h, func(rows *sql.Rows) (oneTrackAlbum, error) {
		var a oneTrackAlbum
		return a, rows.Scan(&a.unit, &a.title, &a.artist, &a.relDir, &a.albumKey, &a.relPath, &a.audioKey, &a.tracks)
	}, `SELECT a.unit, a.title, a.artist, a.rel_dir, a.album_key, min(t.rel_path), min(t.audio_key), count(t.id)
		FROM albums a LEFT JOIN tracks t ON t.album_id = a.id WHERE a.submission_id = ? GROUP BY a.id ORDER BY a.title`, sub)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// checkOneTrackAlbums fails the test unless sub was admitted as one
// one-track album for each title, in title order, from the upload's
// file at files[i], under its Tracks directory as names[i], each file at
// its rel_path with the bytes its row hashes.
func checkOneTrackAlbums(t *testing.T, f *admitFixture, sub id.ID, titles, files, names []string) {
	t.Helper()
	if got := stateOf(t, f.h, sub); got != "admitted" {
		t.Fatalf("state = %q (%s), want admitted", got, eventKinds(t, f.h, sub))
	}
	got := oneTrackAlbums(t, f, sub)
	if len(got) != len(titles) {
		t.Fatalf("%d album rows, want %d one-track albums", len(got), len(titles))
	}
	root := f.rootOf(t, sub)
	for i, title := range titles {
		a := got[i]
		wantPath := tracksDir(sub) + "/" + names[i]
		key := gateAudioKey(t, f, sub, files[i])
		if a.unit != "track" || a.title != title || a.artist != "Portishead" || a.tracks != 1 {
			t.Errorf("album %d = unit %q, %q by %q, %d tracks; want track, %q by Portishead, 1", i, a.unit, a.title, a.artist,
				a.tracks, title)
		}
		if string(a.relDir) != tracksDir(sub) || string(a.relPath) != wantPath {
			t.Errorf("album %d at %q, track at %q; want %q and %q", i, a.relDir, a.relPath, tracksDir(sub), wantPath)
		}
		if !bytes.Equal(a.audioKey, key) || !bytes.Equal(a.albumKey, wantOneTrackKey(key)) {
			t.Errorf("album %d audio key %x, album key %x; want the gate's %x and its one-track key", i, a.audioKey, a.albumKey, key)
		}
		var fileHash []byte
		if err := f.h.QueryRow(deadline(t), `SELECT file_hash FROM tracks WHERE rel_path = ?`, a.relPath).Scan(&fileHash); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(root, wantPath))
		if err != nil {
			t.Fatalf("album %d's file is not at its rel_path: %v", i, err)
		}
		if sum := sha256.Sum256(data); !bytes.Equal(sum[:], fileHash) {
			t.Errorf("album %d's file hashes to %x, its row says %x", i, sum, fileHash)
		}
		if tags := mustTags(t, filepath.Join(root, wantPath)); text(tags.Album) != title || text(tags.Title) != title {
			t.Errorf("album %d tags album %q, title %q; want %q for both", i, text(tags.Album), text(tags.Title), title)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, tracksDir(sub)))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(titles) {
		t.Errorf("%d files under %s, want %d: a file with no row", len(entries), tracksDir(sub), len(titles))
	}
	// A rebuild after a stop leaves the stopped entry refused beside the
	// done one.
	if j := journal(t, f, sub); j["done"] != 1 || j["open"] != 0 {
		t.Errorf("journal rows = %v, want one done and none open", j)
	}
}

// checkGone fails the test unless sub left nothing in staging and holds
// no reservation.
func checkGone(t *testing.T, f *admitFixture, c createdSubmission) {
	t.Helper()
	for _, file := range c.files {
		if f.exists(t, tusOf(file.id)) {
			t.Errorf("%s: the staged original is still in staging", file.path)
		}
	}
	if f.exists(t, buildDir(c.id)) {
		t.Error("the build directory is still in staging")
	}
	if got := reservedBytes(t, f.h, c.id); got != 0 {
		t.Errorf("reservation = %d, want 0", got)
	}
}

// TestAdmitTracks admits a separate-tracks upload as one-track albums,
// passing over each track whose audio is already held.
func TestAdmitTracks(t *testing.T) {
	titles := []string{"Mysterons", "Sour Times", "Strangers"}
	files := []string{"01.flac", "02.flac", "03.flac"}
	audio := func(t *testing.T) [][]byte {
		return [][]byte{cdTrack(31, 1).encode(t), cdTrack(32, 2).encode(t), cdTrack(33, 3).encode(t)}
	}

	// Fixture state: an upload of the first track alone and an upload
	// of all three, both accepted, the second checked while the first
	// was out of accepted, so only admission sees the twin.
	t.Run("one already in the collection", func(t *testing.T) {
		f := newAdmitFixture(t)
		m := member(t, f.h)
		data := audio(t)
		first := f.acceptedTracks(t, m, titles[:1], data[0])
		var second createdSubmission
		f.hold(t, first.id, func() { second = f.acceptedTracks(t, m, titles, data...) })

		if n := f.admitAll(t); n != 2 {
			t.Fatalf("admitter took %d submissions, want 2", n)
		}

		checkOneTrackAlbums(t, f, first.id, titles[:1], files[:1], []string{"01 Mysterons.flac"})
		checkOneTrackAlbums(t, f, second.id, []string{"Sour Times", "Strangers"}, files[1:],
			[]string{"02 Sour Times.flac", "03 Strangers.flac"})
		if v := verdictOf(t, f, second.id, "01.flac"); v != "already_in_library" {
			t.Errorf("the held track's verdict = %q, want already_in_library", v)
		}
		for _, rel := range files[1:] {
			if v := verdictOf(t, f, second.id, rel); v != "" {
				t.Errorf("%s verdict = %q, want none", rel, v)
			}
		}
		checkGone(t, f, first)
		checkGone(t, f, second)
		assertStatesMatchEvents(t, f.h)
	})

	// Fixture state: two uploads of the same three tracks, both
	// accepted, the second checked while the first was out of accepted.
	t.Run("all held", func(t *testing.T) {
		f := newAdmitFixture(t)
		m := member(t, f.h)
		data := audio(t)
		first := f.acceptedTracks(t, m, titles, data...)
		var second createdSubmission
		f.hold(t, first.id, func() { second = f.acceptedTracks(t, m, titles, data...) })

		if n := f.admitAll(t); n != 2 {
			t.Fatalf("admitter took %d submissions, want 2", n)
		}

		checkOneTrackAlbums(t, f, first.id, []string{"Mysterons", "Sour Times", "Strangers"}, files,
			[]string{"01 Mysterons.flac", "02 Sour Times.flac", "03 Strangers.flac"})
		if got := stateOf(t, f.h, second.id); got != "rejected" {
			t.Fatalf("second upload = %q (%s), want rejected", got, eventKinds(t, f.h, second.id))
		}
		if kind, reason := lastEvent(t, f.h, second.id); kind != "rejected" || reason != "already_in_library" {
			t.Errorf("second upload's last event = %s %q, want rejected already_in_library", kind, reason)
		}
		for _, rel := range files {
			if v := verdictOf(t, f, second.id, rel); v != "already_in_library" {
				t.Errorf("%s verdict = %q, want already_in_library", rel, v)
			}
		}
		if got := oneTrackAlbums(t, f, second.id); len(got) != 0 {
			t.Errorf("%d album rows for the refused upload, want 0", len(got))
		}
		if j := journal(t, f, second.id); j["open"] != 0 || j["done"] != 0 {
			t.Errorf("refused upload's journal = %v, want no open or done row", j)
		}
		if _, err := os.Stat(filepath.Join(f.rootOf(t, second.id), tracksDir(second.id))); !os.IsNotExist(err) {
			t.Errorf("the refused upload's directory: %v, want none", err)
		}
		checkGone(t, f, second)
		assertStatesMatchEvents(t, f.h)
	})

	// Fixture state: an upload of two tracks accepted on the unlisted
	// route, then a Library album holding the first track's audio
	// written before admission runs.
	t.Run("the Library holds one", func(t *testing.T) {
		f := newAdmitFixture(t)
		m := member(t, f.h)
		data := audio(t)
		c := f.acceptedTracks(t, m, titles[:2], data[0], data[1])
		key := gateAudioKey(t, f, c.id, "01.flac")
		f.plantLibraryTrack(t, m, key)

		if n := f.admitAll(t); n != 1 {
			t.Fatalf("admitter took %d submissions, want 1", n)
		}

		checkOneTrackAlbums(t, f, c.id, []string{"Sour Times"}, files[1:2], []string{"02 Sour Times.flac"})
		if v := verdictOf(t, f, c.id, "01.flac"); v != "already_in_library" {
			t.Errorf("the track the Library holds has verdict %q, want already_in_library", v)
		}
		checkGone(t, f, c)
		assertStatesMatchEvents(t, f.h)
	})

	// Fixture state: a Library album holding the first track's audio,
	// then an upload of two tracks checked against it at the gate.
	t.Run("the Library holds one at the gate", func(t *testing.T) {
		f := newAdmitFixture(t)
		m := member(t, f.h)
		data := audio(t)
		key := gateKeyOf(t, f, m, data[0])
		f.plantLibraryTrack(t, m, key)
		c := f.acceptedTracks(t, m, titles[:2], data[0], data[1])
		if v := verdictOf(t, f, c.id, "01.flac"); v != "already_in_library" {
			t.Errorf("at the gate, the track the Library holds has verdict %q, want already_in_library", v)
		}
		if n := f.admitAll(t); n != 1 {
			t.Fatalf("admitter took %d submissions, want 1", n)
		}
		// The gate's verdict leaves the held track out of the build, so
		// the one kept track takes the upload's first number.
		checkOneTrackAlbums(t, f, c.id, []string{"Sour Times"}, files[1:2], []string{"01 Sour Times.flac"})
	})
}

// gateKeyOf is the audio key the gate records for data, read by
// checking it as a one-track upload that is then cancelled from the
// store, so the key is the gate's own and never this test's.
func gateKeyOf(t *testing.T, f *admitFixture, m identity.UserID, data []byte) []byte {
	t.Helper()
	c := f.checkingWith(t, m, enteredTracks([]string{"Probe"}, data), data)
	f.in.check(deadline(t), c.id)
	key := gateAudioKey(t, f, c.id, "01.flac")
	err := f.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE submissions SET state = 'rejected', reserved_bytes = 0 WHERE id = ?`, c.id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO submission_events (id, submission_id, seq, at, kind)
			SELECT ?, ?, max(seq) + 1, 1, 'rejected' FROM submission_events WHERE submission_id = ?`, id.New(), c.id, c.id)
		return err
	})
	if err != nil {
		t.Fatalf("set the probe aside: %v", err)
	}
	return key
}

// plantLibraryTrack writes an album of one track whose audio key is
// audio into the Library, the collection the main route fills, through
// the catalog's own inserts.
func (f *admitFixture) plantLibraryTrack(t *testing.T, m identity.UserID, audio []byte) {
	t.Helper()
	err := f.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		lib, err := routeCollection(ctx, tx, f.in.cfg.Log, routeDefault, f.s.earliestAdmin)
		if err != nil {
			return err
		}
		sub := id.New()
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
			source, declared_bytes, reserved_bytes, created_at, updated_at)
			VALUES (?, ?, ?, 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1)`, sub, m, lib); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO submission_events (id, submission_id, seq, at, kind)
			VALUES (?, ?, 1, 1, 'admitted')`, id.New(), sub); err != nil {
			return err
		}
		a := catalog.Album{ID: id.New(), Collection: lib, Submission: sub, User: m, Source: "bought",
			AlbumKey: bytes.Repeat([]byte{0x5a}, 32), RelDir: "Portishead/Dummy", Title: "Dummy", Artist: "Portishead", DiscTotal: 1}
		if err := catalog.AddAlbum(ctx, tx, a, 1); err != nil {
			return err
		}
		return catalog.AddTrack(ctx, tx, a, catalog.Track{ID: id.New(), RelPath: "Portishead/Dummy/01 Mysterons.flac",
			Disc: 1, Track: 1, Title: "Mysterons", Artist: "Portishead", AudioKey: audio,
			FileHash: bytes.Repeat([]byte{0x6b}, 32), Size: 1, SampleRate: 44100, BitsPerSample: 16, Channels: 2, Samples: 1})
	})
	if err != nil {
		t.Fatalf("plant a Library track: %v", err)
	}
}

// TestAdmitTracksInterrupted stops a separate-tracks admission after
// its plan committed and before the held track's file left the build,
// then resumes it with a fresh Intake and with the same Intake's next
// sweep. Fixture state: an upload of the first track alone, admitted,
// and an upload of all three, accepted while the first was out of
// accepted, planned with the first track marked held, and its file
// written back into the build as a stop before the removal leaves it.
//
// Mutation: recovery's check of the build passes a file the plan never
// recorded.
func TestAdmitTracksInterrupted(t *testing.T) {
	titles := []string{"Mysterons", "Sour Times", "Strangers"}
	for _, resume := range []string{"restarted", "next sweep"} {
		t.Run(resume, func(t *testing.T) {
			f := newAdmitFixture(t)
			m := member(t, f.h)
			data := [][]byte{cdTrack(31, 1).encode(t), cdTrack(32, 2).encode(t), cdTrack(33, 3).encode(t)}
			first := f.acceptedTracks(t, m, titles[:1], data[0])
			var second createdSubmission
			f.hold(t, first.id, func() { second = f.acceptedTracks(t, m, titles, data...) })
			lib, p := f.planned(t, first.id)
			if err := f.in.admitPlanned(deadline(t), lib, p); err != nil {
				t.Fatalf("admit the first upload: %v", err)
			}

			f.planned(t, second.id)
			if got := openEntries(t, f); got != 1 {
				t.Fatalf("%d journal entries open after the plan, want 1", got)
			}
			if f.exists(t, buildDir(second.id)+"/01 Mysterons.flac") {
				t.Fatal("the plan left the held track's file in the build")
			}
			f.write(t, buildDir(second.id)+"/01 Mysterons.flac", data[0])

			if resume == "restarted" {
				f.restartAdmit(t)
				if err := f.in.startup(deadline(t)); err != nil {
					t.Fatalf("startup: %v", err)
				}
			} else {
				f.in.sweep(deadline(t))
			}
			f.admitAll(t)

			// The rebuild leaves the held track out, so the kept tracks
			// take the upload's first two numbers.
			checkOneTrackAlbums(t, f, second.id, []string{"Sour Times", "Strangers"}, []string{"02.flac", "03.flac"},
				[]string{"01 Sour Times.flac", "02 Strangers.flac"})
			if v := verdictOf(t, f, second.id, "01.flac"); v != "already_in_library" {
				t.Errorf("the held track's verdict = %q, want already_in_library", v)
			}
			if got := openEntries(t, f); got != 0 {
				t.Errorf("%d journal entries open, want 0", got)
			}
			checkGone(t, f, second)
			assertStatesMatchEvents(t, f.h)
		})
	}
}

// TestHeldMarkClears is #357: a track marked held against an accepted
// upload loses the mark when that upload ends without being admitted, and
// goes into the library with its own upload. Fixture state, in every
// case: holder, an accepted upload of one track, and waiting, an accepted
// upload of that track and a new one, whose first track the gate marked
// already_in_library against holder.
//
// Mutation: a push-back clears the mark.
// Mutation: the mark clears while another upload holds the audio.
func TestHeldMarkClears(t *testing.T) {
	const held = "already_in_library"
	titles := []string{"Mysterons", "Sour Times"}
	one, two := cdTrack(31, 1).encode(t), cdTrack(32, 2).encode(t)

	type fixture struct {
		*admitFixture
		m               identity.UserID
		holder, waiting createdSubmission
	}
	setup := func(t *testing.T) *fixture {
		t.Helper()
		f := &fixture{admitFixture: newAdmitFixture(t)}
		f.m = member(t, f.h)
		f.holder = f.acceptedTracks(t, f.m, titles[:1], one)
		f.waiting = f.acceptedTracks(t, f.m, titles, one, two)
		if v := verdictOf(t, f.admitFixture, f.waiting.id, "01.flac"); v != held {
			t.Fatalf("the twin track's verdict = %q, want %s from the gate", v, held)
		}
		return f
	}
	end := func(t *testing.T, f *fixture, sub id.ID, to state) {
		t.Helper()
		if err := f.s.update(deadline(t), func(ctx context.Context, tx *store.Tx, at int64) error {
			return move(ctx, tx, sub, at, to, "", stateAccepted)
		}); err != nil {
			t.Fatalf("move to %s: %v", to, err)
		}
	}
	check := func(t *testing.T, f *fixture, sub id.ID, want string) {
		t.Helper()
		if v := verdictOf(t, f.admitFixture, sub, "01.flac"); v != want {
			t.Errorf("the twin track's verdict = %q, want %q", v, want)
		}
	}

	// The holder's staged file changes after its check, so the admitter
	// itself rejects it, then takes the waiting upload in the same pass.
	t.Run("the admitter rejects the holder", func(t *testing.T) {
		f := setup(t)
		// A sweep before the rejection leaves the held track's bytes.
		if _, err := f.in.clean(deadline(t), time.Hour); err != nil {
			t.Fatal(err)
		}
		f.write(t, tusOf(f.holder.files[0].id), flipped(one))

		if n := f.admitAll(t); n != 2 {
			t.Fatalf("admitter took %d submissions, want 2", n)
		}

		if kind, reason := lastEvent(t, f.h, f.holder.id); kind != "rejected" || reason != "could_not_check" {
			t.Fatalf("holder's last event = %s %q, want rejected could_not_check", kind, reason)
		}
		check(t, f, f.waiting.id, "")
		checkOneTrackAlbums(t, f.admitFixture, f.waiting.id, titles, []string{"01.flac", "02.flac"},
			[]string{"01 Mysterons.flac", "02 Sour Times.flac"})
		checkGone(t, f.admitFixture, f.waiting)
		assertStatesMatchEvents(t, f.h)
	})

	// An archive's held member stays extracted while its upload waits.
	t.Run("the waiting upload is an archive", func(t *testing.T) {
		f := setup(t)
		end(t, f, f.waiting.id, stateRejected)
		archive := zipOfMembers(t, zipMember{"01.flac", one}, zipMember{"02.flac", two})
		zip := f.checkingWith(t, f.m, zipped(gate.UnitTrack, archive), archive)
		f.in.check(deadline(t), zip.id)
		check(t, f, zip.id, held)
		if _, err := f.in.clean(deadline(t), time.Hour); err != nil {
			t.Fatal(err)
		}
		end(t, f, f.holder.id, stateRejected)
		check(t, f, zip.id, "")
		if n := f.admitAll(t); n != 1 {
			t.Fatalf("admitter took %d submissions, want 1", n)
		}
		if got := oneTrackAlbums(t, f.admitFixture, zip.id); len(got) != 2 {
			t.Errorf("%d album rows, want the cleared track's and the new one's", len(got))
		}
	})

	for _, tt := range []struct {
		to   state
		want string
	}{
		{stateRejected, ""},
		{stateExpired, ""},
		{statePushedBack, held},
		{stateMatching, held},
		{stateMatchUnavailable, held},
	} {
		t.Run("the holder moves to "+string(tt.to), func(t *testing.T) {
			f := setup(t)
			end(t, f, f.holder.id, tt.to)
			check(t, f, f.waiting.id, tt.want)
		})
	}

	// A second upload carries the audio with no mark, checked while the
	// first was out of accepted.
	t.Run("a second holder remains", func(t *testing.T) {
		f := setup(t)
		var other createdSubmission
		f.hold(t, f.holder.id, func() { other = f.acceptedTracks(t, f.m, titles[:1], one) })
		check(t, f, other.id, "")
		end(t, f, f.holder.id, stateRejected)
		check(t, f, f.waiting.id, held)
		end(t, f, other.id, stateRejected)
		check(t, f, f.waiting.id, "")
	})

	// Two uploads wait on one holder: the first to be accepted takes the
	// track, and the second is then held against it.
	t.Run("two uploads wait", func(t *testing.T) {
		f := setup(t)
		later := f.acceptedTracks(t, f.m, []string{"Mysterons", "Strangers"}, one, cdTrack(33, 3).encode(t))
		check(t, f, later.id, held)
		end(t, f, f.holder.id, stateRejected)
		check(t, f, f.waiting.id, "")
		check(t, f, later.id, held)
	})

	// The waiting upload went in without its twin, so the mark records
	// what became of that track, and the track's tags have no more use.
	t.Run("the waiting upload has ended", func(t *testing.T) {
		f := setup(t)
		tagged := func() string {
			var paths string
			if err := f.h.QueryRow(deadline(t), `SELECT coalesce(group_concat(CAST(rel_path AS TEXT)), '') FROM (
				SELECT rel_path FROM submission_files WHERE submission_id = ? AND original_tags IS NOT NULL ORDER BY rel_path)`,
				f.waiting.id).Scan(&paths); err != nil {
				t.Fatal(err)
			}
			return paths
		}
		if got := tagged(); got != "01.flac,02.flac" {
			t.Fatalf("files with tags while it waits = %q, want both", got)
		}
		end(t, f, f.waiting.id, stateAdmitted)
		if got := tagged(); got != "02.flac" {
			t.Errorf("files with tags once it ended = %q, want 02.flac alone", got)
		}
		end(t, f, f.holder.id, stateRejected)
		check(t, f, f.waiting.id, held)
	})

	// The waiting upload's plan is in the journal, and recovery reads it
	// back from the files with no mark.
	t.Run("the waiting upload is planned", func(t *testing.T) {
		f := setup(t)
		f.planned(t, f.waiting.id)
		end(t, f, f.holder.id, stateExpired)
		check(t, f, f.waiting.id, held)
		if _, _, err := f.in.finishOpen(deadline(t)); err != nil {
			t.Fatalf("finish the open plan: %v", err)
		}
		checkOneTrackAlbums(t, f.admitFixture, f.waiting.id, titles[1:], []string{"02.flac"}, []string{"01 Sour Times.flac"})
	})
}

package intake

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// seededFile is one submission_files row: its rel_path, role, and
// whether a verdict refused it.
type seededFile struct {
	rel     string
	role    role
	refused bool
}

// seedAccepted writes one album or track submission for uploader in
// state st, with an accepted event at acceptedAt when st is accepted,
// and files, returning the submission's id and its files' ids in order.
func seedAccepted(t *testing.T, h *store.Handle, uploader identity.UserID, collection id.ID, sub id.ID,
	unit, container string, st state, release string, acceptedAt int64, files ...seededFile) []id.ID {
	t.Helper()
	ids := make([]id.ID, len(files))
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		var mb any
		if release != "" {
			mb = release
		}
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
			declared_bytes, reserved_bytes, mb_release_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, 'own_recording', 1, 1, ?, 1, 1)`,
			sub, uploader, collection, unit, container, string(st), mb); err != nil {
			return err
		}
		if st == stateAccepted {
			if _, err := tx.Exec(ctx, `INSERT INTO submission_events (id, submission_id, seq, at, kind)
				VALUES (?, ?, 1, ?, 'accepted')`, id.New(), sub, acceptedAt); err != nil {
				return err
			}
		}
		for i, f := range files {
			ids[i] = id.New()
			var verdict any
			if f.refused {
				verdict = "bad_extension"
			}
			if _, err := tx.Exec(ctx, `INSERT INTO submission_files (id, submission_id, rel_path, size, role, verdict)
				VALUES (?, ?, ?, 1, ?, ?)`, ids[i], sub, []byte(f.rel), string(f.role), verdict); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed submission: %v", err)
	}
	return ids
}

// seedAcceptedCollection writes one group collection owned by owner.
func seedAcceptedCollection(t *testing.T, h *store.Handle, owner identity.UserID) id.ID {
	t.Helper()
	c := id.New()
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, 'Seeded', ?, ?, 'group', 'server')`, c, []byte("seeded-"+c.String()), owner)
		return err
	})
	if err != nil {
		t.Fatalf("seed collection: %v", err)
	}
	return c
}

func TestAcceptedAlbums(t *testing.T) {
	h := openTestStore(t)
	m := identity.UserID(insertUser(t, h, userSpec{createdAt: 1}))
	other := identity.UserID(insertUser(t, h, userSpec{createdAt: 2}))
	c := seedAcceptedCollection(t, h, m)
	staging := t.TempDir()
	const release = "b1a9c0e9-d987-4042-ae91-78d6a3267d69"

	// later has the smaller id and reached accepted second, so an order
	// by id would list it first.
	earlier := id.ID{0xf0}
	later := id.ID{0x10}
	earlierFiles := seedAccepted(t, h, m, c, earlier, "album", "files", stateAccepted, release, 100,
		seededFile{rel: "02.flac", role: roleAudio},
		seededFile{rel: "01.flac", role: roleAudio},
		seededFile{rel: "scans/cover.jpg", role: roleExtra},
		seededFile{rel: "00.flac", role: roleAudio, refused: true},
		seededFile{rel: "booklet.pdf", role: roleExtra},
	)
	seedAccepted(t, h, other, c, later, "album", "files", stateAccepted, release, 200,
		seededFile{rel: "01.flac", role: roleAudio})
	unlisted := id.ID{0x50}
	unlistedFiles := seedAccepted(t, h, m, c, unlisted, "album", "zip", stateAccepted, "", 150,
		seededFile{rel: "album.zip", role: roleArchive},
		seededFile{rel: "a/01.flac", role: roleAudio},
		seededFile{rel: "a/folder.png", role: roleExtra},
	)
	seedAccepted(t, h, m, c, id.ID{0x60}, "album", "files", statePushedBack, release, 0,
		seededFile{rel: "01.flac", role: roleAudio})
	seedAccepted(t, h, m, c, id.ID{0x70}, "track", "files", stateAccepted, "", 50,
		seededFile{rel: "01.flac", role: roleAudio})

	got, err := AcceptedAlbums(t.Context(), h, staging, func(id.ID, string) bool { return true })
	if err != nil {
		t.Fatalf("AcceptedAlbums() error = %v", err)
	}
	var subs []id.ID
	for _, a := range got {
		subs = append(subs, a.Submission)
	}
	if want := []id.ID{earlier, unlisted, later}; !slices.Equal(subs, want) {
		t.Fatalf("AcceptedAlbums() submissions = %v, want %v: accepted albums only, in accepted order", subs, want)
	}

	first := got[0]
	if first.Uploader != m || first.ReleaseID != release {
		t.Errorf("first album = uploader %v release %q, want %v and %q", first.Uploader, first.ReleaseID, m, release)
	}
	if want := filepath.Join(staging, "tus", earlierFiles[1].String()); first.Audio != want {
		t.Errorf("first album's audio = %q, want 01.flac's staged path %q", first.Audio, want)
	}
	wantExtras := []StagedFile{
		{Name: "booklet.pdf", Path: filepath.Join(staging, "tus", earlierFiles[4].String())},
		{Name: "scans/cover.jpg", Path: filepath.Join(staging, "tus", earlierFiles[2].String())},
	}
	if !slices.Equal(first.Extras, wantExtras) {
		t.Errorf("first album's extras = %v, want %v", first.Extras, wantExtras)
	}

	zip := got[1]
	if zip.ReleaseID != "" {
		t.Errorf("unlisted album's release = %q, want none", zip.ReleaseID)
	}
	xdir := filepath.Join(staging, "submissions", unlisted.String(), "x")
	if want := filepath.Join(xdir, unlistedFiles[1].String()); zip.Audio != want {
		t.Errorf("zip album's audio = %q, want %q", zip.Audio, want)
	}
	if want := []StagedFile{{Name: "a/folder.png", Path: filepath.Join(xdir, unlistedFiles[2].String())}}; !slices.Equal(zip.Extras, want) {
		t.Errorf("zip album's extras = %v, want %v", zip.Extras, want)
	}
	if got[2].Uploader != other {
		t.Errorf("later album's uploader = %v, want %v", got[2].Uploader, other)
	}

	// want sees each album and drops the ones it refuses before their
	// files are read.
	var asked []string
	got, err = AcceptedAlbums(t.Context(), h, staging, func(sub id.ID, rel string) bool {
		asked = append(asked, rel)
		return sub == unlisted
	})
	if err != nil {
		t.Fatalf("AcceptedAlbums() error = %v", err)
	}
	if len(got) != 1 || got[0].Submission != unlisted {
		t.Errorf("AcceptedAlbums() with a filter = %v, want only the unlisted album", got)
	}
	if want := []string{release, "", release}; !slices.Equal(asked, want) {
		t.Errorf("filter saw releases %q, want %q", asked, want)
	}
}

// TestAcceptedAlbumsCarryTheReleaseIds proves a matched album carries
// the barcode and Discogs release ids the probe stored in its
// match_candidate, which a picture source keys a cover on. Fixture
// states: stored credits, a candidate stored before credits were, one
// that doesn't decode, and an unlisted album.
func TestAcceptedAlbumsCarryTheReleaseIds(t *testing.T) {
	h := openTestStore(t)
	m := identity.UserID(insertUser(t, h, userSpec{createdAt: 1}))
	c := seedAcceptedCollection(t, h, m)
	const release = "76df3287-6cda-33eb-8e9a-044b5e15ffdd"
	withCredits, older, damaged, unlisted, edited := id.ID{0x01}, id.ID{0x02}, id.ID{0x03}, id.ID{0x04}, id.ID{0x05}
	seedAccepted(t, h, m, c, withCredits, "album", "files", stateAccepted, release, 10)
	seedAccepted(t, h, m, c, older, "album", "files", stateAccepted, release, 20)
	seedAccepted(t, h, m, c, damaged, "album", "files", stateAccepted, release, 30)
	seedAccepted(t, h, m, c, unlisted, "album", "files", stateAccepted, "", 40)
	seedAccepted(t, h, m, c, edited, "album", "files", stateAccepted, release, 50)
	for sub, candidate := range map[id.ID]string{
		withCredits: `{"release_id":"` + release + `","credits":{"barcode":"042282855329","artists":[],"discogs_ids":["581216","6654135"]}}`,
		older:       `{"release_id":"` + release + `"}`,
		damaged:     `{"release_id":`,
		edited:      `{"release_id":"` + release + `","credits":{"barcode":"0422/../x","artists":[],"discogs_ids":["581216","1?a=b",""]}}`,
	} {
		err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE submissions SET match_candidate = ? WHERE id = ?`, candidate, sub)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	got, err := AcceptedAlbums(t.Context(), h, t.TempDir(), func(id.ID, string) bool { return true })
	if err != nil {
		t.Fatalf("AcceptedAlbums() error = %v", err)
	}
	if len(got) != 5 {
		t.Fatalf("AcceptedAlbums() = %d albums, want 5", len(got))
	}
	if a := got[4]; a.Barcode != "" || !slices.Equal(a.DiscogsIDs, []string{"581216"}) {
		t.Errorf("album with an edited candidate = barcode %q, Discogs %q; want no barcode and 581216 alone", a.Barcode, a.DiscogsIDs)
	}
	got = got[:4]
	if a := got[0]; a.Barcode != "042282855329" || !slices.Equal(a.DiscogsIDs, []string{"581216", "6654135"}) {
		t.Errorf("album with credits = barcode %q, Discogs %q; want 042282855329 and 581216, 6654135", a.Barcode, a.DiscogsIDs)
	}
	for _, a := range got[1:] {
		if a.Barcode != "" || a.DiscogsIDs != nil {
			t.Errorf("album %s = barcode %q, Discogs %q; want neither", a.Submission, a.Barcode, a.DiscogsIDs)
		}
	}
}

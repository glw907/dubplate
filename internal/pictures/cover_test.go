package pictures

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"testing"

	"github.com/glw907/dubplate/internal/id"
)

// TestAdmissionCover reads what admission needs of an album's cover by
// its key. Fixture states: a matched submission whose release has no
// cover row, so its first walk has not ended; an unlisted submission
// whose walk kept none; a release whose row holds a kept picture, read
// through a second upload of that release; and an unlisted submission
// whose own row holds a kept picture, beside another unlisted album's
// row.
//
// Mutation: the reader keys a matched album by its submission.
// Mutation: a none row reads as a walk still running.
func TestAdmissionCover(t *testing.T) {
	f := newFillFixture(t)
	const release = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	unwalked, none, first, second, own, otherUnlisted := id.ID{0x11}, id.ID{0x12}, id.ID{0x13}, id.ID{0x14}, id.ID{0x15}, id.ID{0x16}
	f.album(t, unwalked, f.a, "accepted", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", 10)
	f.album(t, none, f.a, "accepted", "", 11)
	f.album(t, first, f.a, "admitted", release, 12)
	f.album(t, second, f.b, "accepted", release, 13)
	f.album(t, own, f.b, "accepted", "", 14)
	f.album(t, otherUnlisted, f.b, "accepted", "", 15)

	releaseHash := sha256.Sum256([]byte("the release's picture"))
	ownHash := sha256.Sum256([]byte("the unlisted album's picture"))
	otherHash := sha256.Sum256([]byte("another album's picture"))
	releasePic, ownPic, otherPic := id.New(), id.New(), id.New()
	for _, p := range []struct {
		id   id.ID
		hash [32]byte
	}{{releasePic, releaseHash}, {ownPic, ownHash}, {otherPic, otherHash}} {
		exec(t, f.h, `INSERT INTO pictures (id, hash, width, height, bytes, created_at) VALUES (?, ?, 1500, 1500, 1000, 1)`,
			p.id, p.hash[:])
	}
	exec(t, f.h, `INSERT INTO covers (id, unlisted_submission_id, submission_id, state, updated_at) VALUES (?, ?, ?, 'none', 1)`,
		id.New(), none, none)
	exec(t, f.h, `INSERT INTO covers (id, mb_release_id, submission_id, picture_id, state, source, updated_at)
		VALUES (?, ?, ?, ?, 'found', 'caa', 1)`, id.New(), release, first, releasePic)
	exec(t, f.h, `INSERT INTO covers (id, unlisted_submission_id, submission_id, picture_id, state, source, updated_at)
		VALUES (?, ?, ?, ?, 'found', 'files', 1)`, id.New(), own, own, ownPic)
	exec(t, f.h, `INSERT INTO covers (id, unlisted_submission_id, submission_id, picture_id, state, source, updated_at)
		VALUES (?, ?, ?, ?, 'found', 'files', 1)`, id.New(), otherUnlisted, otherUnlisted, otherPic)

	stored := func(hash [32]byte) string {
		name := hex.EncodeToString(hash[:])
		return filepath.Join(f.stateDir, "pictures", name[:2], name+".jpg")
	}
	tests := []struct {
		name    string
		sub     id.ID
		release string
		walked  bool
		path    string
		hash    []byte
	}{
		{name: "a walk still running", sub: unwalked, release: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"},
		{name: "a walk that kept none", sub: none, walked: true},
		{name: "a release's kept picture, from its second upload", sub: second, release: release, walked: true,
			path: stored(releaseHash), hash: releaseHash[:]},
		{name: "an unlisted album's kept picture", sub: own, walked: true, path: stored(ownHash), hash: ownHash[:]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := f.s.AdmissionCover(t.Context(), tt.sub, tt.release)
			if err != nil {
				t.Fatalf("AdmissionCover: %v", err)
			}
			if got.Walked != tt.walked || got.Path != tt.path || !bytes.Equal(got.Hash, tt.hash) {
				t.Errorf("AdmissionCover = {Walked: %v, Path: %q, Hash: %x}, want {Walked: %v, Path: %q, Hash: %x}",
					got.Walked, got.Path, got.Hash, tt.walked, tt.path, tt.hash)
			}
		})
	}
}

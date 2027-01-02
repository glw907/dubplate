package intake

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// kindsOf reads the kind facts of each album of sub, by title, as
// kind|other_kinds|compilation|disc_titles.
func kindsOf(t *testing.T, f *admitFixture, sub id.ID) []string {
	t.Helper()
	got, err := store.QueryAll(deadline(t), f.h, func(rows *sql.Rows) (string, error) {
		var s string
		return s, rows.Scan(&s)
	}, `SELECT kind || '|' || other_kinds || '|' || compilation || '|' || disc_titles
		FROM albums WHERE submission_id = ? ORDER BY title`, sub)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestAdmissionKeepsKindsAndDiscTitles: a matched album's row holds its
// release's kinds, its compilation flag, and a title for each titled
// disc. Fixture state: the two-disc Low Country Suite, accepted, whose
// stored match is then given the types and titles of each case.
//
// Mutation: drop-disc-titles, matchAlbum gathers no disc title.
func TestAdmissionKeepsKindsAndDiscTitles(t *testing.T) {
	for _, tc := range []struct {
		name  string
		types string
		comp  string
		// discs are the titles of discs 1 and 2.
		discs [2]string
		want  string
	}{
		{"a live compilation with two titled discs", `["album","compilation","live"]`, "true", [2]string{"The Matinee", "The Encore"},
			`live|["compilation","album"]|1|[{"disc":1,"title":"The Matinee"},{"disc":2,"title":"The Encore"}]`},
		{"one titled disc", `["ep"]`, "false", [2]string{"", "The Encore"}, `ep|[]|0|[{"disc":2,"title":"The Encore"}]`},
		{"no types and no titles", `[]`, "false", [2]string{}, `album|[]|0|[]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := loadMatchedCase(t, "media-baseline")
			f := newMatchedFixture(t, c.recordedCase)
			sub := f.accepted(t, c.items, matchedAlbumFiles(t, c.items, 300, nil), false)
			f.exec(t, `UPDATE submissions SET match_candidate = json_set(match_candidate,
				'$.release.albumtypes', json(?), '$.release.comp', json(?),
				'$.release.tracks[0].disctitle', ?, '$.release.tracks[1].disctitle', ?, '$.release.tracks[2].disctitle', ?,
				'$.release.tracks[3].disctitle', ?, '$.release.tracks[4].disctitle', ?, '$.release.tracks[5].disctitle', ?)
				WHERE id = ?`, tc.types, tc.comp, tc.discs[0], tc.discs[0], tc.discs[0], tc.discs[1], tc.discs[1], tc.discs[1], sub)

			if n := f.admitAll(t); n != 1 {
				t.Fatalf("admitter took %d submissions, want 1", n)
			}
			if got := kindsOf(t, f.admitFixture, sub); !slices.Equal(got, []string{tc.want}) {
				t.Errorf("the album's kinds = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestRepairCarriesKinds: an album given another release takes that
// release's kinds, flag, and disc titles in place of its own. Fixture
// state: Mara's two-track album, admitted as a demo with a titled disc,
// and Super Ape as a live compilation on one titled disc.
func TestRepairCarriesKinds(t *testing.T) {
	m := newMoving(t)
	release := strings.NewReplacer(
		`"position": 1, "title": "", "track-count"`, `"position": 1, "title": "The Matinee", "track-count"`,
		`"id": "rg-1"`, `"id": "rg-1", "primary-type": "Album", "secondary-types": ["Compilation", "Live"]`,
		`"artist": {"id": "artist-1"`, `"artist": {"id": "`+musicbrainz.VariousArtistsID+`"`,
	).Replace(datedRelease(superApe, superApeArtist, "Super Ape", 372, "Zion's Blood", "Croaking Lizard"))
	m.serveFrom(t, newMBFake(t, &mbFake{releases: map[string]string{superApe: release}}))
	sub, album := m.album(t, 1, dummyRelease)
	m.exec(t, `UPDATE albums SET kind = 'demo', other_kinds = '["ep"]', disc_titles = '[{"disc":1,"title":"Side One"}]' WHERE id = ?`, album)

	m.mustChange(t, album)
	m.pass(t)

	assertRepairState(t, m, album, "release done")
	want := []string{`live|["compilation","album"]|1|[{"disc":1,"title":"The Matinee"}]`}
	if got := kindsOf(t, m.admitFixture, sub); !slices.Equal(got, want) {
		t.Errorf("the repaired album's kinds = %q, want %q", got, want)
	}
}

// TestOneTrackAlbumIsASong: each album of a separate-tracks upload is a
// song with no other kind, and an album of more tracks is not. Fixture
// state: an upload of two separate tracks, and the two-disc Low Country
// Suite, whose release is an album.
//
// Mutation: song-as-single, an album of one track is written as a single.
func TestOneTrackAlbumIsASong(t *testing.T) {
	c := loadMatchedCase(t, "media-baseline")
	f := newMatchedFixture(t, c.recordedCase)
	whole := f.accepted(t, c.items, matchedAlbumFiles(t, c.items, 300, nil), false)
	tracks := f.acceptedTracks(t, member(t, f.h), []string{"Mysterons", "Sour Times"}, cdTrack(31, 1).encode(t), cdTrack(32, 2).encode(t))
	if n := f.admitAll(t); n != 2 {
		t.Fatalf("admitter took %d submissions, want 2", n)
	}

	if got, want := kindsOf(t, f.admitFixture, tracks.id), []string{"song|[]|0|[]", "song|[]|0|[]"}; !slices.Equal(got, want) {
		t.Errorf("the separate tracks' kinds = %q, want %q", got, want)
	}
	if got, want := kindsOf(t, f.admitFixture, whole), []string{"album|[]|0|[]"}; !slices.Equal(got, want) {
		t.Errorf("the whole album's kinds = %q, want %q", got, want)
	}
}

// TestDiscTitlesAreBounded: a release keeps the titles of its first 500
// discs, and none for a disc numbered below 1. Fixture state: 503
// titled discs, numbered from -1 to 501.
func TestDiscTitlesAreBounded(t *testing.T) {
	var tracks []musicbrainz.AppliedTrack
	for disc := -1; disc <= 501; disc++ {
		tracks = append(tracks, musicbrainz.AppliedTrack{Disc: disc, DiscTitle: "A Side"})
	}

	got := discTitles(tracks)
	if len(got) != 500 {
		t.Fatalf("discTitles keeps %d titles, want 500", len(got))
	}
	if first, last := got[0].Disc, got[499].Disc; first != 1 || last != 500 {
		t.Errorf("discTitles keeps discs %d to %d, want 1 to 500", first, last)
	}
}

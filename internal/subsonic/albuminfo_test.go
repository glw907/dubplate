package subsonic

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/id"
)

// albumInfoAnswer is a getAlbumInfo or getAlbumInfo2 answer in JSON.
type albumInfoAnswer struct {
	Response struct {
		Status    string `json:"status"`
		AlbumInfo *struct {
			Notes         *string `json:"notes"`
			MusicBrainzID *string `json:"musicBrainzId"`
			LastFmURL     *string `json:"lastFmUrl"`
		} `json:"albumInfo"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	} `json:"subsonic-response"`
}

// albumNotes reads username's albumInfo for album from method and
// returns its notes and musicBrainzId, "-" standing for a field the
// answer leaves out. It fails the test on any answer but ok.
func (ms *memberState) albumNotes(t *testing.T, username, method string, album id.ID) (notes, mbid string) {
	t.Helper()
	body := ms.as(username, method+"?f=json&id="+album.String())
	var a albumInfoAnswer
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	if a.Response.Status != "ok" || a.Response.AlbumInfo == nil {
		t.Fatalf("%s for %s = %s, want an ok albumInfo", method, username, body)
	}
	info := a.Response.AlbumInfo
	if info.LastFmURL != nil {
		t.Errorf("%s answered a lastFmUrl: %s", method, body)
	}
	notes, mbid = "-", "-"
	if info.Notes != nil {
		notes = *info.Notes
	}
	if info.MusicBrainzID != nil {
		mbid = *info.MusicBrainzID
	}
	return notes, mbid
}

// TestAlbumInfo proves getAlbumInfo and getAlbumInfo2 answer an album's
// note followed by the line naming who added it and from what, under
// the caller's viewer. Fixture state: populated, the member-state
// library; other, shown as Ana Rivera, added Blue Train from vinyl and
// wrote its note, member, shown as Rob Ng, added the Demo Tape from a CD
// with no note, and other's Secret Sessions came in by a folder admit.
// The last case tombstones other, so it runs last.
//
// Mutations: the album's viewer dropped from the adder read; the
// tombstone filter dropped from the note read.
func TestAlbumInfo(t *testing.T) {
	ms := openMemberState(t)
	f := &playlistFixture{memberState: ms}
	f.exec(t, `UPDATE users SET display_name = 'Ana Rivera' WHERE username = 'other'`)
	f.exec(t, `UPDATE users SET display_name = 'Rob Ng' WHERE username = 'member'`)
	f.exec(t, `UPDATE albums SET source = 'vinyl' WHERE id = ?`, ms.blueTrain)
	f.exec(t, `UPDATE albums SET source = 'cd' WHERE id = ?`, ms.demoTape)
	f.exec(t, `UPDATE albums SET source = 'folder_admit' WHERE id = ?`, ms.secret)
	f.exec(t, `INSERT INTO album_notes (album_id, user_id, body, updated_at) VALUES (?, ?, ?, 1)`,
		ms.blueTrain, ms.other, "Pressed in Hackensack.\nA first press.")

	tests := []struct {
		name, user string
		album      func() id.ID
		notes      string
		mbid       string
	}{
		{"a noted vinyl album", "member", func() id.ID { return ms.blueTrain },
			"Pressed in Hackensack.\nA first press.\n\nFrom Ana Rivera’s vinyl.", blueTrainMBID},
		{"the adder reads their own note", "other", func() id.ID { return ms.blueTrain },
			"Pressed in Hackensack.\nA first press.\n\nFrom Ana Rivera’s vinyl.", blueTrainMBID},
		{"an unnoted cd album", "member", func() id.ID { return ms.demoTape }, "From Rob Ng’s CD.", "-"},
		{"a folder admit", "other", func() id.ID { return ms.secret }, "Added by Ana Rivera.", "-"},
	}
	for _, tt := range tests {
		for _, method := range []string{"getAlbumInfo2", "getAlbumInfo"} {
			t.Run(tt.name+", "+method, func(t *testing.T) {
				notes, mbid := ms.albumNotes(t, tt.user, method, tt.album())
				if notes != tt.notes || mbid != tt.mbid {
					t.Errorf("notes, musicBrainzId = %q, %q, want %q, %q", notes, mbid, tt.notes, tt.mbid)
				}
			})
		}
	}

	t.Run("each source's line", func(t *testing.T) {
		for _, tt := range []struct{ source, line string }{
			{"cd", "From Rob Ng’s CD."},
			{"vinyl", "From Rob Ng’s vinyl."},
			{"bought", "From Rob Ng’s download."},
			{"own_recording", "Rob Ng’s own recording."},
			{"folder_admit", "Added by Rob Ng."},
			{"other", "Added by Rob Ng."},
		} {
			f.exec(t, `UPDATE albums SET source = ? WHERE id = ?`, tt.source, ms.demoTape)
			if notes, _ := ms.albumNotes(t, "member", "getAlbumInfo2", ms.demoTape); notes != tt.line {
				t.Errorf("source %s: notes = %q, want %q", tt.source, notes, tt.line)
			}
		}
	})

	t.Run("the XML answer", func(t *testing.T) {
		got := ms.as("member", "getAlbumInfo2?id="+ms.blueTrain.String())
		want := `<albumInfo><notes>Pressed in Hackensack.&#xA;A first press.&#xA;&#xA;From Ana Rivera’s vinyl.</notes>` +
			`<musicBrainzId>` + blueTrainMBID + `</musicBrainzId></albumInfo>`
		if !strings.Contains(got, want) {
			t.Errorf("getAlbumInfo2 XML = %s, want it to hold %s", got, want)
		}
	})

	t.Run("an album the member cannot see is not found", func(t *testing.T) {
		for _, method := range []string{"getAlbumInfo2", "getAlbumInfo"} {
			for _, tt := range []struct {
				user string
				id   string
			}{
				{"member", ms.secret.String()},
				{"other", ms.demoTape.String()},
				{"member", id.New().String()},
				{"member", ms.blueOne.String()},
				{"member", "al-1"},
			} {
				wantError(t, ms.as(tt.user, method+"?f=json&id="+tt.id), 70, "The requested data was not found.")
			}
			wantError(t, ms.as("member", method+"?f=json"), 10, "Required parameter is missing: id.")
		}
	})

	t.Run("a removed writer's note is absent and the line stays", func(t *testing.T) {
		f.exec(t, `UPDATE users SET tombstoned_at = 1 WHERE username = 'other'`)
		for _, method := range []string{"getAlbumInfo2", "getAlbumInfo"} {
			notes, mbid := ms.albumNotes(t, "member", method, ms.blueTrain)
			if notes != "From Ana Rivera’s vinyl." || mbid != blueTrainMBID {
				t.Errorf("%s: notes, musicBrainzId = %q, %q, want the line alone", method, notes, mbid)
			}
		}
		// A note another member wrote on an album a removed member added
		// shows: the rule hides the writer's words, never the album's.
		f.exec(t, `UPDATE album_notes SET user_id = ? WHERE album_id = ?`, ms.member, ms.blueTrain)
		if notes, _ := ms.albumNotes(t, "member", "getAlbumInfo2", ms.blueTrain); notes !=
			"Pressed in Hackensack.\nA first press.\n\nFrom Ana Rivera’s vinyl." {
			t.Errorf("notes = %q, want the live writer's note and the removed adder's line", notes)
		}
	})
}

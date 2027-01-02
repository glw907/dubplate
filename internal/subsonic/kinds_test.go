package subsonic

import (
	"context"
	"testing"

	"github.com/glw907/dubplate/internal/store"
)

// TestAlbumKindsReachApps proves an album's stored kinds go out as
// MusicBrainz's release types, the main one first, beside its compilation
// flag and disc titles. Fixture state: member's private shelf, whose one
// album, Demo Tape, takes each row's columns in turn.
//
// Mutations: stored-spelling, dj_mix sent as it is stored; song-as-song,
// a song sent as song; main-last, the main kind sent after the others.
func TestAlbumKindsReachApps(t *testing.T) {
	l := openLibrary(t)
	s := l.server()
	ids := []string{"{demo}", l.demoTape.String(), "{owls}", l.nightOwls.String()}

	tests := []struct {
		name string
		// kind, others, compilation, and discs are the stored columns.
		kind, others string
		compilation  int
		discs        string
		// flag is isCompilation in both formats, and the rest are the
		// release types and disc titles in each.
		flag, jsonTypes, jsonDiscs, xmlTypes, xmlDiscs string
	}{
		{"a live compilation by one artist", "live", `["compilation","album"]`, 0, `[]`,
			`false`, `["live","compilation","album"]`, `[]`,
			`<releaseTypes>live</releaseTypes><releaseTypes>compilation</releaseTypes><releaseTypes>album</releaseTypes>`, ``},
		{"a DJ mix", "dj_mix", `[]`, 0, `[]`,
			`false`, `["dj-mix"]`, `[]`,
			`<releaseTypes>dj-mix</releaseTypes>`, ``},
		{"a mixtape", "mixtape", `[]`, 0, `[]`,
			`false`, `["mixtape/street"]`, `[]`,
			`<releaseTypes>mixtape/street</releaseTypes>`, ``},
		{"remixes", "remixes", `[]`, 0, `[]`,
			`false`, `["remix"]`, `[]`,
			`<releaseTypes>remix</releaseTypes>`, ``},
		{"spoken word", "spoken_word", `[]`, 0, `[]`,
			`false`, `["spokenword"]`, `[]`,
			`<releaseTypes>spokenword</releaseTypes>`, ``},
		{"a song", "song", `[]`, 0, `[]`,
			`false`, `["single"]`, `[]`,
			`<releaseTypes>single</releaseTypes>`, ``},
		{"kinds stored under another name, not main", "soundtrack", `["dj_mix","mixtape","demo","spoken_word","remixes","ep"]`, 0, `[]`,
			`false`, `["soundtrack","dj-mix","mixtape/street","demo","spokenword","remix","ep"]`, `[]`,
			`<releaseTypes>soundtrack</releaseTypes><releaseTypes>dj-mix</releaseTypes><releaseTypes>mixtape/street</releaseTypes>` +
				`<releaseTypes>demo</releaseTypes><releaseTypes>spokenword</releaseTypes><releaseTypes>remix</releaseTypes>` +
				`<releaseTypes>ep</releaseTypes>`, ``},
		{"credited to Various Artists", "album", `[]`, 1, `[]`,
			`true`, `["album"]`, `[]`,
			`<releaseTypes>album</releaseTypes>`, ``},
		{"a titled second disc", "album", `[]`, 0, `[{"disc":2,"title":"Live"}]`,
			`false`, `["album"]`, `[{"disc":2,"title":"Live"}]`,
			`<releaseTypes>album</releaseTypes>`, `<discTitles disc="2" title="Live"></discTitles>`},
	}
	for _, tt := range tests {
		err := l.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE albums SET kind = ?, other_kinds = ?, compilation = ?, disc_titles = ? WHERE id = ?`,
				tt.kind, tt.others, tt.compilation, tt.discs, l.demoTape)
			return err
		})
		if err != nil {
			t.Fatalf("store the kinds of %s: %v", tt.name, err)
		}
		runBrowse(t, s, []browseCase{{
			name:  tt.name,
			query: "getAlbumList2?type=newest&musicFolderId=2",
			json: r(`"albumList2":{"album":[{"id":"{demo}","name":"Demo Tape","artist":"Night Owls","artistId":"{owls}","coverArt":"{demo}",`+
				`"songCount":1,"duration":61,"created":"2023-11-14T22:15:00Z","version":"","genres":[],"musicBrainzId":"",`+
				`"discTitles":`+tt.jsonDiscs+`,"originalReleaseDate":{},"releaseDate":{},"releaseTypes":`+tt.jsonTypes+
				`,"isCompilation":`+tt.flag+`,"recordLabels":[],"moods":[],`+
				`"artists":[{"id":"{owls}","name":"Night Owls"}],"displayArtist":"Night Owls","explicitStatus":""}]}`, ids...),
			xml: r(`<albumList2><album id="{demo}" name="Demo Tape" artist="Night Owls" artistId="{owls}" coverArt="{demo}" songCount="1" `+
				`duration="61" created="2023-11-14T22:15:00Z" isCompilation="`+tt.flag+`" displayArtist="Night Owls">`+
				tt.xmlDiscs+tt.xmlTypes+`<artists id="{owls}" name="Night Owls"></artists></album></albumList2>`, ids...),
		}})
	}
}

package subsonic

import (
	"context"
	"testing"

	"github.com/glw907/dubplate/internal/store"
)

// TestAlbumDates proves an album's stored date goes out as its original
// release date, each part only when the library holds it and none
// without a year, and that no pressing's date is claimed. Fixture state: member's private shelf,
// whose one album, Demo Tape, takes each row's date in turn.
//
// Mutation: still-release-date, the year sent as releaseDate.
func TestAlbumDates(t *testing.T) {
	l := openLibrary(t)
	s := l.server()
	ids := []string{"{demo}", l.demoTape.String(), "{owls}", l.nightOwls.String()}

	tests := []struct {
		name string
		// year, month, and day are the stored date, nil for NULL.
		year, month, day any
		// jsonYear and xmlYear are the album's year member, and jsonDate
		// and xmlDate its original release date.
		jsonYear, jsonDate, xmlYear, xmlDate string
	}{
		{"a full date", 1973, 3, 1,
			`"year":1973,`, `{"year":1973,"month":3,"day":1}`,
			` year="1973"`, `<originalReleaseDate year="1973" month="3" day="1"></originalReleaseDate>`},
		{"a year and a month", 1973, 3, nil,
			`"year":1973,`, `{"year":1973,"month":3}`,
			` year="1973"`, `<originalReleaseDate year="1973" month="3"></originalReleaseDate>`},
		{"a year alone", 1973, nil, nil,
			`"year":1973,`, `{"year":1973}`,
			` year="1973"`, `<originalReleaseDate year="1973"></originalReleaseDate>`},
		{"no year", nil, nil, nil, "", `{}`, "", ""},
		{"a month and a day with no year", nil, 5, 12, "", `{}`, "", ""},
	}
	for _, tt := range tests {
		err := l.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE albums SET year = ?, month = ?, day = ? WHERE id = ?`, tt.year, tt.month, tt.day, l.demoTape)
			return err
		})
		if err != nil {
			t.Fatalf("date the album for %s: %v", tt.name, err)
		}
		runBrowse(t, s, []browseCase{{
			name:  tt.name,
			query: "getAlbumList2?type=newest&musicFolderId=2",
			json: r(`"albumList2":{"album":[{"id":"{demo}","name":"Demo Tape","artist":"Night Owls","artistId":"{owls}","coverArt":"{demo}",`+
				`"songCount":1,"duration":61,"created":"2023-11-14T22:15:00Z",`+tt.jsonYear+`"version":"","genres":[],"musicBrainzId":"",`+
				`"discTitles":[],"originalReleaseDate":`+tt.jsonDate+`,"releaseDate":{},"releaseTypes":["album"],"isCompilation":false,"recordLabels":[],"moods":[],`+
				`"artists":[{"id":"{owls}","name":"Night Owls"}],"displayArtist":"Night Owls","explicitStatus":""}]}`, ids...),
			xml: r(`<albumList2><album id="{demo}" name="Demo Tape" artist="Night Owls" artistId="{owls}" coverArt="{demo}" songCount="1" `+
				`duration="61" created="2023-11-14T22:15:00Z"`+tt.xmlYear+` isCompilation="false" displayArtist="Night Owls">`+tt.xmlDate+
				`<releaseTypes>album</releaseTypes><artists id="{owls}" name="Night Owls"></artists></album></albumList2>`, ids...),
		}})
	}
}

package subsonic

import (
	"net/http"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/id"
)

// browseCase is one request and the literal payload it answers: json
// is the payload member after the envelope's fixed part, and xml, when
// set, the payload element.
type browseCase struct {
	name, query, json, xml string
}

func runBrowse(t *testing.T, s *Server, tests []browseCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := "/dubplate/rest/" + tt.query + "&f=json&" + signedIn
			open := jsonOpen
			if strings.HasPrefix(tt.json, `"error"`) {
				open = strings.Replace(jsonOpen, `"status":"ok"`, `"status":"failed"`, 1)
			}
			want := open + "," + tt.json + "}}"
			if got := serve(s, http.MethodGet, target).Body.String(); got != want {
				t.Errorf("GET %s\n got %s\nwant %s", target, got, want)
			}
			if tt.xml == "" {
				return
			}
			target = "/dubplate/rest/" + tt.query + "&" + signedIn
			if got := serve(s, http.MethodGet, target).Body.String(); got != xmlOpen+tt.xml+xmlClose {
				t.Errorf("GET %s\n got %s\nwant %s", target, got, xmlOpen+tt.xml+xmlClose)
			}
		})
	}
}

// r substitutes each {name} in s from the pairs, so an expected body
// names an id the fixture minted.
func r(s string, pairs ...string) string {
	return strings.NewReplacer(pairs...).Replace(s)
}

// TestBrowse proves the library browses, against literal bodies, over
// the fixture's two collections member sees: the group Library and
// member's own private shelf. Fixture state: populated, with a third
// collection, other's private shelf, that no answer may count.
func TestBrowse(t *testing.T) {
	l := openLibrary(t)
	s := l.server()
	ids := []string{
		"{coltrane}", l.coltrane.String(), "{owls}", l.nightOwls.String(),
		"{blue}", l.blueTrain.String(), "{demo}", l.demoTape.String(),
		"{blue1}", l.blueOne.String(), "{blue2}", l.blueTwo.String(), "{demo1}", l.demoOne.String(),
		"{chambers}", l.chambers.String(),
	}
	coltraneJSON := r(`"id":"{coltrane}","name":"John Coltrane","coverArt":"{coltrane}","albumCount":1,"musicBrainzId":"`+coltraneMBID+`","sortName":"Coltrane, John"`, ids...)
	owlsJSON := r(`"id":"{owls}","name":"Night Owls","coverArt":"{owls}","albumCount":1,"musicBrainzId":"","sortName":"Night Owls"`, ids...)
	blueJSON := r(`"id":"{blue}","name":"Blue Train","artist":"John Coltrane","artistId":"{coltrane}","coverArt":"{blue}",`+
		`"songCount":2,"duration":500,"created":"2023-11-14T22:13:20Z","year":1957,"genre":"Jazz","version":"",`+
		`"genres":[{"name":"Jazz"}],"musicBrainzId":"`+blueTrainMBID+`","discTitles":[],"originalReleaseDate":{"year":1957},`+
		`"releaseDate":{},"releaseTypes":["album"],"isCompilation":false,"recordLabels":[],"moods":[],`+
		`"artists":[{"id":"{coltrane}","name":"John Coltrane"}],"displayArtist":"John Coltrane","explicitStatus":""`, ids...)
	demoJSON := r(`"id":"{demo}","name":"Demo Tape","artist":"Night Owls","artistId":"{owls}","coverArt":"{demo}",`+
		`"songCount":1,"duration":61,"created":"2023-11-14T22:15:00Z","version":"","genres":[],"musicBrainzId":"",`+
		`"discTitles":[],"originalReleaseDate":{},"releaseDate":{},"releaseTypes":["album"],"isCompilation":false,"recordLabels":[],"moods":[],`+
		`"artists":[{"id":"{owls}","name":"Night Owls"}],"displayArtist":"Night Owls","explicitStatus":""`, ids...)
	// emptyAdditions are a Child's additions the fixture holds nothing for.
	const emptyAdditions = `"bpm":0,"comment":"","isrc":[],`
	const emptyCredits = `"contributors":[],"displayComposer":"","explicitStatus":"","groupings":[],"works":[],"movements":[]`
	blue1JSON := r(`{"id":"{blue1}","parent":"{blue}","isDir":false,"title":"Blue Train","album":"Blue Train","artist":"John Coltrane",`+
		`"track":1,"year":1957,"genre":"Jazz","coverArt":"{blue}","size":20000000,"contentType":"audio/flac","suffix":"flac","duration":300,"bitRate":533,`+
		`"bitDepth":16,"samplingRate":44100,"channelCount":2,"discNumber":1,"created":"2023-11-14T22:13:20Z",`+
		`"albumId":"{blue}","artistId":"{coltrane}","type":"music","mediaType":"song","musicBrainzId":"`+blueOneMBID+`",`+
		`"artists":[{"id":"{coltrane}","name":"John Coltrane"}],"albumArtists":[{"id":"{coltrane}","name":"John Coltrane"}],"displayAlbumArtist":"John Coltrane",`+emptyAdditions+
		`"genres":[{"name":"Jazz"}],"replayGain":{},"moods":[],"displayArtist":"John Coltrane",`+emptyCredits+`}`, ids...)
	blue2JSON := r(`{"id":"{blue2}","parent":"{blue}","isDir":false,"title":"Moment's Notice","album":"Blue Train","artist":"Paul Chambers",`+
		`"track":2,"year":1957,"genre":"Jazz","coverArt":"{blue}","size":10000000,"contentType":"audio/flac","suffix":"flac","duration":200,"bitRate":400,`+
		`"bitDepth":16,"samplingRate":44100,"channelCount":2,"discNumber":1,"created":"2023-11-14T22:13:20Z",`+
		`"albumId":"{blue}","artistId":"{chambers}","type":"music","mediaType":"song","musicBrainzId":"",`+
		`"artists":[{"id":"{chambers}","name":"Paul Chambers"}],"albumArtists":[{"id":"{coltrane}","name":"John Coltrane"}],"displayAlbumArtist":"John Coltrane",`+emptyAdditions+
		`"genres":[{"name":"Jazz"}],"replayGain":{},"moods":[],"displayArtist":"Paul Chambers",`+emptyCredits+`}`, ids...)
	demo1JSON := r(`{"id":"{demo1}","parent":"{demo}","isDir":false,"title":"Hoot","album":"Demo Tape","artist":"Night Owls",`+
		`"track":1,"coverArt":"{demo}","size":4410000,"contentType":"audio/flac","suffix":"flac","duration":61,"bitRate":578,`+
		`"bitDepth":24,"samplingRate":48000,"channelCount":1,"discNumber":1,"created":"2023-11-14T22:15:00Z",`+
		`"albumId":"{demo}","artistId":"{owls}","type":"music","mediaType":"song","musicBrainzId":"",`+
		`"artists":[{"id":"{owls}","name":"Night Owls"}],"albumArtists":[{"id":"{owls}","name":"Night Owls"}],"displayAlbumArtist":"Night Owls",`+emptyAdditions+
		`"genres":[],"replayGain":{},"moods":[],"displayArtist":"Night Owls",`+emptyCredits+`}`, ids...)
	scan := `"scanStatus":{"scanning":false,"count":3,"lastScan":"2023-11-14T22:15:00Z"}`
	scanXML := `<scanStatus scanning="false" count="3" lastScan="2023-11-14T22:15:00Z"></scanStatus>`

	runBrowse(t, s, []browseCase{
		{
			name:  "getMusicFolders",
			query: "getMusicFolders?v=1",
			json:  `"musicFolders":{"musicFolder":[{"id":1,"name":"Library"},{"id":2,"name":"Demo Tape shelf"}]}`,
			xml:   `<musicFolders><musicFolder id="1" name="Library"></musicFolder><musicFolder id="2" name="Demo Tape shelf"></musicFolder></musicFolders>`,
		},
		{
			name:  "getArtists",
			query: "getArtists?v=1",
			json:  `"artists":{"ignoredArticles":"","index":[{"name":"C","artist":[{` + coltraneJSON + `}]},{"name":"N","artist":[{` + owlsJSON + `}]}]}`,
			xml: r(`<artists ignoredArticles=""><index name="C"><artist id="{coltrane}" name="John Coltrane" coverArt="{coltrane}" albumCount="1" musicBrainzId="`+coltraneMBID+`" sortName="Coltrane, John"></artist></index>`+
				`<index name="N"><artist id="{owls}" name="Night Owls" coverArt="{owls}" albumCount="1" sortName="Night Owls"></artist></index></artists>`, ids...),
		},
		{
			name:  "getArtists in the private shelf",
			query: "getArtists?musicFolderId=2&v=1",
			json:  `"artists":{"ignoredArticles":"","index":[{"name":"N","artist":[{` + owlsJSON + `}]}]}`,
		},
		{
			name:  "getArtists in the Library",
			query: "getArtists?musicFolderId=1&v=1",
			json:  `"artists":{"ignoredArticles":"","index":[{"name":"C","artist":[{` + coltraneJSON + `}]}]}`,
		},
		{
			name:  "getArtist",
			query: "getArtist?id=" + l.coltrane.String(),
			json:  `"artist":{` + coltraneJSON + `,"album":[{` + blueJSON + `}]}`,
		},
		{
			name:  "getArtist, credited only on a track",
			query: "getArtist?id=" + l.chambers.String(),
			json: r(`"artist":{"id":"{chambers}","name":"Paul Chambers","coverArt":"{chambers}","albumCount":0,"musicBrainzId":"","sortName":"Chambers, Paul",`+
				`"album":[]}`, ids...),
			xml: r(`<artist id="{chambers}" name="Paul Chambers" coverArt="{chambers}" albumCount="0" sortName="Chambers, Paul"></artist>`, ids...),
		},
		{
			name:  "getAlbum",
			query: "getAlbum?id=" + l.blueTrain.String(),
			json:  `"album":{` + blueJSON + `,"song":[` + blue1JSON + `,` + blue2JSON + `]}`,
		},
		{
			name:  "getAlbum, unlisted",
			query: "getAlbum?id=" + l.demoTape.String(),
			json:  `"album":{` + demoJSON + `,"song":[` + demo1JSON + `]}`,
			xml: r(`<album id="{demo}" name="Demo Tape" artist="Night Owls" artistId="{owls}" coverArt="{demo}" songCount="1" duration="61" `+
				`created="2023-11-14T22:15:00Z" isCompilation="false" displayArtist="Night Owls"><releaseTypes>album</releaseTypes><artists id="{owls}" name="Night Owls"></artists>`+
				`<song id="{demo1}" parent="{demo}" isDir="false" title="Hoot" album="Demo Tape" artist="Night Owls" track="1" coverArt="{demo}" `+
				`size="4410000" contentType="audio/flac" suffix="flac" duration="61" bitRate="578" bitDepth="24" samplingRate="48000" channelCount="1" `+
				`discNumber="1" created="2023-11-14T22:15:00Z" albumId="{demo}" artistId="{owls}" type="music" mediaType="song" `+
				`displayAlbumArtist="Night Owls" displayArtist="Night Owls"><artists id="{owls}" name="Night Owls"></artists><albumArtists id="{owls}" name="Night Owls"></albumArtists></song></album>`, ids...),
		},
		{
			name:  "getSong",
			query: "getSong?id=" + l.blueOne.String(),
			json:  `"song":` + blue1JSON,
			xml: r(`<song id="{blue1}" parent="{blue}" isDir="false" title="Blue Train" album="Blue Train" artist="John Coltrane" track="1" year="1957" `+
				`genre="Jazz" coverArt="{blue}" size="20000000" contentType="audio/flac" suffix="flac" duration="300" bitRate="533" bitDepth="16" `+
				`samplingRate="44100" channelCount="2" discNumber="1" created="2023-11-14T22:13:20Z" albumId="{blue}" artistId="{coltrane}" `+
				`type="music" mediaType="song" musicBrainzId="`+blueOneMBID+`" displayAlbumArtist="John Coltrane" displayArtist="John Coltrane">`+
				`<artists id="{coltrane}" name="John Coltrane"></artists><albumArtists id="{coltrane}" name="John Coltrane"></albumArtists>`+
				`<genres name="Jazz"></genres></song>`, ids...),
		},
		{
			name:  "getSong, credited only on its album",
			query: "getSong?id=" + l.demoOne.String(),
			json:  `"song":` + demo1JSON,
		},
		{
			name:  "getGenres",
			query: "getGenres?v=1",
			json:  `"genres":{"genre":[{"value":"Jazz","songCount":2,"albumCount":1}]}`,
			xml:   `<genres><genre songCount="2" albumCount="1">Jazz</genre></genres>`,
		},
		{name: "getScanStatus", query: "getScanStatus?v=1", json: scan, xml: scanXML},
		{name: "startScan", query: "startScan?v=1", json: scan, xml: scanXML},
		{
			name:  "getIndexes",
			query: "getIndexes?v=1",
			json:  `"indexes":{"lastModified":0,"ignoredArticles":""}`,
		},
		{
			name:  "getMusicDirectory",
			query: "getMusicDirectory?id=" + l.blueTrain.String(),
			json:  `"error":{"code":70,"message":"The requested data was not found."}`,
		},
		{
			name:  "getAlbum with no id",
			query: "getAlbum?v=1",
			json:  `"error":{"code":10,"message":"Required parameter is missing: id."}`,
		},
		{
			name:  "getArtists with a folder id that is no number",
			query: "getArtists?musicFolderId=one&v=1",
			json:  `"error":{"code":70,"message":"The requested data was not found."}`,
		},
	})
}

// TestBrowsePrivate proves another member's private collection does not
// leak: its folder, artist, album, and song ids each answer what an id
// the server never issued answers, byte for byte, in both formats.
// Fixture state: populated, with other's private Secret shelf (folder 3)
// holding Hidden Band's Secret Sessions and its one track.
//
// Mutation: getSong reads past visibility.
func TestBrowsePrivate(t *testing.T) {
	l := openLibrary(t)
	s := l.server()
	unknown := id.New().String()
	tests := []struct{ name, private, unknown string }{
		{"folder", "getArtists?musicFolderId=3", "getArtists?musicFolderId=99"},
		{"artist", "getArtist?id=" + l.hiddenBand.String(), "getArtist?id=" + unknown},
		{"artist on a hidden track", "getArtist?id=" + l.ghost.String(), "getArtist?id=" + unknown},
		{"album", "getAlbum?id=" + l.secret.String(), "getAlbum?id=" + unknown},
		{"song", "getSong?id=" + l.secretOne.String(), "getSong?id=" + unknown},
		{"malformed", "getSong?id=" + l.secretOne.String(), "getSong?id=al-1"},
	}
	for _, tt := range tests {
		for _, f := range []string{"json", "xml"} {
			t.Run(tt.name+" "+f, func(t *testing.T) {
				priv := serve(s, http.MethodGet, "/dubplate/rest/"+tt.private+"&f="+f+"&"+signedIn).Body.String()
				unk := serve(s, http.MethodGet, "/dubplate/rest/"+tt.unknown+"&f="+f+"&"+signedIn).Body.String()
				if priv != unk {
					t.Errorf("%s answers\n%s\nbut %s answers\n%s", tt.private, priv, tt.unknown, unk)
				}
				if !strings.Contains(priv, `"code":70`) && !strings.Contains(priv, `code="70"`) {
					t.Errorf("%s answers %s, want error 70", tt.private, priv)
				}
			})
		}
	}
}

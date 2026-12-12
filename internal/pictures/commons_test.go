package pictures

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
)

func commonsFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/commons/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The fixtures' requests, from research's probe of Portishead's
// Wikidata item and its image. imageinfo.json carries the page title
// and the Artist field's attributes that today's probe answered and
// research's trimmed body left out; the error, missing, and ranked
// bodies are the shapes today's probes answered, or written for the
// test.
const (
	commonsClaimsReq = "www.wikidata.org/w/api.php?action=wbgetclaims&entity=Q191352&format=json&property=P18"
	commonsInfoReq   = "commons.wikimedia.org/w/api.php?action=query&format=json&iiextmetadatafilter=LicenseShortName%7CArtist&iiprop=extmetadata%7Curl&iiurlwidth=1200&prop=imageinfo&titles=File%3APortishead+Wolverhampton+20080413-1.jpg"
	commonsImg       = "upload.wikimedia.org/wikipedia/commons/b/bd/Portishead_Wolverhampton_20080413-1.jpg"
	commonsPortrait  = "https://commons.wikimedia.org/wiki/File:Portishead_Wolverhampton_20080413-1.jpg"
	commonsAgent     = "dubplate-server (https://github.com/glw907/dubplate)"
)

// commonsInfo returns the imageinfo fixture with old replaced by new,
// for a case that varies one field of it.
func commonsInfo(t *testing.T, old, new string) string {
	t.Helper()
	body := commonsFixture(t, "imageinfo.json")
	if !strings.Contains(body, old) {
		t.Fatalf("the imageinfo fixture holds no %q", old)
	}
	return strings.Replace(body, old, new, 1)
}

// TestCommons proves the Wikimedia Commons adapter against fake
// Wikidata, Commons, and upload hosts that serve research's probe
// bodies and a generated image.
func TestCommons(t *testing.T) {
	portrait := solid(t, 600, 450, red)
	// The Deezer test's fake answers any host's planned paths, so it
	// serves the three Wikimedia hosts as well.
	fake := &fakeDeezer{images: map[string][]byte{commonsImg: portrait}}
	f, _ := fakeHosts(t, fake)
	src := newCommons(sourceDeps{fetch: f, log: slog.New(slog.DiscardHandler)})

	linked := target{kind: kindPhoto, name: "Portishead", links: []musicbrainz.ArtistLink{
		{Type: "discogs", URL: "https://www.discogs.com/artist/2774"},
		{Type: "free streaming", URL: "https://www.deezer.com/artist/1069"},
		{Type: "wikidata", URL: "https://www.wikidata.org/wiki/Q191352"},
	}}
	unlinked := target{kind: kindPhoto, name: "Portishead", links: linked.links[:2]}
	claims := commonsFixture(t, "claims.json")
	found := map[string]string{
		commonsClaimsReq: claims,
		commonsInfoReq:   commonsFixture(t, "imageinfo.json"),
	}

	t.Run("the hosts are the wire's", func(t *testing.T) {
		got := slices.Concat(wikidataHosts, commonsAPIHosts, commonsUploadHosts)
		if want := []string{"www.wikidata.org", "commons.wikimedia.org", "upload.wikimedia.org"}; !slices.Equal(got, want) {
			t.Errorf("the Wikidata, Commons, and upload hosts = %q, want %q", got, want)
		}
	})

	for _, tt := range []struct {
		name string
		m    mode
	}{{"walk", modeWalk}, {"picker", modePicker}} {
		t.Run("a linked artist's photo, in "+tt.name+" mode", func(t *testing.T) {
			fake.reset(found, nil)
			got, err := src.find(t.Context(), linked, tt.m)
			if err != nil || len(got) != 1 {
				t.Fatalf("find = %d candidates, %v; want one", len(got), err)
			}
			c := got[0]
			if !bytes.Equal(c.data, portrait) || c.credit != "Photo: Black Kite, CC BY-SA 3.0" || c.license != "CC BY-SA 3.0" || c.sourceURL != commonsPortrait {
				t.Errorf("candidate = %d bytes, credit %q, license %q, page %q; want the portrait, Black Kite's credit, CC BY-SA 3.0, and the file's page",
					len(c.data), c.credit, c.license, c.sourceURL)
			}
			fake.mu.Lock()
			defer fake.mu.Unlock()
			want := []deezerRequest{
				{where: commonsClaimsReq, accept: "application/json", agent: commonsAgent},
				{where: commonsInfoReq, accept: "application/json", agent: commonsAgent},
				{where: commonsImg, accept: "image/jpeg, image/png, image/webp", agent: commonsAgent},
			}
			if !slices.Equal(fake.seen, want) {
				t.Errorf("requests = %+v, want %+v", fake.seen, want)
			}
		})
	}

	t.Run("a preferred statement wins, and a deprecated one never does", func(t *testing.T) {
		fake.reset(map[string]string{commonsClaimsReq: commonsFixture(t, "ranked.json"), commonsInfoReq: commonsFixture(t, "imageinfo.json")}, nil)
		if got, err := src.find(t.Context(), linked, modeWalk); err != nil || len(got) != 1 {
			t.Fatalf("find = %d candidates, %v; want one", len(got), err)
		}
		if want := []string{commonsClaimsReq, commonsInfoReq, commonsImg}; !slices.Equal(fake.requests(), want) {
			t.Errorf("requests = %q, want the preferred file's", fake.requests())
		}
	})

	t.Run("a normal statement when none is preferred", func(t *testing.T) {
		const liveReq = "commons.wikimedia.org/w/api.php?action=query&format=json&iiextmetadatafilter=LicenseShortName%7CArtist&iiprop=extmetadata%7Curl&iiurlwidth=1200&prop=imageinfo&titles=File%3APortishead+live.jpg"
		ranked := strings.Replace(commonsFixture(t, "ranked.json"), `"preferred"`, `"deprecated"`, 1)
		fake.reset(map[string]string{commonsClaimsReq: ranked, liveReq: commonsFixture(t, "missing.json")}, nil)
		if got, err := src.find(t.Context(), linked, modeWalk); err != nil || got != nil {
			t.Fatalf("find = %v, %v; want a clean nothing from the missing file", got, err)
		}
		if want := []string{commonsClaimsReq, liveReq}; !slices.Equal(fake.requests(), want) {
			t.Errorf("requests = %q, want %q", fake.requests(), want)
		}
	})

	t.Run("the credit is the Artist field's text", func(t *testing.T) {
		artist := `"Artist":{"value":"<a href=\"https://en.wikipedia.org/wiki/User:Black_Kite\" class=\"extiw\" title=\"en:User:Black Kite\">Black Kite</a>","source":"commons-desc-page"}`
		for _, tt := range []struct {
			name, artist, credit string
		}{
			{"entities and line breaks", `"Artist":{"value":"<span>Black\n  Kite</span> &amp; <b>Friends</b>"}`, "Photo: Black Kite & Friends, CC BY-SA 3.0"},
			{"no Artist field", `"Artist":null`, "Photo: CC BY-SA 3.0"},
			{"an Artist of tags alone", `"Artist":{"value":"<img src=\"x\">"}`, "Photo: CC BY-SA 3.0"},
			{"a bidi control as an entity", `"Artist":{"value":"Black&#x202E; Kite&#x200F;\u0007"}`, "Photo: Black Kite, CC BY-SA 3.0"},
			{"a \">\" inside a quoted attribute", `"Artist":{"value":"<a title=\"x>y\" href='a>b'>Black Kite</a>"}`, "Photo: Black Kite, CC BY-SA 3.0"},
			{"an artist too long to fit", `"Artist":{"value":"` + strings.Repeat("a", 280) + `é"}`, "Photo: " + strings.Repeat("a", 276) + "…, CC BY-SA 3.0"},
			{"an artist cut inside a character", `"Artist":{"value":"` + strings.Repeat("a", 273) + `éééé"}`, "Photo: " + strings.Repeat("a", 273) + "é…, CC BY-SA 3.0"},
			{"an artist that just fits", `"Artist":{"value":"` + strings.Repeat("a", 279) + `"}`, "Photo: " + strings.Repeat("a", 279) + ", CC BY-SA 3.0"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				fake.reset(map[string]string{commonsClaimsReq: commonsFixture(t, "claims.json"), commonsInfoReq: commonsInfo(t, artist, tt.artist)}, nil)
				got, err := src.find(t.Context(), linked, modeWalk)
				if err != nil || len(got) != 1 {
					t.Fatalf("find = %d candidates, %v; want one", len(got), err)
				}
				if got[0].credit != tt.credit || got[0].license != "CC BY-SA 3.0" {
					t.Errorf("credit %q, license %q; want %q and CC BY-SA 3.0", got[0].credit, got[0].license, tt.credit)
				}
			})
		}
	})

	t.Run("a file name stays inside the query", func(t *testing.T) {
		const req = "commons.wikimedia.org/w/api.php?action=query&format=json&iiextmetadatafilter=LicenseShortName%7CArtist&iiprop=extmetadata%7Curl&iiurlwidth=1200&prop=imageinfo&titles=File%3AAC%2FDC+%26+Co%3F.jpg"
		claims := strings.Replace(commonsFixture(t, "claims.json"), "Portishead Wolverhampton 20080413-1.jpg", "AC/DC & Co?.jpg", 1)
		fake.reset(map[string]string{commonsClaimsReq: claims, req: commonsFixture(t, "missing.json")}, nil)
		if got, err := src.find(t.Context(), linked, modeWalk); err != nil || got != nil {
			t.Errorf("find = %v, %v; want a clean nothing", got, err)
		}
		if want := []string{commonsClaimsReq, req}; !slices.Equal(fake.requests(), want) {
			t.Errorf("requests = %q, want %q", fake.requests(), want)
		}
	})

	t.Run("a file's page escapes its name", func(t *testing.T) {
		info := strings.Replace(commonsFixture(t, "imageinfo.json"), `"title":"File:Portishead Wolverhampton 20080413-1.jpg"`, `"title":"File:Björk 50% live?.jpg"`, 1)
		fake.reset(map[string]string{commonsClaimsReq: commonsFixture(t, "claims.json"), commonsInfoReq: info}, nil)
		got, err := src.find(t.Context(), linked, modeWalk)
		if err != nil || len(got) != 1 {
			t.Fatalf("find = %d candidates, %v; want one", len(got), err)
		}
		if want := "https://commons.wikimedia.org/wiki/File:Bj%C3%B6rk_50%25_live%3F.jpg"; got[0].sourceURL != want {
			t.Errorf("page = %q, want %q", got[0].sourceURL, want)
		}
	})

	for _, tt := range []struct {
		name string
		api  map[string]string
		reqs []string
	}{
		{"an item with no image", map[string]string{commonsClaimsReq: commonsFixture(t, "noclaims.json")}, []string{commonsClaimsReq}},
		{"no such item", map[string]string{commonsClaimsReq: commonsFixture(t, "nosuchentity.json")}, []string{commonsClaimsReq}},
		{"only a deprecated image", map[string]string{commonsClaimsReq: `{"claims":{"P18":[{"rank":"deprecated","mainsnak":{"datavalue":{"value":"Not Portishead.jpg","type":"string"}}}]}}`}, []string{commonsClaimsReq}},
		{"an image of no value", map[string]string{commonsClaimsReq: `{"claims":{"P18":[{"rank":"normal","mainsnak":{"snaktype":"somevalue"}}]}}`}, []string{commonsClaimsReq}},
		{"a file name no title may hold", map[string]string{commonsClaimsReq: `{"claims":{"P18":[{"mainsnak":{"datavalue":{"value":"Portishead.jpg|Main Page","type":"string"}}}]}}`}, []string{commonsClaimsReq}},
		{"a file name with a control character", map[string]string{commonsClaimsReq: `{"claims":{"P18":[{"mainsnak":{"datavalue":{"value":"Portishead\u0000.jpg","type":"string"}}}]}}`}, []string{commonsClaimsReq}},
		{"a file Commons does not hold", map[string]string{commonsClaimsReq: commonsFixture(t, "claims.json"), commonsInfoReq: commonsFixture(t, "missing.json")}, []string{commonsClaimsReq, commonsInfoReq}},
		{"a name Commons refuses as a title", map[string]string{commonsClaimsReq: commonsFixture(t, "claims.json"), commonsInfoReq: commonsFixture(t, "invalid.json")}, []string{commonsClaimsReq, commonsInfoReq}},
		{"a file with no license", map[string]string{commonsClaimsReq: commonsFixture(t, "claims.json"),
			commonsInfoReq: commonsInfo(t, `"LicenseShortName":{"value":"CC BY-SA 3.0","source":"commons-desc-page","hidden":""}`, `"LicenseShortName":{"value":"<span></span>"}`)},
			[]string{commonsClaimsReq, commonsInfoReq}},
	} {
		t.Run("a clean nothing: "+tt.name, func(t *testing.T) {
			fake.reset(tt.api, nil)
			if got, err := src.find(t.Context(), linked, modeWalk); err != nil || got != nil {
				t.Errorf("find = %v, %v; want nil, nil", got, err)
			}
			if !slices.Equal(fake.requests(), tt.reqs) {
				t.Errorf("requests = %q, want %q", fake.requests(), tt.reqs)
			}
		})
	}

	t.Run("a scaled image named on the thumbnail host is fetched from the upload host", func(t *testing.T) {
		const path = "/wikipedia/commons/thumb/2/21/Pierre-Auguste_Renoir%2C_Le_Moulin_de_la_Galette.jpg/1280px-Pierre-Auguste_Renoir%2C_Le_Moulin_de_la_Galette.jpg?utm_source=commons.wikimedia.org&utm_content=thumbnail"
		fake.reset(map[string]string{commonsClaimsReq: claims, commonsInfoReq: commonsInfo(t, "https://"+commonsImg, "https://thumb.wikimedia.org"+path)}, nil)
		fake.images["upload.wikimedia.org"+path] = portrait
		defer delete(fake.images, "upload.wikimedia.org"+path)
		if got, err := src.find(t.Context(), linked, modeWalk); err != nil || len(got) != 1 {
			t.Fatalf("find = %d candidates, %v; want one", len(got), err)
		}
		if want := []string{commonsClaimsReq, commonsInfoReq, "upload.wikimedia.org" + path}; !slices.Equal(fake.requests(), want) {
			t.Errorf("requests = %q, want %q", fake.requests(), want)
		}
	})

	t.Run("a license too long to credit is a clean nothing", func(t *testing.T) {
		long := strings.Repeat("L", 294)
		fake.reset(map[string]string{commonsClaimsReq: claims, commonsInfoReq: commonsInfo(t, `"value":"CC BY-SA 3.0"`, `"value":"`+long+`"`)}, nil)
		if got, err := src.find(t.Context(), linked, modeWalk); err != nil || got != nil {
			t.Errorf("find = %v, %v; want a clean nothing", got, err)
		}
		if want := []string{commonsClaimsReq, commonsInfoReq}; !slices.Equal(fake.requests(), want) {
			t.Errorf("requests = %q, want no image fetched", fake.requests())
		}
	})

	for _, tt := range []struct {
		name   string
		api    map[string]string
		status map[string]int
	}{
		{"a 503 from Wikidata", nil, map[string]int{commonsClaimsReq: http.StatusServiceUnavailable}},
		{"a 429 from Wikidata", nil, map[string]int{commonsClaimsReq: http.StatusTooManyRequests}},
		{"a 404 from Wikidata", nil, map[string]int{commonsClaimsReq: http.StatusNotFound}},
		{"an empty answer from Wikidata", map[string]string{commonsClaimsReq: `{}`}, nil},
		{"a null answer from Wikidata", map[string]string{commonsClaimsReq: `null`}, nil},
		{"a malformed body from Wikidata", map[string]string{commonsClaimsReq: `{"claims":{"P18":[`}, nil},
		{"claims of another shape", map[string]string{commonsClaimsReq: `{"claims":{"P18":"Portishead.jpg"}}`}, nil},
		{"an image that is no file name", map[string]string{commonsClaimsReq: `{"claims":{"P18":[{"mainsnak":{"datavalue":{"value":{"id":"Q1"},"type":"wikibase-entityid"}}}]}}`}, nil},
		{"another Wikidata error", map[string]string{commonsClaimsReq: commonsFixture(t, "paraminvalid.json")}, nil},
		{"a 503 from Commons", map[string]string{commonsClaimsReq: claims}, map[string]int{commonsInfoReq: http.StatusServiceUnavailable}},
		{"a 429 from Commons", map[string]string{commonsClaimsReq: claims}, map[string]int{commonsInfoReq: http.StatusTooManyRequests}},
		{"a malformed body from Commons", map[string]string{commonsClaimsReq: claims, commonsInfoReq: `<!doctype html>`}, nil},
		{"an error from Commons", map[string]string{commonsClaimsReq: claims, commonsInfoReq: `{"error":{"code":"no-such-entity"}}`}, nil},
		{"no page from Commons", map[string]string{commonsClaimsReq: claims, commonsInfoReq: `{"query":{"pages":{}}}`}, nil},
		{"two pages from Commons", map[string]string{commonsClaimsReq: claims, commonsInfoReq: `{"query":{"pages":{"1":{"title":"File:A.jpg"},"2":{"title":"File:B.jpg"}}}}`}, nil},
		{"a page with no imageinfo", map[string]string{commonsClaimsReq: claims, commonsInfoReq: `{"query":{"pages":{"1":{"title":"File:Portishead Wolverhampton 20080413-1.jpg"}}}}`}, nil},
		{"imageinfo with no scaled image", map[string]string{commonsClaimsReq: claims, commonsInfoReq: commonsInfo(t, `"thumburl":"https://`+commonsImg+`",`, "")}, nil},
		{"a page that is no file", map[string]string{commonsClaimsReq: claims, commonsInfoReq: commonsInfo(t, `"title":"File:`, `"title":"Main Page`)}, nil},
		{"an image that answers 503", found, map[string]int{commonsImg: http.StatusServiceUnavailable}},
		{"an image that answers 404", found, map[string]int{commonsImg: http.StatusNotFound}},
		{"an image that is no image", map[string]string{commonsClaimsReq: claims, commonsInfoReq: commonsFixture(t, "imageinfo.json"), commonsImg: "<!doctype html>"}, map[string]int{}},
	} {
		t.Run("a failure: "+tt.name, func(t *testing.T) {
			fake.reset(tt.api, tt.status)
			if got, err := src.find(t.Context(), linked, modeWalk); !errors.Is(err, errSourceFailed) || got != nil {
				t.Errorf("find = %v, %v; want errSourceFailed", got, err)
			}
			fake.mu.Lock()
			defer fake.mu.Unlock()
			if fake.unplanned {
				t.Errorf("requests %+v reached a path the case did not plan", fake.seen)
			}
		})
	}

	t.Run("a failure: a 429 that carries a well-formed answer", func(t *testing.T) {
		// Wikidata answers 429 with a body that would otherwise name the
		// image, and Commons and the upload host answer as they should,
		// so only the status can make this a failure.
		fake.reset(found, nil)
		busy := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != "www.wikidata.org" {
				fake.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(claims))
		})
		f, _ := fakeHosts(t, busy)
		busySrc := newCommons(sourceDeps{fetch: f, log: slog.New(slog.DiscardHandler)})
		if got, err := busySrc.find(t.Context(), linked, modeWalk); !errors.Is(err, errSourceFailed) || got != nil {
			t.Errorf("find = %v, %v; want errSourceFailed", got, err)
		}
	})

	t.Run("a failure names Wikidata's error code", func(t *testing.T) {
		fake.reset(map[string]string{commonsClaimsReq: commonsFixture(t, "paraminvalid.json")}, nil)
		_, err := src.find(t.Context(), linked, modeWalk)
		if err == nil || err.Error() != `the source did not answer cleanly: wikidata answered error code "param-invalid"` {
			t.Errorf("find error = %v, want the code named", err)
		}
	})

	t.Run("a redirect off Commons' hosts is refused", func(t *testing.T) {
		fake.reset(found, map[string]int{commonsImg: http.StatusFound})
		if got, err := src.find(t.Context(), linked, modeWalk); !errors.Is(err, errHostRefused) || got != nil {
			t.Errorf("find = %v, %v; want errHostRefused", got, err)
		}
		if slices.ContainsFunc(fake.requests(), func(p string) bool { return strings.HasPrefix(p, "images.example") }) {
			t.Error("the off-site host was reached")
		}
	})

	t.Run("a redirect from Wikidata to Commons is refused", func(t *testing.T) {
		fake.reset(nil, map[string]int{commonsClaimsReq: http.StatusFound})
		if got, err := src.find(t.Context(), linked, modeWalk); !errors.Is(err, errHostRefused) || got != nil {
			t.Errorf("find = %v, %v; want errHostRefused", got, err)
		}
	})

	for _, addr := range []string{"https://images.example/stolen.jpg", "https://commons.wikimedia.org/wiki/Special:FilePath/Portishead.jpg", "http://" + commonsImg} {
		t.Run("an image named off the upload host is refused: "+addr, func(t *testing.T) {
			fake.reset(map[string]string{commonsClaimsReq: claims, commonsInfoReq: commonsInfo(t, "https://"+commonsImg, addr)}, nil)
			if got, err := src.find(t.Context(), linked, modeWalk); !errors.Is(err, errHostRefused) || got != nil {
				t.Errorf("find = %v, %v; want errHostRefused", got, err)
			}
			if want := []string{commonsClaimsReq, commonsInfoReq}; !slices.Equal(fake.requests(), want) {
				t.Errorf("requests = %q, want the two API requests alone", fake.requests())
			}
		})
	}

	t.Run("no request without a usable item", func(t *testing.T) {
		fake.reset(nil, nil)
		for _, tt := range []target{
			{kind: kindCover, releaseID: caaRelease, barcode: "042282855329"},
			{kind: kindCover, links: linked.links},
			unlinked,
			{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "https://www.wikidata.org.example/wiki/Q191352"}}},
			{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "https://www.wikidata.org/wiki/Q191352/../../w/api.php"}}},
			{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "https://www.wikidata.org/wiki/Property:P18"}}},
			{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "https://www.wikidata.org/wiki/Q0191352"}}},
			{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "https://www.wikidata.org/wiki/Q12345678901"}}},
			{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "ftp://www.wikidata.org/wiki/Q191352"}}},
		} {
			for _, m := range []mode{modeWalk, modePicker} {
				if got, err := src.find(t.Context(), tt, m); err != nil || got != nil {
					t.Errorf("find(%+v) = %v, %v; want a clean nothing", tt, got, err)
				}
			}
		}
		if got := fake.requests(); len(got) != 0 {
			t.Errorf("requests = %q, want none", got)
		}
	})

	t.Run("a link on the bare host or over http", func(t *testing.T) {
		for _, l := range []string{"https://wikidata.org/wiki/Q191352", "http://www.wikidata.org/wiki/Q191352"} {
			fake.reset(found, nil)
			alt := target{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: l}}}
			if got, err := src.find(t.Context(), alt, modeWalk); err != nil || len(got) != 1 {
				t.Errorf("find(%s) = %d candidates, %v; want one", l, len(got), err)
			}
		}
	})
}

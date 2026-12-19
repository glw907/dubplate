package subsonic

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// memberAuth admits the credential u=member, t=token, s=salt and refuses
// every other, so a test reaches a method's own answer.
type memberAuth struct{}

func (memberAuth) Authenticate(_ context.Context, c Credential) (Member, error) {
	if c.Username == "member" && c.Token == "token" && c.Salt == "salt" {
		return Member{Username: "member"}, nil
	}
	return Member{}, ErrWrongCredentials
}

const signedIn = "u=member&t=token&s=salt&v=1.16.1&c=test"

func testServer(t *testing.T, logs *bytes.Buffer) *Server {
	t.Helper()
	if logs == nil {
		logs = new(bytes.Buffer)
	}
	return New(Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Authenticator: memberAuth{},
		Logger:        slog.New(slog.NewTextHandler(logs, nil)),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})
}

func serve(s *Server, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

const (
	xmlOpen  = `<subsonic-response xmlns="http://subsonic.org/restapi" status="ok" version="1.16.1" type="dubplate" serverVersion="test" openSubsonic="true">`
	xmlClose = `</subsonic-response>`
	jsonOpen = `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"dubplate","serverVersion":"test","openSubsonic":true`
)

func xmlFailed(code, message string) string {
	return `<subsonic-response xmlns="http://subsonic.org/restapi" status="failed" version="1.16.1" type="dubplate" serverVersion="test" openSubsonic="true">` +
		`<error code="` + code + `" message="` + message + `"></error>` + xmlClose
}

func jsonFailed(code, message string) string {
	return `{"subsonic-response":{"status":"failed","version":"1.16.1","type":"dubplate","serverVersion":"test","openSubsonic":true,` +
		`"error":{"code":` + code + `,"message":"` + message + `"}}}`
}

// TestSystem proves the envelope, the suffix rule, the refusal of
// JSONP, the empty-success set, error 0, CORS, and the one method that
// answers without a credential, each against a literal body.
func TestSystem(t *testing.T) {
	s := testServer(t, nil)

	t.Run("envelope", func(t *testing.T) {
		tests := []struct {
			name, target, want, contentType string
		}{
			{"ping xml", "/dubplate/rest/ping?" + signedIn, xmlOpen + xmlClose, "application/xml; charset=utf-8"},
			{"ping json", "/dubplate/rest/ping?f=json&" + signedIn, jsonOpen + "}}", "application/json; charset=utf-8"},
			{"license xml", "/dubplate/rest/getLicense?" + signedIn, xmlOpen + `<license valid="true"></license>` + xmlClose, "application/xml; charset=utf-8"},
			{"license json", "/dubplate/rest/getLicense?f=json&" + signedIn, jsonOpen + `,"license":{"valid":true}}}`, "application/json; charset=utf-8"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				rec := serve(s, http.MethodGet, tt.target)
				if rec.Code != http.StatusOK || rec.Body.String() != tt.want {
					t.Errorf("GET %s = %d\n%s\nwant 200\n%s", tt.target, rec.Code, rec.Body, tt.want)
				}
				if got := rec.Header().Get("Content-Type"); got != tt.contentType {
					t.Errorf("Content-Type = %q, want %q", got, tt.contentType)
				}
			})
		}
	})

	t.Run("both suffixes", func(t *testing.T) {
		for _, name := range []string{"ping", "getLicense", "getOpenSubsonicExtensions", "getTopSongs", "noSuchMethod"} {
			bare := serve(s, http.MethodGet, "/dubplate/rest/"+name+"?f=json&"+signedIn)
			view := serve(s, http.MethodGet, "/dubplate/rest/"+name+".view?f=json&"+signedIn)
			if bare.Body.String() != view.Body.String() {
				t.Errorf("%s answers %s bare and %s with .view", name, bare.Body, view.Body)
			}
		}
		if got := serve(s, http.MethodGet, "/dubplate/rest/ping.view?"+signedIn).Body.String(); got != xmlOpen+xmlClose {
			t.Errorf("ping.view = %s", got)
		}
	})

	t.Run("jsonp gets xml", func(t *testing.T) {
		rec := serve(s, http.MethodGet, "/dubplate/rest/getLicense?f=jsonp&callback=stealIt&"+signedIn)
		if want := xmlOpen + `<license valid="true"></license>` + xmlClose; rec.Body.String() != want {
			t.Errorf("f=jsonp answers\n%s\nwant\n%s", rec.Body, want)
		}
		if strings.Contains(rec.Body.String(), "stealIt") {
			t.Errorf("f=jsonp reflects its callback: %s", rec.Body)
		}
		if got := rec.Header().Get("Content-Type"); got != "application/xml; charset=utf-8" {
			t.Errorf("f=jsonp Content-Type = %q, want xml", got)
		}
	})

	t.Run("empty success", func(t *testing.T) {
		tests := []struct{ method, xml, json string }{
			{"getIndexes", `<indexes lastModified="0" ignoredArticles=""></indexes>`, `"indexes":{"lastModified":0,"ignoredArticles":""}`},
			{"getArtistInfo", `<artistInfo></artistInfo>`, `"artistInfo":{}`},
			{"getArtistInfo2", `<artistInfo2></artistInfo2>`, `"artistInfo2":{}`},
			{"getTopSongs", `<topSongs></topSongs>`, `"topSongs":{}`},
			{"getSimilarSongs", `<similarSongs></similarSongs>`, `"similarSongs":{}`},
			{"getSimilarSongs2", `<similarSongs2></similarSongs2>`, `"similarSongs2":{}`},
			{"getInternetRadioStations", `<internetRadioStations></internetRadioStations>`, `"internetRadioStations":{}`},
			{"getPodcasts", `<podcasts></podcasts>`, `"podcasts":{}`},
			{"getNewestPodcasts", `<newestPodcasts></newestPodcasts>`, `"newestPodcasts":{}`},
		}
		for _, tt := range tests {
			t.Run(tt.method, func(t *testing.T) {
				if got := serve(s, http.MethodGet, "/dubplate/rest/"+tt.method+"?"+signedIn).Body.String(); got != xmlOpen+tt.xml+xmlClose {
					t.Errorf("xml = %s", got)
				}
				if got := serve(s, http.MethodGet, "/dubplate/rest/"+tt.method+"?f=json&"+signedIn).Body.String(); got != jsonOpen+","+tt.json+"}}" {
					t.Errorf("json = %s", got)
				}
			})
		}
	})

	t.Run("error 0", func(t *testing.T) {
		tests := []struct{ target, want string }{
			{"/dubplate/rest/noSuchMethod?" + signedIn, xmlFailed("0", `dubplate has no method named &#34;noSuchMethod&#34;.`)},
			{"/dubplate/rest/noSuchMethod?f=json&" + signedIn, jsonFailed("0", `dubplate has no method named \"noSuchMethod\".`)},
			{"/dubplate/rest/getAlbumInfo2.view?id=1&" + signedIn, xmlFailed("0", "dubplate does not serve getAlbumInfo2 yet.")},
			{"/dubplate/rest?" + signedIn, xmlFailed("0", `dubplate has no method named &#34;&#34;.`)},
		}
		for _, tt := range tests {
			if got := serve(s, http.MethodGet, tt.target).Body.String(); got != tt.want {
				t.Errorf("GET %s =\n%s\nwant\n%s", tt.target, got, tt.want)
			}
		}
	})

	t.Run("credential refusals", func(t *testing.T) {
		tests := []struct{ name, query, want string }{
			{"none", "", jsonFailed("10", "Required parameter is missing: u.")},
			{"no token", "u=member", jsonFailed("10", "Required parameter is missing: t.")},
			{"no salt", "u=member&t=token", jsonFailed("10", "Required parameter is missing: s.")},
			{"wrong token", "u=member&t=nope&s=salt", jsonFailed("40", "Wrong username or password.")},
			{"password", "u=member&p=secret", jsonFailed("42", "Passwords sent with p are not accepted. Sign in with a token and salt, or an API key.")},
			{"hex password", "u=member&p=enc:736563726574", jsonFailed("42", "Passwords sent with p are not accepted. Sign in with a token and salt, or an API key.")},
			{"password and token", "u=member&p=secret&t=token&s=salt", jsonFailed("43", "Send a token or a password, not both.")},
			{"key and user", "apiKey=k&u=member", jsonFailed("43", "Send an API key alone, without u, t, s, or p.")},
			{"key alone", "apiKey=k", jsonFailed("40", "Wrong username or password.")},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := serve(s, http.MethodGet, "/dubplate/rest/ping?f=json&"+tt.query).Body.String(); got != tt.want {
					t.Errorf("got\n%s\nwant\n%s", got, tt.want)
				}
			})
		}
	})

	t.Run("cors", func(t *testing.T) {
		for _, target := range []string{
			"/dubplate/rest/ping?" + signedIn,
			"/dubplate/rest/ping",
			"/dubplate/rest/getOpenSubsonicExtensions",
			"/dubplate/rest/noSuchMethod?" + signedIn,
		} {
			for _, origin := range []string{"", "https://feishin.example"} {
				r := httptest.NewRequest(http.MethodGet, target, nil)
				if origin != "" {
					r.Header.Set("Origin", origin)
				}
				rec := httptest.NewRecorder()
				s.ServeHTTP(rec, r)
				h := rec.Header()
				if h.Get("Access-Control-Allow-Origin") != "*" || h.Get("X-Content-Type-Options") != "nosniff" {
					t.Errorf("GET %s from %q: headers %v, want Allow-Origin * and nosniff", target, origin, h)
				}
				if _, ok := h["Access-Control-Allow-Credentials"]; ok {
					t.Errorf("GET %s sends Access-Control-Allow-Credentials", target)
				}
				if _, ok := h["Set-Cookie"]; ok {
					t.Errorf("GET %s sets a cookie", target)
				}
			}
		}
	})

	t.Run("preflight", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodOptions, "/dubplate/rest/getOpenSubsonicExtensions", nil)
		r.Header.Set("Origin", "https://feishin.example")
		r.Header.Set("Access-Control-Request-Method", "POST")
		r.Header.Set("Access-Control-Request-Headers", "content-type")
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, r)
		h := rec.Header()
		if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Errorf("preflight = %d %q, want 204 and no body", rec.Code, rec.Body)
		}
		want := map[string]string{
			"Access-Control-Allow-Origin":  "*",
			"Access-Control-Allow-Methods": "GET, POST",
			"Access-Control-Allow-Headers": "Content-Type",
		}
		for k, v := range want {
			if h.Get(k) != v {
				t.Errorf("preflight %s = %q, want %q", k, h.Get(k), v)
			}
		}
		if _, ok := h["Access-Control-Allow-Credentials"]; ok {
			t.Error("preflight sends Access-Control-Allow-Credentials")
		}
	})

	t.Run("extensions without a credential", func(t *testing.T) {
		tests := []struct{ target, want string }{
			{"/dubplate/rest/getOpenSubsonicExtensions", xmlOpen + `<openSubsonicExtensions name="apiKeyAuthentication"><versions>1</versions></openSubsonicExtensions>` + xmlClose},
			{"/dubplate/rest/getOpenSubsonicExtensions.view?f=json", jsonOpen + `,"openSubsonicExtensions":[{"name":"apiKeyAuthentication","versions":[1]}]}}`},
			{"/dubplate/rest/getOpenSubsonicExtensions?f=json&u=member&t=nope&s=salt", jsonOpen + `,"openSubsonicExtensions":[{"name":"apiKeyAuthentication","versions":[1]}]}}`},
		}
		for _, tt := range tests {
			if got := serve(s, http.MethodGet, tt.target).Body.String(); got != tt.want {
				t.Errorf("GET %s =\n%s\nwant\n%s", tt.target, got, tt.want)
			}
		}
	})

	t.Run("methods", func(t *testing.T) {
		if rec := serve(s, http.MethodPost, "/dubplate/rest/ping?"+signedIn); rec.Body.String() != xmlOpen+xmlClose {
			t.Errorf("POST ping = %d %s", rec.Code, rec.Body)
		}
		rec := serve(s, http.MethodDelete, "/dubplate/rest/ping?"+signedIn)
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD, POST, OPTIONS" {
			t.Errorf("DELETE ping = %d Allow %q, want 405", rec.Code, rec.Header().Get("Allow"))
		}
	})
}

// TestNoAppPasswords proves the server's first authenticator refuses
// every credential: a token with error 40, an API key with error 44.
func TestNoAppPasswords(t *testing.T) {
	s := New(Config{
		Prefix: "/dubplate", Version: "test", Authenticator: NoAppPasswords{}, Logger: slog.New(slog.DiscardHandler),
		ClientIP: func(*http.Request) string { return "192.0.2.7" },
	})
	for query, want := range map[string]string{
		"u=member&t=token&s=salt": jsonFailed("40", "Wrong username or password."),
		"apiKey=k":                jsonFailed("44", "Invalid API key."),
	} {
		if got := serve(s, http.MethodGet, "/dubplate/rest/ping?f=json&"+query).Body.String(); got != want {
			t.Errorf("%s: got\n%s\nwant\n%s", query, got, want)
		}
	}
}

// TestRefusalLogIsBounded proves a refused credential's log line carries
// at most 64 runes of the sent username, so one request cannot write a
// megabyte of log.
func TestRefusalLogIsBounded(t *testing.T) {
	var logs bytes.Buffer
	s := testServer(t, &logs)
	long := strings.Repeat("é", 70_000)
	serve(s, http.MethodGet, "/dubplate/rest/ping?u="+long+"&t=x&s=y")
	if !strings.Contains(logs.String(), "subsonic: credential refused") {
		t.Fatalf("no refusal was logged: %s", logs.String())
	}
	if want := strings.Repeat("é", 64) + "..."; !strings.Contains(logs.String(), want) || strings.Contains(logs.String(), want[:len(want)-3]+"é") {
		t.Errorf("the logged username is not cut at 64 runes: %d bytes of log", logs.Len())
	}
}

// TestEndpointTable proves the table holds each area's methods once and
// that none of them is the unauthenticated method.
func TestEndpointTable(t *testing.T) {
	table := endpointTable()
	if _, ok := table[extensionsMethod]; ok {
		t.Errorf("%s has a row; it must answer before authentication", extensionsMethod)
	}
	for _, name := range []string{"ping", "getLicense", "getIndexes", "getAlbumList2", "search3", "stream", "getCoverArt", "createShare", "getUser"} {
		if _, ok := table[name]; !ok {
			t.Errorf("the table lacks %s", name)
		}
	}
}

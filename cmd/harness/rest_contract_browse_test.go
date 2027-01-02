package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/harness/subsonic/jsonrule"
	"github.com/glw907/dubplate/internal/harness/subsonic/xmlrule"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/subsonic"
)

// browseLibrary plants the library TestBrowse reads, in a fresh store:
// a group collection holding one matched album of two Jazz tracks, and
// member's private collection holding one unlisted album of one track.
// It returns the store and the ids the requests name.
func browseLibrary(t *testing.T) (h *store.Handle, artist, matched, unlisted, track id.ID) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	h, err := store.OpenServe(ctx, t.TempDir(), store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })

	member, other := id.New(), id.New()
	group, private := id.New(), id.New()
	matched, unlisted, track = id.New(), id.New(), id.New()
	year := 1957
	credit := catalog.Credit{MBID: "b625448e-bf4a-41c3-a421-72ad46cdb831", Name: "John Coltrane",
		SortName: "Coltrane, John", SortKey: "coltrane, john"}
	err = h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		for _, u := range []struct {
			id   id.ID
			name string
		}{{member, "member"}, {other, "other"}} {
			if _, err := tx.Exec(ctx, `INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
				VALUES (?, ?, ?, ?, 0, 1, 1)`, u.id, u.name+"@example.invalid", u.name, u.name); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, 'Library', CAST('library' AS BLOB), ?, 'group', 'server'),
			(?, 'Demo Tape shelf', CAST('demo' AS BLOB), ?, 'private', 'server')`, group, other, private, member); err != nil {
			return err
		}
		albums := []struct {
			a      catalog.Album
			tracks []catalog.Track
		}{
			{
				catalog.Album{ID: matched, Collection: group, User: identity.UserID(other[:]), Title: "Blue Train",
					Artist: "John Coltrane", Year: &year, ReleaseID: "11111111-2222-4333-8444-555555555555",
					Artists: []catalog.Credit{credit}, RelDir: "John Coltrane/Blue Train"},
				[]catalog.Track{
					{ID: track, RelPath: "John Coltrane/Blue Train/01 Blue Train.flac", Disc: 1, Track: 1, Title: "Blue Train",
						Artist: "John Coltrane", RecordingID: "66666666-7777-4888-8999-aaaaaaaaaaaa", Genre: "Jazz",
						Artists: []catalog.Credit{credit}, Size: 20000000, SampleRate: 44100, BitsPerSample: 16, Channels: 2,
						Samples: 44100 * 300},
					{ID: id.New(), RelPath: "John Coltrane/Blue Train/02 Moment's Notice.flac", Disc: 1, Track: 2,
						Title: "Moment's Notice", Artist: "John Coltrane", Genre: "Jazz", Size: 10000000, SampleRate: 44100,
						BitsPerSample: 16, Channels: 2, Samples: 44100 * 200},
				},
			},
			{
				catalog.Album{ID: unlisted, Collection: private, User: identity.UserID(member[:]), Title: "Demo Tape",
					Artist: "Night Owls", RelDir: "Night Owls/Demo Tape"},
				[]catalog.Track{
					{ID: id.New(), RelPath: "Night Owls/Demo Tape/01 Hoot.flac", Disc: 1, Track: 1, Title: "Hoot",
						Artist: "Night Owls", Size: 4410000, SampleRate: 48000, BitsPerSample: 24, Channels: 1, Samples: 48000 * 61},
				},
			},
		}
		for i, al := range albums {
			sub := id.New()
			if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
				source, declared_bytes, reserved_bytes, created_at, updated_at)
				VALUES (?, ?, ?, 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1)`, sub, al.a.User, al.a.Collection); err != nil {
				return err
			}
			al.a.Submission, al.a.Source, al.a.DiscTotal = sub, "bought", 1
			al.a.AlbumKey = bytes.Repeat([]byte{byte(i + 1)}, 32)
			al.a.TitleSortKey = catalog.SortKey(al.a.Title, "", nil)
			al.a.ArtistSortKey = catalog.SortKey(al.a.Artist, "", nil)
			if err := catalog.AddAlbum(ctx, tx, al.a, 1700000000000000); err != nil {
				return err
			}
			for j, tr := range al.tracks {
				tr.TitleSortKey = catalog.SortKey(tr.Title, "", nil)
				tr.AudioKey = bytes.Repeat([]byte{byte(i*16 + j + 1)}, 16)
				tr.FileHash = bytes.Repeat([]byte{byte(i*16 + j + 1)}, 32)
				if err := catalog.AddTrack(ctx, tx, al.a, tr); err != nil {
					return err
				}
			}
			if err := catalog.FillGenres(ctx, tx, al.a.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("plant the library: %v", err)
	}
	if err := h.QueryRow(ctx, `SELECT artist_id FROM album_artists WHERE album_id = ?`, matched).Scan(&artist); err != nil {
		t.Fatalf("read the artist: %v", err)
	}
	return h, artist, matched, unlisted, track
}

// TestRestContractBrowse proves every body TestBrowse names, ok and
// failed, validates in both formats: JSON through jsonrule and XML
// through xmlrule, over the pinned OpenAPI document. Fixture state:
// populated, a group collection and the member's private one.
//
// One XML residual is expected and named: scanStatus's lastScan, the
// catalog's last change, is outside both contracts by design (ledger
// L-20), so the check must report it and nothing else.
func TestRestContractBrowse(t *testing.T) {
	paths, err := defaultSubsonicPaths()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(filepath.Join(paths.openAPI, "openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	jsonCheck, err := jsonrule.New(doc)
	if err != nil {
		t.Fatalf("jsonrule.New: %v", err)
	}
	xmlCheck, err := xmlrule.New(doc)
	if err != nil {
		t.Fatalf("xmlrule.New: %v", err)
	}
	h, artist, matched, unlisted, track := browseLibrary(t)
	srv := subsonic.New(subsonic.Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Store:         h,
		Authenticator: acceptMember{},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})

	const signedIn = "u=member&t=token&s=salt&v=1.16.1&c=contract"
	tests := []struct {
		name, method, query string
		// lastScan marks an answer whose XML carries lastScan.
		lastScan bool
	}{
		{"getMusicFolders", "getMusicFolders", "", false},
		{"getArtists", "getArtists", "", false},
		{"getArtists in a folder", "getArtists", "musicFolderId=1", false},
		{"getArtist", "getArtist", "id=" + artist.String(), false},
		{"getAlbum", "getAlbum", "id=" + matched.String(), false},
		{"getAlbum, unlisted", "getAlbum", "id=" + unlisted.String(), false},
		{"getSong", "getSong", "id=" + track.String(), false},
		{"getGenres", "getGenres", "", false},
		{"getScanStatus", "getScanStatus", "", true},
		{"startScan", "startScan", "", true},
		{"getIndexes", "getIndexes", "", false},
		{"getMusicDirectory", "getMusicDirectory", "id=" + matched.String(), false},
		{"error 10", "getAlbum", "", false},
		{"error 70, an unknown id", "getSong", "id=" + id.New().String(), false},
		{"error 70, an unknown folder", "getArtists", "musicFolderId=99", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, f := range []string{"json", "xml"} {
				rec := httptest.NewRecorder()
				srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
					"/dubplate/rest/"+tt.method+".view?f="+f+"&"+tt.query+"&"+signedIn, nil))
				ct := rec.Header().Get("Content-Type")
				if f == "json" {
					got := jsonCheck.Check(http.MethodGet, "/rest/"+tt.method, rec.Code, ct, rec.Body.Bytes())
					if got.Outcome != jsonrule.Valid {
						t.Errorf("json %s: %s %v\n%s", tt.method, got.Outcome, got.Violations, rec.Body)
					}
					continue
				}
				got, err := xmlCheck.Check(t.Context(), tt.method, rec.Code, ct, rec.Body.Bytes())
				if err != nil {
					t.Fatalf("xml %s: %v", tt.method, err)
				}
				if tt.lastScan {
					if got.Outcome != xmlrule.Invalid || len(got.Violations) != 1 ||
						got.Violations[0].Source != xmlrule.SourceResidual || got.Violations[0].Path != "subsonic-response/scanStatus/lastScan" {
						t.Errorf("xml %s: %s %v, want lastScan as the one residual\n%s", tt.method, got.Outcome, got.Violations, rec.Body)
					}
					continue
				}
				if got.Outcome != xmlrule.Valid {
					t.Errorf("xml %s: %s %v\n%s", tt.method, got.Outcome, got.Violations, rec.Body)
				}
			}
		})
	}
}

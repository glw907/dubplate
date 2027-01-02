package subsonic

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// library is the browse fixture: three collections in wire id order.
// Library (1) is a group collection that other owns, holding Blue
// Train, matched, two tracks, the second credited only to Paul
// Chambers, whom no album credits. member's private Demo Tape shelf (2)
// holds one unlisted album of one track with no genre or year. other's
// private Secret shelf (3) holds Secret Sessions, unlisted, by Hidden
// Band, one Jazz track crediting Ghost Player, then John Coltrane,
// admitted last.
// Every id the fixture can fix is fixed; artist rows are minted by
// admission, so their ids are read back.
type library struct {
	h *store.Handle

	blueTrain, demoTape, secret          id.ID
	blueOne, blueTwo, demoOne, secretOne id.ID
	coltrane, nightOwls, hiddenBand      id.ID
	// chambers is credited only on Moment's Notice, a track, and ghost
	// only first on the Secret shelf's track.
	chambers, ghost id.ID
}

func mustID(s string) id.ID {
	v, err := id.Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

const (
	coltraneMBID  = "b625448e-bf4a-41c3-a421-72ad46cdb831"
	blueTrainMBID = "11111111-2222-4333-8444-555555555555"
	blueOneMBID   = "66666666-7777-4888-8999-aaaaaaaaaaaa"
)

func openLibrary(t *testing.T) *library {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	h, err := store.OpenServe(ctx, t.TempDir(), store.ServeOptions{
		BusyTimeout:   5 * time.Second,
		MigrationWait: 30 * time.Second,
		Keep:          1,
		Logger:        slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })

	l := &library{
		h:         h,
		blueTrain: mustID("a0000000000000000000000000000001"),
		demoTape:  mustID("a0000000000000000000000000000002"),
		secret:    mustID("a0000000000000000000000000000003"),
		blueOne:   mustID("70000000000000000000000000000001"),
		blueTwo:   mustID("70000000000000000000000000000002"),
		demoOne:   mustID("70000000000000000000000000000003"),
		secretOne: mustID("70000000000000000000000000000004"),
	}
	member, other := mustID("e0000000000000000000000000000001"), mustID("e0000000000000000000000000000002")
	libraryColl := mustID("c0000000000000000000000000000001")
	demoColl := mustID("c0000000000000000000000000000002")
	secretColl := mustID("c0000000000000000000000000000003")
	coltrane := catalog.Credit{MBID: coltraneMBID, Name: "John Coltrane", SortName: "Coltrane, John", SortKey: "coltrane, john"}
	chambers := catalog.Credit{Name: "Paul Chambers", SortName: "Chambers, Paul", SortKey: "chambers, paul"}
	ghost := catalog.Credit{Name: "Ghost Player", SortName: "Player, Ghost", SortKey: "player, ghost"}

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
		for _, c := range []struct {
			id                     id.ID
			name, root, visibility string
			owner                  id.ID
		}{
			{libraryColl, "Library", "library", "group", other},
			{demoColl, "Demo Tape shelf", "demo", "private", member},
			{secretColl, "Secret shelf", "secret", "private", other},
		} {
			if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
				VALUES (?, ?, ?, ?, ?, 'server')`, c.id, c.name, []byte(c.root), c.owner, c.visibility); err != nil {
				return err
			}
		}

		year := 1957
		albums := []struct {
			album  catalog.Album
			at     int64
			tracks []catalog.Track
		}{
			{
				album: catalog.Album{ID: l.blueTrain, Collection: libraryColl, User: identity.UserID(other[:]),
					Title: "Blue Train", Artist: "John Coltrane", Year: &year, ReleaseID: blueTrainMBID,
					Artists: []catalog.Credit{coltrane}, RelDir: "John Coltrane/Blue Train"},
				at: 1700000000000000,
				tracks: []catalog.Track{
					{ID: l.blueOne, RelPath: "John Coltrane/Blue Train/01 Blue Train.flac", Disc: 1, Track: 1,
						Title: "Blue Train", Artist: "John Coltrane", RecordingID: blueOneMBID, Genre: "Jazz",
						Artists: []catalog.Credit{coltrane}, Size: 20000000, SampleRate: 44100, BitsPerSample: 16,
						Channels: 2, Samples: 44100 * 300},
					{ID: l.blueTwo, RelPath: "John Coltrane/Blue Train/02 Moment's Notice.flac", Disc: 1, Track: 2,
						Title: "Moment's Notice", Artist: "Paul Chambers", Genre: "Jazz",
						Artists: []catalog.Credit{chambers}, Size: 10000000, SampleRate: 44100, BitsPerSample: 16,
						Channels: 2, Samples: 44100 * 200},
				},
			},
			{
				album: catalog.Album{ID: l.demoTape, Collection: demoColl, User: identity.UserID(member[:]),
					Title: "Demo Tape", Artist: "Night Owls", RelDir: "Night Owls/Demo Tape"},
				at: 1700000100000000,
				tracks: []catalog.Track{
					{ID: l.demoOne, RelPath: "Night Owls/Demo Tape/01 Hoot.flac", Disc: 1, Track: 1,
						Title: "Hoot", Artist: "Night Owls", Size: 4410000, SampleRate: 48000, BitsPerSample: 24,
						Channels: 1, Samples: 48000 * 61},
				},
			},
			{
				album: catalog.Album{ID: l.secret, Collection: secretColl, User: identity.UserID(other[:]),
					Title: "Secret Sessions", Artist: "Hidden Band", RelDir: "Hidden Band/Secret Sessions"},
				at: 1700000200000000,
				tracks: []catalog.Track{
					{ID: l.secretOne, RelPath: "Hidden Band/Secret Sessions/01 Whisper.flac", Disc: 1, Track: 1,
						Title: "Whisper", Artist: "Hidden Band", Genre: "Jazz", Artists: []catalog.Credit{ghost, coltrane},
						Size: 1000, SampleRate: 44100, BitsPerSample: 16, Channels: 2, Samples: 44100},
				},
			},
		}
		for i, a := range albums {
			sub := id.New()
			if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
				source, declared_bytes, reserved_bytes, created_at, updated_at)
				VALUES (?, ?, ?, 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1)`, sub, a.album.User, a.album.Collection); err != nil {
				return err
			}
			a.album.Submission = sub
			a.album.Source = "bought"
			a.album.AlbumKey = bytes.Repeat([]byte{byte(i + 1)}, 32)
			a.album.DiscTotal = 1
			a.album.TitleSortKey = catalog.SortKey(a.album.Title, "", nil)
			a.album.ArtistSortKey = catalog.SortKey(a.album.Artist, "", nil)
			if err := catalog.AddAlbum(ctx, tx, a.album, a.at); err != nil {
				return err
			}
			for j, tr := range a.tracks {
				tr.TitleSortKey = catalog.SortKey(tr.Title, "", nil)
				tr.AudioKey = bytes.Repeat([]byte{byte(i*16 + j + 1)}, 16)
				tr.FileHash = bytes.Repeat([]byte{byte(i*16 + j + 1)}, 32)
				if err := catalog.AddTrack(ctx, tx, a.album, tr); err != nil {
					return err
				}
			}
			if err := catalog.FillGenres(ctx, tx, a.album.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("plant the library: %v", err)
	}
	l.coltrane = l.creditOf(t, l.blueTrain)
	l.nightOwls = l.creditOf(t, l.demoTape)
	l.hiddenBand = l.creditOf(t, l.secret)
	l.chambers = l.trackCreditOf(t, l.blueTwo)
	l.ghost = l.trackCreditOf(t, l.secretOne)
	return l
}

// creditOf reads the artist row album's first credit names.
func (l *library) creditOf(t *testing.T, album id.ID) id.ID {
	t.Helper()
	return l.readID(t, `SELECT artist_id FROM album_artists WHERE album_id = ? AND position = 0`, album)
}

// trackCreditOf reads the artist row track's first credit names.
func (l *library) trackCreditOf(t *testing.T, track id.ID) id.ID {
	t.Helper()
	return l.readID(t, `SELECT artist_id FROM track_artists WHERE track_id = ? AND position = 0`, track)
}

func (l *library) readID(t *testing.T, query string, key id.ID) id.ID {
	t.Helper()
	var v id.ID
	if err := l.h.QueryRow(t.Context(), query, key).Scan(&v); err != nil {
		t.Fatalf("%s with %s: %v", query, key, err)
	}
	return v
}

// server is the music API over l, signed in as member.
func (l *library) server() *Server {
	return New(Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Store:         l.h,
		Authenticator: memberAuth{},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})
}

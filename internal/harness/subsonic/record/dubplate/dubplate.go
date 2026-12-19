// Package dubplate starts dubplate's music API in process over a built
// fixture library, so a recording can join dubplate's answers to a session
// the reference servers recorded. No container runs: the library enters a
// temporary store through the catalog's own writes, a member mints an app
// password, and internal/subsonic serves on a loopback port.
package dubplate

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/apppass"
	"github.com/glw907/dubplate/internal/auth"
	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/harness/subsonic/fixture"
	"github.com/glw907/dubplate/internal/harness/subsonic/record"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/opensubsonic"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/subsonic"
)

// source is the name dubplate's answers carry in a session, the name the
// grader gives dubplate.
const source = "dubplate"

// unserved lists the reference kinds dubplate does not serve: it browses
// by tags alone, so getIndexes lists nothing and no folder: reference
// resolves (fork C).
var unserved = []string{"folder:"}

// errTooManyCollections is a recording over more collections than the
// catalog has intake routes.
var errTooManyCollections = errors.New("dubplate serves at most two fixture collections")

// routes are the collections a recording's fixture collections enter, in
// list order. They are the only collections the catalog creates.
var routes = []catalog.Route{catalog.RouteDefault, catalog.RouteUnlisted}

// The names an untagged track is entered under. Admission never meets
// one, since a member names every unlisted album, so these are Navidrome's
// own, which keeps the grade's differences to the ones that matter.
const (
	unknownArtist = "[Unknown Artist]"
	unknownAlbum  = "[Unknown Album]"
)

const (
	username      = "harness"
	clientAddress = "127.0.0.1"
	// passwordCap is the cap in force, a fixed value: the recording makes
	// one app password.
	passwordCap = 10
	// admittedAt is the admission time every album carries, in
	// microseconds, fixed so two recordings enter the same rows.
	admittedAt = 1700000000000000
	// setupWait bounds the writes that enter the library and mint the
	// app password, since every store write needs a deadline.
	setupWait = time.Minute
)

// Config is what [Starter] serves.
type Config struct {
	// Version is the serverVersion dubplate's answers carry.
	Version string
	// Timeout bounds one request to the server.
	Timeout time.Duration
	Logger  *slog.Logger
}

// Starter returns the [record.Starter] that runs dubplate on the built
// collections cfg describes.
func Starter(cfg Config) record.Starter {
	return func(ctx context.Context, built []fixture.BuiltCollection) ([]record.Server, func(), error) {
		return start(ctx, cfg, built)
	}
}

func start(ctx context.Context, cfg Config, built []fixture.BuiltCollection) (_ []record.Server, _ func(), err error) {
	if len(built) > len(routes) {
		return nil, nil, fmt.Errorf("%w: %d given", errTooManyCollections, len(built))
	}
	logger := cmp.Or(cfg.Logger, slog.New(slog.DiscardHandler))
	stateDir, err := os.MkdirTemp("", "dubplate-record-state-")
	if err != nil {
		return nil, nil, fmt.Errorf("create state directory: %w", err)
	}
	var closers []func()
	stop := func() {
		for _, c := range slices.Backward(closers) {
			c()
		}
	}
	closers = append(closers, func() { _ = os.RemoveAll(stateDir) })
	defer func() {
		if err != nil {
			stop()
		}
	}()

	h, err := store.OpenServe(ctx, stateDir, store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: logger,
	})
	if err != nil {
		return nil, nil, err
	}
	closers = append(closers, func() { _ = h.Close() })

	setup, cancel := context.WithTimeout(ctx, setupWait)
	defer cancel()
	admin, err := member.NewRoster(h, nil, time.Now, logger).AddMember(setup,
		member.Member{Address: username + "@example.invalid", DisplayName: "Harness", Username: username, Admin: true},
		identity.LocalActor(username))
	if err != nil {
		return nil, nil, fmt.Errorf("add the member: %w", err)
	}
	libraryRoot := filepath.Join(stateDir, "library")
	if err := enter(setup, h, admin.ID, libraryRoot, built); err != nil {
		return nil, nil, err
	}
	password, verifier, err := mintPassword(setup, h, stateDir, admin, logger)
	if err != nil {
		return nil, nil, err
	}

	passwords := subsonic.NewAppPasswords(verifier, func(*http.Request) string { return clientAddress })
	handler := passwords.Wrap(subsonic.New(subsonic.Config{
		Version:       cfg.Version,
		Store:         h,
		LibraryRoot:   libraryRoot,
		StateDir:      stateDir,
		Send:          func(context.Context, string, string, string) error { return nil },
		Now:           time.Now,
		ClientIP:      func(*http.Request) string { return clientAddress },
		Authenticator: passwords,
		Logger:        logger,
	}))
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", net.JoinHostPort(clientAddress, "0"))
	if err != nil {
		return nil, nil, fmt.Errorf("listen: %w", err)
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	closers = append(closers, func() { _ = srv.Close() })

	client := &opensubsonic.Client{
		BaseURL: "http://" + ln.Addr().String(), User: admin.Username, Password: password,
		ClientName: "dubplate-harness", HTTP: &http.Client{Timeout: cfg.Timeout},
	}
	return []record.Server{{Name: source, Client: client, Unserved: unserved}}, stop, nil
}

// mintPassword makes the app password the recording signs in with, as the
// member themselves would, and returns it with the verifier that checks it.
func mintPassword(ctx context.Context, h *store.Handle, stateDir string, m member.Member, logger *slog.Logger) (string, *apppass.Verifier, error) {
	authDir, err := auth.Open(stateDir)
	if err != nil {
		return "", nil, fmt.Errorf("open the auth leaf: %w", err)
	}
	key, err := apppass.LoadKey(stateDir)
	if err != nil {
		return "", nil, err
	}
	passwords := apppass.New(apppass.Config{
		Store: h, Key: key, Now: time.Now, Logger: logger,
		Cap: func(context.Context) (int, error) { return passwordCap, nil },
	})
	actor := identity.NetworkActor(identity.Identity{Address: m.Address, UserID: m.ID, Username: m.Username,
		Channel: identity.ChannelCookie}, time.Now(), clientAddress)
	made, err := passwords.Create(ctx, actor, "Harness recording")
	if err != nil {
		return "", nil, fmt.Errorf("make the app password: %w", err)
	}
	verifier := apppass.NewVerifier(apppass.VerifierConfig{
		Store: h, Key: key, Epochs: auth.NewEpochStore(authDir, logger),
		Limits: apppass.NewLimits(), Now: time.Now, Logger: logger,
	})
	return made.Password, verifier, nil
}

// enter writes every built collection's albums in one write: each
// collection becomes the next route's collection, its files move under
// that collection's root in libraryRoot, and each album and track is
// entered as admission enters one, owned by owner.
func enter(ctx context.Context, h *store.Handle, owner identity.UserID, libraryRoot string, built []fixture.BuiltCollection) error {
	albums := make([][]album, len(built))
	for i, b := range built {
		var err error
		if albums[i], err = readAlbums(b.Dir); err != nil {
			return fmt.Errorf("collection %q: %w", b.Name, err)
		}
	}
	if err := os.MkdirAll(libraryRoot, 0o755); err != nil {
		return fmt.Errorf("create library root: %w", err)
	}
	return h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		for i, b := range built {
			coll, err := catalog.RouteCollection(ctx, tx, routes[i], member.EarliestAdmin)
			if err != nil {
				return err
			}
			if err := os.Rename(b.Dir, filepath.Join(libraryRoot, coll.String())); err != nil {
				return fmt.Errorf("collection %q: place the library: %w", b.Name, err)
			}
			for _, a := range albums[i] {
				if err := a.add(ctx, tx, coll, owner); err != nil {
					return fmt.Errorf("collection %q, album %s: %w", b.Name, a.dir, err)
				}
			}
		}
		return nil
	})
}

// An album is the tracks of one album artist and title, read from the
// built files.
type album struct {
	dir    string
	tags   tagio.TagSet
	tracks []track
}

type track struct {
	rel  string
	tags tagio.TagSet
	info tagio.StreamInfo
	hash [sha256.Size]byte
	size int64
}

// readAlbums reads every FLAC file under dir and groups the tracks into
// albums by album artist and title, in path order.
func readAlbums(dir string) ([]album, error) {
	var albums []album
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".flac" {
			return err
		}
		c, err := tagio.Parse(p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("read %s: %w", p, err)
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		t := track{rel: filepath.ToSlash(rel), tags: c.Tags(), info: c.StreamInfo, hash: sha256.Sum256(data), size: int64(len(data))}
		artist, title := albumNames(t.tags)
		i := slices.IndexFunc(albums, func(a album) bool {
			aa, at := albumNames(a.tags)
			return aa == artist && at == title
		})
		if i < 0 {
			albums = append(albums, album{tags: t.tags})
			i = len(albums) - 1
		}
		albums[i].tracks = append(albums[i].tracks, t)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the library: %w", err)
	}
	for i := range albums {
		albums[i].dir = commonDir(albums[i].tracks)
	}
	return albums, nil
}

// albumNames returns the artist and title an album is entered under:
// the album artist tag, else the artist tag, and the album tag, with the
// unknown names standing in for absent ones.
func albumNames(t tagio.TagSet) (artist, title string) {
	artist = cmp.Or(deref(t.AlbumArtist), deref(t.Artist), unknownArtist)
	return artist, cmp.Or(deref(t.Album), unknownAlbum)
}

// commonDir returns the deepest directory holding every track, which is
// the album's directory even when its discs sit in subdirectories.
func commonDir(tracks []track) string {
	dir := path.Dir(tracks[0].rel)
	for _, t := range tracks[1:] {
		for dir != "." && !strings.HasPrefix(t.rel, dir+"/") {
			dir = path.Dir(dir)
		}
	}
	return dir
}

// add enters a in tx under its own submission, as admission does.
func (a album) add(ctx context.Context, tx *store.Tx, coll id.ID, owner identity.UserID) error {
	sub := id.New()
	if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
		source, declared_bytes, reserved_bytes, created_at, updated_at)
		VALUES (?, ?, ?, 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1)`, sub, owner, coll); err != nil {
		return fmt.Errorf("write submission: %w", err)
	}
	artist, title := albumNames(a.tags)
	artistSort := cmp.Or(deref(a.tags.AlbumArtistSort), artist)
	discTotal := 1
	for _, t := range a.tracks {
		discTotal = max(discTotal, deref(t.tags.DiscTotal), deref(t.tags.Disc))
	}
	ca := catalog.Album{
		ID: id.New(), Collection: coll, Submission: sub, User: owner, Source: "bought",
		AlbumKey: a.key(), RelDir: a.dir, Title: title, Artist: artist,
		TitleSortKey: catalog.SortKey(title, "", nil), ArtistSortKey: catalog.SortKey(artist, artistSort, nil),
		Year: a.tags.Year, DiscTotal: discTotal,
		ReleaseID: deref(a.tags.MBAlbumID), ReleaseGroupID: deref(a.tags.MBReleaseGroupID),
		Artists: []catalog.Credit{credit(artist, artistSort)},
	}
	if err := catalog.AddAlbum(ctx, tx, ca, admittedAt); err != nil {
		return err
	}
	for i, t := range a.tracks {
		name := cmp.Or(deref(t.tags.Artist), artist)
		var credits []catalog.Credit
		if len(t.tags.Artists) > 0 {
			for _, n := range t.tags.Artists {
				credits = append(credits, credit(n, n))
			}
		} else {
			credits = []catalog.Credit{credit(name, cmp.Or(deref(t.tags.ArtistSort), name))}
		}
		title := cmp.Or(deref(t.tags.Title), strings.TrimSuffix(path.Base(t.rel), ".flac"))
		var genre string
		if len(t.tags.Genres) > 0 {
			genre = t.tags.Genres[0]
		}
		err := catalog.AddTrack(ctx, tx, ca, catalog.Track{
			ID: id.New(), RelPath: t.rel,
			Disc: cmp.Or(deref(t.tags.Disc), 1), Track: cmp.Or(deref(t.tags.Track), i+1), Title: title, Artist: name,
			TitleSortKey: catalog.SortKey(title, "", nil),
			RecordingID:  deref(t.tags.MBTrackID), TrackID: deref(t.tags.MBReleaseTrackID),
			Artists: credits, Genre: genre,
			AudioKey: t.info.MD5[:], FileHash: t.hash[:], Size: t.size,
			SampleRate: int(t.info.SampleRate), BitsPerSample: int(t.info.BitsPerSample),
			Channels: int(t.info.Channels), Samples: int64(t.info.TotalSamples),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// key returns the album's 32-byte key. The gate keys an album by its
// audio alone, but the fixture builds several albums from the same seed
// tones, so the key here also covers the album's names.
func (a album) key() []byte {
	artist, title := albumNames(a.tags)
	b := fmt.Appendf(nil, "%q\t%q\n", artist, title)
	for _, t := range a.tracks {
		b = append(b, t.info.MD5[:]...)
	}
	sum := sha256.Sum256(b)
	return sum[:]
}

// credit returns the credit of an artist with no MusicBrainz id.
func credit(name, sortName string) catalog.Credit {
	return catalog.Credit{Name: name, SortName: sortName, SortKey: catalog.SortKey(name, sortName, nil)}
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

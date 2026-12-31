package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/glw907/dubplate/internal/apppass"
	"github.com/glw907/dubplate/internal/auth"
	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/copies"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/pictures"
	"github.com/glw907/dubplate/internal/serve"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/share"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/subsonic"
	"github.com/glw907/dubplate/internal/volume"
)

// wirePlayback builds the music API's one server and mounts it as the
// rest subtree, so a music app's server address is the public URL. It
// reads no session: the server authenticates each request by its own
// parameters (record 0085), against the members' app passwords. Each
// audio answer is metered, the volume notice's floor is read through acc
// at each answer, and the notice goes to the live admins roster lists.
// Each share's link is built from publicURL, and the share subtree, the
// one route that serves audio with no sign-in, serves what each link
// names, counted in the same meter.
//
// The app password key is loaded once: it seals the app passwords and
// derives each share's token (record 0093). serve has opened the auth
// leaf and loaded the key before it calls wirePlayback, so neither can
// fail here but by a race with the disk. If one does, the server mounts
// refusing every credential, or making and listing no share, and the
// error is logged.
func wirePlayback(routes registrar, h *store.Handle, pics *pictures.Store, cfg *config.Config, acc *settings.Accessor,
	roster *member.Roster, prefix serve.Prefix, publicURL string, send func(ctx context.Context, to, subject, body string) error, clientIP func(*http.Request) string,
	logger *slog.Logger) {
	var authenticator subsonic.Authenticator = subsonic.NoAppPasswords{}
	wrap := func(next http.Handler) http.Handler { return next }
	var shareToken func(id.ID) [16]byte
	key, err := apppass.LoadKey(cfg.StateDir)
	if err != nil {
		logger.Error("playback: music apps cannot sign in, and no share can be made", "error", err)
	} else {
		shareToken = key.ShareToken
		if passwords, err := appPasswordSignIn(h, key, cfg.StateDir, clientIP, logger); err != nil {
			logger.Error("playback: music apps cannot sign in", "error", err)
		} else {
			authenticator, wrap = passwords, passwords.Wrap
		}
	}
	meter := volume.New(volume.Config{
		Store: h, Floor: acc.IntReader(volume.NoticeFloorSetting), Admins: liveAdminAddresses(roster), Send: send,
		Now: time.Now, Logger: logger,
	})
	routes.Register(subsonic.RouteName, wrap(subsonic.New(subsonic.Config{
		Prefix:        prefix.String(),
		Version:       version,
		PublicURL:     publicURL,
		Store:         h,
		Pictures:      musicPictures{pics},
		LibraryRoot:   cfg.LibraryRoot,
		StateDir:      cfg.StateDir,
		Send:          send,
		Now:           time.Now,
		ClientIP:      clientIP,
		Meter:         meter,
		ShareToken:    shareToken,
		Authenticator: authenticator,
		Logger:        logger,
	})))
	routes.Register(share.RouteName, share.NewRoute(share.RouteConfig{
		Store:    h,
		Prefix:   prefix.String(),
		StateDir: cfg.StateDir,
		Picture:  shareCover(pics.SizedForShare),
		Meter:    meter,
		Admins:   liveAdminAddresses(roster),
		Send:     send,
		ClientIP: clientIP,
		Now:      time.Now,
		Logger:   logger,
	}))
}

// musicPictures is the picture store as the music API reads it, a full
// sizing queue answered as [subsonic.ErrPicturesBusy]. The API may not
// import the pictures package, so the wiring translates.
type musicPictures struct{ subsonic.Pictures }

func (p musicPictures) Sized(ctx context.Context, hash []byte, side int) ([]byte, error) {
	data, err := p.Pictures.Sized(ctx, hash, side)
	return data, busyAs(subsonic.ErrPicturesBusy, err)
}

// shareCover is sized as the share route reads it, a full sizing queue
// answered as [share.ErrCoverBusy].
func shareCover(sized func(ctx context.Context, hash []byte, side int) ([]byte, error)) func(context.Context, []byte, int) ([]byte, error) {
	return func(ctx context.Context, hash []byte, side int) ([]byte, error) {
		data, err := sized(ctx, hash, side)
		return data, busyAs(share.ErrCoverBusy, err)
	}
}

// busyAs wraps sentinel around err when err is a full sizing queue, and
// returns any other err unchanged.
func busyAs(sentinel, err error) error {
	if pictures.SizingBusy(err) {
		return fmt.Errorf("%w: %v", sentinel, err)
	}
	return err
}

// appPasswordSignIn builds the Authenticator over the app passwords in
// h, sealed under key, reading each member's revocation epoch from
// stateDir's auth leaf.
func appPasswordSignIn(h *store.Handle, key *apppass.Key, stateDir string, clientIP func(*http.Request) string, logger *slog.Logger) (*subsonic.AppPasswords, error) {
	authDir, err := auth.Open(stateDir)
	if err != nil {
		return nil, fmt.Errorf("open the auth leaf: %w", err)
	}
	verifier := apppass.NewVerifier(apppass.VerifierConfig{
		Store:  h,
		Key:    key,
		Epochs: auth.NewEpochStore(authDir, logger),
		Limits: apppass.NewLimits(),
		Now:    time.Now,
		Logger: logger,
	})
	return subsonic.NewAppPasswords(verifier, clientIP), nil
}

// startCopies runs the lossy copy encoder over the tracks in h, under
// libraryRoot, writing into leaf, until the returned stop is called, and
// stop returns once the encoder has. A stream never waits on it: a track
// without copies yet serves its original.
func startCopies(ctx context.Context, leaf *copies.Leaf, h *store.Handle, libraryRoot string, logger *slog.Logger) (stop func()) {
	e := copies.NewEncoder(copies.EncoderConfig{Leaf: leaf, Store: h, LibraryRoot: libraryRoot, Logger: logger})
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.Run(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}

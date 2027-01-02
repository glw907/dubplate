package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/apppass"
	"github.com/glw907/dubplate/internal/apppass/apppassops"
	"github.com/glw907/dubplate/internal/auth"
	"github.com/glw907/dubplate/internal/catalog/genreops"
	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/copies"
	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/intake/volume"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/notes/notesops"
	"github.com/glw907/dubplate/internal/notify"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/ops/admin"
	"github.com/glw907/dubplate/internal/ops/jobs"
	"github.com/glw907/dubplate/internal/ops/opshttp"
	"github.com/glw907/dubplate/internal/pictures"
	"github.com/glw907/dubplate/internal/playlist"
	"github.com/glw907/dubplate/internal/playlist/playlistops"
	"github.com/glw907/dubplate/internal/queue/queueops"
	"github.com/glw907/dubplate/internal/serve"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/unidecode"
	served "github.com/glw907/dubplate/internal/volume"
)

// newServeShell builds the shell the serve verb runs, owning prefix, and
// returns it as a [server] the caller closes when the shell stops
// serving. Every refusal returns no server, and none opens a listener.
func newServeShell(ctx context.Context, environ []string, reg *config.Registry, prefix serve.Prefix, bindAddrs []netip.Addr, cfg *config.Config, logger *slog.Logger) (_ *server, err error) {
	proxyConfig, err := serve.ParseTrustedProxy(cfg)
	if err != nil {
		return nil, err
	}
	allowlist, err := intake.Allowlist(environ)
	if err != nil {
		return nil, err
	}
	// Intake's startup check refuses before the store opens.
	if err := volume.Check(volume.Stat(cfg.WallValue(intake.StagingKey)), volume.Stat(cfg.LibraryRoot)); err != nil {
		return nil, fmt.Errorf("startup check: %w", err)
	}
	h, err := openServeStore(ctx, environ, reg, cfg, logger)
	if err != nil {
		return nil, err
	}
	var in *intake.Intake
	defer func() {
		if err == nil {
			return
		}
		if in != nil {
			err = errors.Join(err, in.Close())
		}
		err = errors.Join(err, h.Close())
	}()
	// Deployed, the unit's sandbox grants only leaves that already exist,
	// so a pictures or copies leaf deploy.sh never made refuses here.
	pics, err := pictures.Open(cfg.StateDir, h, time.Now)
	if err != nil {
		return nil, err
	}
	copiesLeaf, err := copies.Open(cfg.StateDir)
	if err != nil {
		return nil, err
	}
	// The seed applies before anything reads a setting.
	if err := applySettingsSeed(ctx, h, reg, environ, logger); err != nil {
		return nil, err
	}
	acc := settings.NewAccessor(h, reg)
	authConfig, err := auth.ConfigFrom(cfg, acc)
	if err != nil {
		return nil, err
	}
	// The rate limits are read once and change at the next start; every
	// other auth setting is read from the store at each use.
	limits, err := auth.ReadLimits(ctx, acc)
	if err != nil {
		return nil, err
	}
	shell := serve.NewShell(prefix, proxyConfig, logger)
	routes := mountRoutes(shell)
	if sendsHSTS(authConfig.PublicOrigin) {
		shell.EnableHSTS()
	}

	authDir, err := auth.Open(cfg.StateDir)
	if err != nil {
		return nil, err
	}
	nonces, _, err := auth.OpenNonceStore(ctx, authDir, authConfig.NonceRetention, time.Now())
	if err != nil {
		return nil, err
	}
	epoch := auth.NewEpochStore(authDir, shell.Logger())

	roster := member.NewRoster(h, epoch, time.Now, shell.Logger())

	limiter := auth.NewLimiter(limits)

	mailer, err := notify.New(cfg)
	if err != nil {
		return nil, err
	}

	verifier := auth.NewMagicLinkVerifier(roster, epoch, authConfig)

	// The shell's strip reads the same proxy class, so the peer whose
	// forwarded headers survive is the one whose header names the client.
	clientIP := func(r *http.Request) string { return serve.ClientIP(r, proxyConfig) }
	handlers := auth.NewHandlers(auth.HandlersConfig{
		Config:   authConfig,
		Roster:   roster,
		Nonces:   nonces,
		Epoch:    epoch,
		Limiter:  limiter,
		Send:     mailer.Send,
		ClientIP: clientIP,
		Now:      time.Now,
		Logger:   shell.Logger(),
		Prefix:   prefix.String(),
	})

	registerAuthRoutes(routes, handlers)

	adminConfig := auth.VerifyConfig{
		Verifier: verifier,
		ClientIP: clientIP,
		Now:      time.Now,
		Logger:   shell.Logger(),
	}
	// The probe mounts like every route, so the request it counts is one
	// the strip has already cleared.
	routes.Register(serve.ProbeRouteName, serve.NewProbeRoute(prefix, bindAddrs, proxyConfig))

	adminService := admin.New(admin.Config{
		Store: h, Registry: reg, Environ: environ, Roster: roster,
		Settings: acc,
		Send:     mailer.Send, Now: time.Now, Logger: shell.Logger(),
	})
	probe, err := newProbeWiring(cfg.StateDir)
	if err != nil {
		return nil, err
	}
	in, err = newIntake(ctx, h, cfg, acc, allowlist, roster, mailer.Send, probe.probe(), pics.AdmissionCover, adminService.RequireFresh, shell.Logger())
	if err != nil {
		return nil, err
	}
	waiting, err := pageURL(authConfig.PublicOrigin, prefix, "waiting")
	if err != nil {
		return nil, err
	}
	in.SetWaitingURL(waiting)
	upload, err := pageURL(authConfig.PublicOrigin, prefix, "upload")
	if err != nil {
		return nil, err
	}
	in.SetUploadURL(upload)
	// The key loads after auth.Open, which makes the leaf it lives in.
	passwordKey, err := apppass.LoadKey(cfg.StateDir)
	if err != nil {
		return nil, err
	}
	passwords := apppass.New(apppass.Config{
		Store: h, Key: passwordKey, Cap: acc.IntReader(apppass.CapSetting), Now: time.Now, Logger: shell.Logger(),
	})
	// Only a trusted proxy's report names each client, so only then does
	// the admin's list count the addresses an app password signs in from.
	passwordOps := apppassops.New(passwords, proxyConfig.Trusted())
	playlistOps := playlistops.New(h, playlist.New(playlist.Config{Store: h, Now: time.Now}))
	noteOps := notesops.New(h, time.Now)
	queueOps := queueops.New(h, in.Hold, time.Now)
	intakeOps := in.Service()
	apiMount, err := opshttp.NewMount(adminService, intakeOps, pics.Service(intakeOps, cfg.WallValue(intake.StagingKey), shell.Logger()),
		passwordOps, passwordOps, servedVolume{h: h}, playlistOps, noteOps, noteOps, queueOps, intakeOps, genreops.New(h), prefix, apiVerifier(adminConfig), adminConfig.Logger)
	if err != nil {
		return nil, err
	}
	routes.Register(apiRouteName, apiMount)
	// tusd logs through golang.org/x/exp/slog, which the shell's logger
	// cannot fill, so its warnings go to stderr as JSON.
	tusMount, err := in.TusMount(intake.TusConfig{
		Prefix:    prefix.String(),
		PublicURL: authConfig.PublicOrigin,
		Verify:    tusVerifier(adminConfig),
		TusLog:    os.Stderr,
	})
	if err != nil {
		return nil, err
	}

	webRoutes, err := newWebRoutes(environ, prefix, cfg.SiteName, cfg.StateDir, shell.Logger(), webBuild)
	if err != nil {
		return nil, err
	}
	// An unclaimed path and the admin gate's refusal answer the one
	// not-found document.
	shell.SetNotFound(webRoutes.NotFound)
	registerWebRoutes(routes, webRoutes)
	registerAdminRoutes(routes, webRoutes, adminConfig)
	registerMemberRoutes(shell, routes, webRoutes, prefix.String(), adminConfig)
	registerPictureRoutes(routes, pics, prefix.String(), adminConfig)
	wirePlayback(routes, h, pics, cfg, acc, roster, prefix, authConfig.PublicOrigin, mailer.Send, clientIP, shell.Logger())

	// Intake starts last, once nothing else can refuse, because it holds
	// its lease until Close.
	if err := in.Start(ctx); err != nil {
		return nil, err
	}
	routes.Register(tusRouteName, tusMount)
	stopFill := startFill(ctx, pics, cfg.WallValue(intake.StagingKey), probe.client, shell.Logger())
	stopCopies := startCopies(ctx, copiesLeaf, h, cfg.LibraryRoot, shell.Logger())
	stopPrune := startPrune(ctx, h, time.Now, shell.Logger())

	sweepCtx, stopSweep := context.WithCancel(ctx)
	nonceSweepDone := make(chan struct{})
	go func() {
		defer close(nonceSweepDone)
		sweepNonces(sweepCtx, nonces, shell.Logger())
	}()
	// The first sweep finishes before the build returns, so its log line
	// never lands beside a caller reading the log.
	epoch.SweepSignOuts(time.Now(), shell.Logger())
	signOutSweepDone := make(chan struct{})
	go func() {
		defer close(signOutSweepDone)
		sweepSignOuts(sweepCtx, epoch, shell.Logger())
	}()
	return &server{shell: shell, store: h, intake: in, stopAuthSweeps: stopSweep, nonceSweepDone: nonceSweepDone, signOutSweepDone: signOutSweepDone, stopFill: stopFill, stopCopies: stopCopies, stopPrune: stopPrune}, nil
}

// A server is what newServeShell builds: the shell, the store it holds
// open, intake, whose work runs against that store, the one stop for the
// nonce and sign-out sweeps and a done channel for each, which closes
// once that sweep has returned, the cover fill's stop, which returns once
// the fill has, the copy encoder's, which returns once the encoder has,
// and the history prune's, which returns once the prune has.
type server struct {
	shell            *serve.Shell
	store            *store.Handle
	intake           *intake.Intake
	stopAuthSweeps   context.CancelFunc
	nonceSweepDone   <-chan struct{}
	signOutSweepDone <-chan struct{}
	stopFill         func()
	stopCopies       func()
	stopPrune        func()
}

// Close tears the build down in the one safe order: the nonce and sign-out
// sweeps, the cover fill, the copy encoder, and the history prune are
// stopped and waited for, intake's context is cancelled and its workers
// and sweep waited for, then its lease is released, and only then is the
// store closed, so no sweep, verdict, cleanup, cover write, or prune
// outlives Close.
func (s *server) Close() error {
	s.stopAuthSweeps()
	<-s.nonceSweepDone
	<-s.signOutSweepDone
	s.stopFill()
	s.stopCopies()
	s.stopPrune()
	return errors.Join(s.intake.Close(), s.store.Close())
}

// openServeStore opens the dubplate store for serve: it reads the
// store's thresholds, decides the keep from the facts [store.Inspect]
// reads, and calls [store.OpenServe]. A refusal at any step returns no
// handle.
func openServeStore(ctx context.Context, environ []string, reg *config.Registry, cfg *config.Config, logger *slog.Logger) (*store.Handle, error) {
	busyTimeout, err := store.BusyTimeout(environ)
	if err != nil {
		return nil, err
	}
	migrationWait, err := store.MigrationWait(environ)
	if err != nil {
		return nil, err
	}
	var stored settings.Facts
	report := store.Inspect(ctx, store.InspectOptions{
		StateDir:    cfg.StateDir,
		BusyTimeout: busyTimeout,
		Readers:     []store.Reader{stored.Reader()},
	})
	keep, err := localSnapshotKeep(report, stored, environ, reg)
	if err != nil {
		return nil, err
	}
	h, err := store.OpenServe(ctx, cfg.StateDir, store.ServeOptions{
		BusyTimeout:   busyTimeout,
		MigrationWait: migrationWait,
		Keep:          keep,
		Logger:        logger,
	})
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}
	return h, nil
}

// localSnapshotKeep decides [store.ServeOptions.Keep] before serve
// opens the store, from report, the settings facts f its inspection
// read, and reg's keep setting. A stored keep row within its bounds is
// the keep, even when the environment names another value, which the
// seed applies after the migration. Out of bounds, the seed's healed
// value is the keep, or its refusal is returned. With no keep row or no
// facts, the default is the keep.
//
// An older store whose seed evaluation refuses anything is refused,
// before the migration moves it past the binary a rollback would run.
func localSnapshotKeep(report store.Report, f settings.Facts, environ []string, reg *config.Registry) (int, error) {
	setting, ok := reg.Setting(store.LocalSnapshotKeepSetting.Key)
	if !ok {
		return 0, fmt.Errorf("%s: not a registered setting", store.LocalSnapshotKeepSetting.Key)
	}
	keep, err := strconv.Atoi(setting.Default)
	if err != nil {
		return 0, fmt.Errorf("%s: default %q: %w", setting.Key, setting.Default, err)
	}
	facts, ok := settings.SeedFacts(report, f)
	if !ok || report.State == store.StateAbsent {
		return keep, nil
	}

	ev := settings.EvaluateFacts(reg, environ, facts)
	if report.State == store.StateOlder && ev.Err != nil {
		return 0, olderStoreRefusal(ev)
	}
	for _, o := range ev.Outcomes {
		if o.Key != setting.Key || o.Stored == nil {
			continue
		}
		if setting.Validate(o.Stored.Value) == nil {
			return strconv.Atoi(o.Stored.Value)
		}
		if o.Err != nil {
			return 0, o.Err
		}
		return strconv.Atoi(o.Value)
	}
	return keep, nil
}

// olderStoreRefusal is ev's refusal of an older store. This binary
// cannot write an older store, so settings reset cannot clear an
// administrator's row it refuses over; when any refusing key holds
// one, the error names the recovery that can: the previous release's
// own settings reset, then the upgrade.
func olderStoreRefusal(ev settings.Evaluation) error {
	var keys []string
	for _, o := range ev.Outcomes {
		if o.Err != nil && o.Stored != nil && o.Stored.Source == settings.SourceAdmin {
			keys = append(keys, o.Key)
		}
	}
	if len(keys) == 0 {
		return ev.Err
	}
	return fmt.Errorf("%w; this store is older than this binary, which cannot write it: redeploy the previous release, run its settings reset for %s, then upgrade",
		ev.Err, strings.Join(keys, ", "))
}

// applySettingsSeed applies the environment seed rule to the store h
// holds, so every setting row serve reads from here on already agrees
// with the environment. A refusal returns the joined refusal and
// changes nothing; the caller then starts no listener.
func applySettingsSeed(ctx context.Context, h *store.Handle, reg *config.Registry, environ []string, logger *slog.Logger) error {
	ctx, cancel := context.WithTimeout(ctx, storeWait)
	defer cancel()
	if err := settings.Apply(ctx, h, reg, environ, time.Now(), logger); err != nil {
		return fmt.Errorf("apply settings seed: %w", err)
	}
	return nil
}

// sendsHSTS reports whether the shell sends Strict-Transport-Security
// for publicURL, the URL browsers reach the server at: only when it is
// https on a host [auth.IsLoopbackHost] does not match. The request's own
// scheme is no input, since the server speaks plain HTTP to whatever
// fronts it. A loopback host is excluded because RFC 6797 section 8.3
// matches a known HSTS host by name alone, so one response from
// https://localhost would force https on every localhost port in that
// browser for a year.
func sendsHSTS(publicURL string) bool {
	u, err := url.Parse(publicURL)
	if err != nil {
		return false
	}
	return u.Scheme == "https" && !auth.IsLoopbackHost(u.Hostname())
}

// sweepNonces runs the nonce sweep every [auth.SweepInterval] and
// returns when ctx is canceled.
func sweepNonces(ctx context.Context, nonces *auth.NonceStore, logger *slog.Logger) {
	ticker := time.NewTicker(auth.SweepInterval)
	defer ticker.Stop()
	nonces.RunSweep(ctx, ticker.C, time.Now, logger)
}

// sweepSignOuts runs the sign-out sweep every [auth.SweepInterval] and
// returns when ctx is canceled.
func sweepSignOuts(ctx context.Context, epoch *auth.EpochStore, logger *slog.Logger) {
	ticker := time.NewTicker(auth.SweepInterval)
	defer ticker.Stop()
	epoch.RunSignOutSweep(ctx, ticker.C, time.Now, logger)
}

// apiVerifier admits a request whose session verifies as any member,
// building the actor from the session's anchor, never its issue time: a
// refresh moves the issue time, and staying signed in must never renew
// the freshness the re-authentication gate reads. It logs one record
// per admitted request, naming the username under the "principal" key
// because the actor carries the durable id.
func apiVerifier(cfg auth.VerifyConfig) opshttp.Verifier {
	return func(w http.ResponseWriter, r *http.Request) (identity.Actor, ops.Privilege, error) {
		v, err := auth.VerifyRequest(cfg, w, r)
		if err != nil {
			return identity.Actor{}, 0, err
		}
		clientIP := cfg.ClientIP(r)
		actor := identity.NetworkActor(v.Identity, v.Session.AnchoredAt, clientIP)
		privilege := ops.PrivilegeMember
		if v.Admin {
			privilege = ops.PrivilegeAdmin
		}
		cfg.Logger.Info("api request admitted",
			"op", path.Base(r.URL.Path), "actor", actor.String(), "principal", v.Identity.Username,
			"channel", v.Identity.Channel.String(), "client_ip", clientIP)
		return actor, privilege, nil
	}
}

// newIntake builds the server's intake over h for the staging directory
// and library root cfg names: its limits and windows read through acc at each use, its
// sweep interval and worker count read once here, its stall mail sent
// through send to the live admins roster lists, its albums matched
// through probe, and each album's cover read through cover, the pictures
// store's reader. fresh is its check that an admin signed in recently,
// nil for an intake that serves no operations. It admits each accepted
// album into the library. Its worker reads its queue often while a
// folder-admit run is open.
func newIntake(ctx context.Context, h *store.Handle, cfg *config.Config, acc *settings.Accessor, allowlist []string,
	roster *member.Roster, send func(ctx context.Context, to, subject, body string) error, probe intake.Probe,
	cover func(context.Context, id.ID, string) (intake.Cover, error),
	fresh func(context.Context, identity.Actor) error, logger *slog.Logger) (*intake.Intake, error) {
	intakeSettings, err := intake.SettingsFrom(ctx, acc, allowlist)
	if err != nil {
		return nil, err
	}
	return intake.New(intake.Config{
		Store: h, Log: logger, Staging: cfg.WallValue(intake.StagingKey), Library: cfg.LibraryRoot, Now: time.Now,
		EarliestAdmin: member.EarliestAdmin,
		Settings:      intakeSettings,
		Admins:        liveAdminAddresses(roster),
		Send:          send,
		SiteName:      cfg.SiteName,
		Probe:         probe,
		Cover:         cover,
		RunOpen:       jobs.FolderAdmitOpen(h),
		RequireFresh:  fresh,
	})
}

// probeDeadline bounds one album's match probe: at most 13 requests an
// album across eight workers is 104 seconds at MusicBrainz's one request
// a second, and one run of retries adds 31.
const probeDeadline = 180 * time.Second

// mbUserAgent identifies the server to MusicBrainz in its documented
// form, naming the project as beets does.
const mbUserAgent = "dubplate/%s ( https://github.com/glw907/dubplate )"

// probeWiring is the match probe as serve builds it: the process's one
// paced MusicBrainz client, the config it was built from, and the
// tunables every probe scores under. unavailable is why no probe can
// run, when the transliteration table is missing or invalid.
type probeWiring struct {
	clientConfig musicbrainz.ClientConfig
	client       *musicbrainz.Client
	tunables     matcher.Tunables
	unavailable  error
}

// newProbeWiring builds the probe for the state directory stateDir. A
// missing or invalid transliteration table refuses nothing: serve
// starts, and each probe answers match_unavailable until the table is
// installed and serve restarts.
func newProbeWiring(stateDir string) (probeWiring, error) {
	w := probeWiring{clientConfig: musicbrainz.ClientConfig{
		UserAgent: fmt.Sprintf(mbUserAgent, version),
		Now:       time.Now,
		Interval:  time.Second,
	}}
	var err error
	if w.client, err = musicbrainz.NewClient(w.clientConfig); err != nil {
		return probeWiring{}, err
	}
	// Quiet is beets' import.quiet: only a quiet import applies a strong
	// match without asking.
	w.tunables = matcher.DefaultTunables()
	w.tunables.Quiet = true
	table, err := unidecode.Load(stateDir)
	if err != nil {
		w.unavailable = fmt.Errorf("load the transliteration table: %w; run dubplate-server unidecode install, then restart", err)
		return w, nil
	}
	w.tunables.Transliterate = table.Lookup
	if err := w.tunables.Validate(); err != nil {
		return probeWiring{}, fmt.Errorf("matcher settings: %w", err)
	}
	return w, nil
}

// probe is the intake's probe over w.
func (w probeWiring) probe() intake.Probe {
	return intake.Probe{Client: w.client, Tunables: w.tunables, Unavailable: w.unavailable, Deadline: probeDeadline}
}

// pageURL is the address of the web app's page, on the server members
// reach at publicOrigin with the shell under prefix.
func pageURL(publicOrigin string, prefix serve.Prefix, page string) (string, error) {
	u, err := url.JoinPath(publicOrigin, prefix.String(), page)
	if err != nil {
		return "", fmt.Errorf("address of the %s page: %w", page, err)
	}
	return u, nil
}

// liveAdminAddresses reads the recipients of a stall mail and an ask's
// mail from roster at each call: every live member holding the admin
// flag, as the sensitive-change notice reads them, so a demoted or
// removed admin hears nothing.
func liveAdminAddresses(roster *member.Roster) func(context.Context) ([]string, error) {
	return func(ctx context.Context) ([]string, error) {
		members, err := roster.List(ctx)
		if err != nil {
			return nil, err
		}
		var admins []string
		for _, m := range members {
			if m.Admin {
				admins = append(admins, m.Address)
			}
		}
		return admins, nil
	}
}

// tusVerifier admits a tus request whose session verifies as any
// member, through the same check the API's verifier makes. A request
// signed out wraps [ops.CodeUnauthenticated], which the mount answers
// 401; any other failure is logged here and answers 500.
func tusVerifier(cfg auth.VerifyConfig) intake.Verifier {
	return func(w http.ResponseWriter, r *http.Request) (identity.UserID, error) {
		v, err := auth.VerifyRequest(cfg, w, r)
		switch {
		case errors.Is(err, ops.CodeUnauthenticated):
			return identity.UserID{}, err
		case err != nil:
			cfg.Logger.Error("tus request could not verify its session", "error", err)
			return identity.UserID{}, err
		}
		return v.Identity.UserID, nil
	}
}

// servedVolume answers served_volume from h's served rows, read at each
// call. The volume package sits below the music API, which may not reach
// the operation vocabulary, so the conversion to wire rows lives here.
type servedVolume struct {
	h *store.Handle
}

func (v servedVolume) ServedVolume(ctx context.Context, _ identity.Actor, _ ops.ServedVolumeRequest) (ops.ServedVolumeResponse, error) {
	t, err := served.ReadTotals(ctx, v.h, time.Now())
	if err != nil {
		return ops.ServedVolumeResponse{}, err
	}
	// A JSON client reads an empty list, never null, when nothing was
	// sent.
	resp := ops.ServedVolumeResponse{Rows: make([]ops.VolumeRow, 0, len(t.Rows)), WeekStreams: t.WeekStreams}
	for _, r := range t.Rows {
		resp.Rows = append(resp.Rows, ops.VolumeRow(r))
	}
	return resp, nil
}

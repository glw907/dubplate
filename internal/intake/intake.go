// Package intake takes member uploads into the server. It holds the
// submissions, the two collections the server writes for them, and the
// rules that move one from upload to admission; the tus mount that
// receives the bytes into staging; the worker that runs the gate over
// each submission and commits its verdict; and the startup pass and
// sweep that keep staging and the rows in step, with expiry, stall
// mail, and cleanup.
package intake

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
	"github.com/tus/tusd/v2/pkg/memorylocker"
)

// leaseKind names the kind lease that makes one process staging's owner.
const leaseKind = "intake"

// Config is what [New] needs from the binary's wiring.
type Config struct {
	Store *store.Handle
	Log   *slog.Logger
	// Staging is the staging directory: tusd's uploads under tus/, each
	// archive's extracted members under submissions/<id>/x/, and each
	// album admission builds under admit/<id>/.
	Staging string
	// Library is the library root each collection's root lies under, on
	// staging's file system. Empty, nothing is admitted: accepted albums
	// wait.
	Library string
	Now     func() time.Time
	// EarliestAdmin names the member who owns a collection the server
	// creates, and reports false when no live admin exists. It must not be
	// nil. The binary passes the roster's; intake does not import auth.
	EarliestAdmin func(context.Context, *store.Tx) (identity.UserID, bool, error)
	// Settings are the intake settings in force, from [SettingsFrom].
	Settings Settings
	// Admins reads the addresses of the live admins a stall mail or an
	// ask's mail goes to, at each mail, so an admin removed meanwhile
	// hears nothing.
	Admins func(ctx context.Context) ([]string, error)
	// Send mails one address.
	Send func(ctx context.Context, to, subject, body string) error
	// WaitingURL is the address of the page that lists what waits for an
	// admin, which an ask's mail and a stopped album's link to.
	WaitingURL string
	// UploadURL is the address of Add music, which a hand-back's mail
	// links to.
	UploadURL string
	// SiteName is what the group calls itself, which a stopped album's
	// mail names.
	SiteName string
	// Probe matches each album that passed the gate. With no Client, each
	// probe answers match_unavailable.
	Probe Probe
	// Cover reads what the library holds of accepted submission sub's
	// cover, keyed by its release id, or by sub when release is empty.
	// The binary passes the pictures store's; intake does not import
	// pictures, which imports it. Nil, albums are admitted with no cover.
	Cover func(ctx context.Context, sub id.ID, release string) (Cover, error)
	// RunOpen reports whether a folder-admit run's job is open, so the
	// worker reads its queue every 2 seconds while one is. The binary
	// passes the job runner's reader; nil, the worker waits for a poke
	// or the sweep alone.
	RunOpen func(ctx context.Context) (bool, error)
	// RequireFresh refuses an actor who has not signed in recently, for
	// the operations that delete or rewrite files. The binary passes the
	// admin service's.
	RequireFresh func(ctx context.Context, actor identity.Actor) error
}

// windows are the sweep's windows.
type windows struct {
	// resume is how long an upload may sit idle before it expires. A
	// tus upload no row names waits as long before it goes.
	resume time.Duration
	// hold is how long a held upload waits before it expires.
	hold time.Duration
	// stallAfter is how long a check may run before the admins hear.
	stallAfter time.Duration
}

// An Intake is the server's one intake. The tus mount, the [Service], the
// checking workers, and the sweep share its writer, so a receipt or a
// retry wakes the worker that checks it, and its tus locker, so
// cleanup takes the lock tusd holds an upload under before removing it.
type Intake struct {
	cfg    Config
	subs   *submissions
	root   *os.Root
	locker *memorylocker.MemoryLocker
	// failures is the backstop's count, which a restart resets.
	failures commitFailures
	turns    checkTurns
	// settling is held by each write that can end an open journal entry
	// (see settleEntry).
	settling sync.Mutex

	lease  *store.KindLease
	cancel context.CancelFunc
	done   sync.WaitGroup
}

// New returns the intake over cfg, holding the staging directory open
// until [Intake.Close]. It starts nothing.
func New(cfg Config) (*Intake, error) {
	root, err := os.OpenRoot(cfg.Staging)
	if err != nil {
		return nil, fmt.Errorf("open staging: %w", err)
	}
	return &Intake{
		cfg:    cfg,
		subs:   newSubmissions(cfg.Store, cfg.Log, cfg.Staging, cfg.Now, cfg.EarliestAdmin),
		root:   root,
		locker: memorylocker.New(),
	}, nil
}

// Service returns the submission and repair operations.
func (in *Intake) Service() *Service {
	return &Service{in: in, subs: in.subs, limits: in.cfg.Settings.limits}
}

// Hold reads how long a held upload waits before it expires, the value
// in force at each call.
func (in *Intake) Hold(ctx context.Context) (time.Duration, error) {
	w, err := in.cfg.Settings.windows(ctx)
	return w.hold, err
}

// TusMount returns the handler for the shell's subtree tus, which takes
// uploads into staging's tus directory for the submissions the store
// holds. The shell hands it the full path, prefix included.
func (in *Intake) TusMount(cfg TusConfig) (http.Handler, error) {
	return newTusMount(in.subs, in.locker, in.cfg.Settings.floor, cfg)
}

// Start takes the intake lease, runs the startup pass under it, and
// starts the checking workers and the sweep, which run until ctx ends
// or [Intake.Close]. A lease another process holds refuses the start
// with an error wrapping [store.ErrLeaseBusy] that names the holder,
// before any recovery runs. Start holds the lease until Close.
func (in *Intake) Start(ctx context.Context) error {
	lease, err := in.cfg.Store.TakeKindLease(leaseKind)
	if err != nil {
		return fmt.Errorf("intake: %w", err)
	}
	if err := in.startup(ctx); err != nil {
		return errors.Join(fmt.Errorf("intake startup pass: %w", err), lease.Release())
	}
	in.lease = lease
	ctx, in.cancel = context.WithCancel(ctx)
	in.done.Go(func() { in.work(ctx) })
	in.done.Go(func() { in.sweepEvery(ctx) })
	if in.cfg.Library != "" {
		in.done.Go(func() { in.admitEvery(ctx) })
	}
	return nil
}

// Close stops the workers and the sweep and waits for both to return,
// so no check commits and no cleanup removes after it, then releases
// the lease and the staging directory. The caller closes the store
// after it.
func (in *Intake) Close() error {
	var err error
	if in.cancel != nil {
		in.cancel()
		in.done.Wait()
		err = in.lease.Release()
	}
	return errors.Join(err, in.root.Close())
}

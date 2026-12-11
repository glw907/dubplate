package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/glw907/dubplate/internal/pictures"
	"github.com/glw907/dubplate/internal/store"
)

// The points in a restore at which stepHook runs, each after the step
// it names.
const (
	stepOpened        = "opened"         // the lock taken and the snapshot chosen
	stepStaged        = "staged"         // the incoming store staged and verified
	stepQuiesced      = "quiesced"       // the current store settled
	stepRecorded      = "recorded"       // the restore-intent record written
	stepSetAside      = "set-aside"      // the current store set aside
	stepSwapped       = "swapped"        // the incoming store in db/, every rename synced
	stepReferenced    = "referenced"     // the backup reference rewritten
	stepLibraryOwed   = "library-owed"   // the record owing the library copy
	stepLibraryCopied = "library-copied" // the library copied, the pictures not yet
	stepCopied        = "copied"         // the library and the pictures copied
	stepReconcileOwed = "reconcile-owed" // the record owing the report, or owing serve
	stepReported      = "reported"       // the report written
)

// stepHook runs after each step of a restore, given the step's name. It
// does nothing in production; a test sets it to kill a re-executed
// test binary at one step, so every crash the tests prove is a real
// process death.
var stepHook = func(string) {}

// A RestoreConfig is one restore's inputs. Exactly one of Snapshot,
// FromFile, and Resume is set.
type RestoreConfig struct {
	// StateDir holds the store leaf.
	StateDir string

	// BusyTimeout bounds how long a statement waits on a SQLite lock.
	BusyTimeout time.Duration

	// Now returns the current time, which stamps a new restore; a
	// resume keeps its record's stamp. It must not be nil.
	Now func() time.Time

	// Snapshot is the stamp of the snapshot to fetch from Remote, or
	// "latest" for the newest one there.
	Snapshot string

	// Older permits a Snapshot other than the latest. It never
	// combines with Library.
	Older bool

	// FromFile is a local store file to restore from.
	FromFile string

	// Resume continues the restore the leaf's restore-intent record
	// names, from the remote and library root the record names.
	Resume bool

	// DiscardCurrent moves a current store that cannot be opened aside,
	// unopened, where a restore would otherwise refuse it. It never
	// combines with Resume.
	DiscardCurrent bool

	// Remote is the backup remote, name:path as rclone reads it, that a
	// Snapshot restore reads.
	Remote string

	// Library also restores the library tree, from Remote's library/
	// into LibraryRoot, which must exist and, unless IntoNonempty is
	// set, be empty but for a lost+found directory. It needs Snapshot.
	Library bool

	// LibraryRoot is the library root. Without Library, the
	// reconciliation report still reads the tree under it.
	LibraryRoot string

	// IntoNonempty permits a Library restore into a root that holds
	// files. A local file the copy replaces is moved into the sibling
	// directory <root>.restore-displaced-<stamp>, never deleted. A
	// resumed copy displaces the same way whether or not it is set.
	IntoNonempty bool

	// Out receives what the restore reports to the operator.
	Out io.Writer

	// Logger receives the store's warnings.
	Logger *slog.Logger
}

// validate refuses a combination of sources and flags a restore cannot
// run.
func (c RestoreConfig) validate() error {
	n := 0
	for _, set := range []bool{c.Snapshot != "", c.FromFile != "", c.Resume} {
		if set {
			n++
		}
	}
	switch {
	case n != 1:
		return errors.New("name exactly one of a snapshot, a file, or a resume")
	case c.Older && c.Snapshot == "":
		return errors.New("--older applies only to a snapshot")
	case c.Older && c.Library:
		return errors.New("--older never combines with --library: the library on the remote is the latest backup's")
	case c.Library && c.Snapshot == "":
		return errors.New("--library needs a snapshot from the remote the library is on")
	case c.DiscardCurrent && c.Resume:
		return errors.New("--discard-current never combines with --resume")
	case c.IntoNonempty && !c.Library:
		return errors.New("--into-nonempty applies only to --library")
	}
	return nil
}

// Restore restores the store under cfg.StateDir, and with cfg.Library
// its library tree, from a remote snapshot or a local file, or resumes
// a restore a crash or a cancel interrupted.
//
// A new restore stages and verifies the incoming store, settles the
// current one, and writes a restore-intent record before it renames any
// file; from then on every writing open refuses the leaf until the
// restore finishes. It then swaps the incoming store into db/, keeping
// the current one as a pre-restore copy, rewrites the backup reference
// to name a restored remote snapshot, copies the library, and writes
// the reconciliation report. A restored store older than this binary is
// left for serve, which migrates it, to finish; Restore then reports
// that serve must start.
//
// A resume takes up from the step the record owes, from the source and
// library root the record names: it never fetches again once the record
// exists, and it judges every version against this binary rather than
// the record. A resume refuses a record that only serve can finish.
//
// A canceled ctx stops the restore at the step it reached, and no
// state is recorded after the cancel.
func Restore(ctx context.Context, cfg RestoreConfig) (err error) {
	if err := cfg.validate(); err != nil {
		return err
	}
	var remote remotePath
	if cfg.Snapshot != "" {
		if remote, err = parseRemote(cfg.Remote); err != nil {
			return fmt.Errorf("restore: %w", err)
		}
	}
	var root string
	if cfg.Library {
		if root, err = resolveRoot(cfg.LibraryRoot); err != nil {
			return fmt.Errorf("restore: %w", err)
		}
	}

	sess, err := store.OpenRestore(cfg.StateDir, store.RestoreOptions{
		BusyTimeout: cfg.BusyTimeout,
		Now:         cfg.Now(),
		Resume:      cfg.Resume,
		FromFile:    cfg.FromFile,
		Logger:      cfg.Logger,
	})
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	defer func() { err = errors.Join(err, sess.Close()) }()

	r := restorer{sess: sess, out: cfg.Out, resumed: cfg.Resume, root: cfg.LibraryRoot, pictures: pictures.Dir(cfg.StateDir)}
	if cfg.Resume {
		return r.resume(ctx)
	}
	if cfg.Library {
		if err := checkRoot(root, displacedPath(root, sess.Stamp()), cfg.IntoNonempty); err != nil {
			return err
		}
	}
	in, err := r.stage(ctx, cfg, remote, root)
	if err != nil {
		return err
	}
	in.LibraryRoot, in.IntoNonempty = root, cfg.IntoNonempty
	return r.record(ctx, cfg.DiscardCurrent, in)
}

// A restorer runs a restore's steps on its session.
type restorer struct {
	sess *store.RestoreSession
	out  io.Writer

	// resumed is set when the restore takes up a record an earlier run
	// wrote.
	resumed bool

	// root is the configured library root, which the report reads when
	// the restore owes no library half.
	root string

	// pictures is the pictures leaf the library step copies the
	// remote's pictures/ into. It comes from the state directory, so
	// the record carries no state for it.
	pictures string
}

// rclone returns a transport whose rclone inherits the session's
// exclusive store lock, so a transfer that outlives the restore keeps
// every other writer out until it exits.
func (r restorer) rclone() (transport, error) {
	t, err := newTransport(r.sess.DupFiles)
	if err != nil {
		return transport{}, fmt.Errorf("restore: %w", err)
	}
	return t, nil
}

// stage chooses the snapshot, checks the remote library against root
// when one is owed, fetches the snapshot or copies the local file into
// staging/, and verifies the stage. It returns the source the record
// will name.
func (r restorer) stage(ctx context.Context, cfg RestoreConfig, remote remotePath, root string) (store.RestoreIntent, error) {
	var in store.RestoreIntent
	if cfg.Snapshot == "" {
		stepHook(stepOpened)
		abs, err := filepath.Abs(cfg.FromFile)
		if err != nil {
			return in, fmt.Errorf("restore from %s: %w", cfg.FromFile, err)
		}
		if err := r.sess.StageFile(); err != nil {
			return in, err
		}
		in.File = abs
	} else {
		t, err := r.rclone()
		if err != nil {
			return in, err
		}
		src := source{t: t, remote: remote}
		if err := r.warnRemote(remote); err != nil {
			return in, err
		}
		snap, err := src.resolve(ctx, cfg.Snapshot, cfg.Older)
		if err != nil {
			return in, err
		}
		if cfg.Library {
			if err := src.checkRemoteLibrary(ctx, root, r.out); err != nil {
				return in, err
			}
		}
		stepHook(stepOpened)
		if err := src.fetch(ctx, r.sess, r.out, snap); err != nil {
			return in, err
		}
		in.Remote, in.Snapshot = cfg.Remote, snap.stamp
	}
	if _, err := r.sess.VerifyStage(ctx); err != nil {
		return in, err
	}
	stepHook(stepStaged)
	return in, nil
}

// warnRemote prints a warning when the remote a restore reads is not
// the one the leaf's backup reference names.
func (r restorer) warnRemote(remote remotePath) error {
	referenced, err := r.sess.BackupRemote()
	if err != nil {
		return err
	}
	if w := remoteWarning(remote, referenced); w != "" {
		return r.say("%s", w)
	}
	return nil
}

// record settles the current store, writes the restore-intent record,
// and goes on to the swap.
func (r restorer) record(ctx context.Context, discard bool, in store.RestoreIntent) error {
	if err := r.sess.Quiesce(ctx, discard); err != nil {
		return err
	}
	stepHook(stepQuiesced)
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	if err := r.sess.Record(in); err != nil {
		return err
	}
	stepHook(stepRecorded)
	return r.swap(ctx, in)
}

// resume takes up the restore from the step its record owes.
func (r restorer) resume(ctx context.Context) error {
	in := r.sess.Intent()
	switch r.sess.Owed() {
	case store.RestoreStepSwap:
		return r.swap(ctx, in)
	case store.RestoreStepLibrary:
		return r.library(ctx, in)
	case store.RestoreStepReconcile:
		return r.advance(ctx, in)
	default:
		return errors.New("restore --resume: the restored store is older than this binary: start serve to finish the restore")
	}
}

// swap sets the current store aside and then moves the incoming store
// into db/, rewrites the backup reference for a remote snapshot, and
// advances the record. A resume runs both halves, since each does only
// what remains of it.
func (r restorer) swap(ctx context.Context, in store.RestoreIntent) error {
	moved, err := r.sess.SwapOut(ctx)
	if err != nil {
		return err
	}
	for _, p := range moved {
		if err := r.say("moved the current store's file aside to %s", p); err != nil {
			return err
		}
	}
	stepHook(stepSetAside)
	if err := r.sess.SwapIn(); err != nil {
		return err
	}
	stepHook(stepSwapped)
	if in.Snapshot != "" {
		if err := r.sess.WriteBackupRef(in.Snapshot, in.Remote); err != nil {
			return err
		}
		stepHook(stepReferenced)
	}
	return r.advance(ctx, in)
}

// advance records the step just done and runs the one now owed: the
// library copy, the report, or nothing, for a store only serve can
// finish.
func (r restorer) advance(ctx context.Context, in store.RestoreIntent) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	step, err := r.sess.Advance(ctx)
	if err != nil {
		return err
	}
	switch step {
	case store.RestoreStepLibrary:
		stepHook(stepLibraryOwed)
		return r.library(ctx, in)
	case store.RestoreStepServe:
		stepHook(stepReconcileOwed)
		if err := r.sayKept(); err != nil {
			return err
		}
		return r.say("the restored store is older than this binary: start serve to finish the restore")
	}
	stepHook(stepReconcileOwed)
	return r.report(ctx, in)
}

// library copies the remote's library/ into the library root the
// record names, then the remote's pictures/ into the pictures leaf,
// and advances the record. A resume runs both copies again, each
// skipping what is already in place. It re-resolves the
// root, refusing one that is gone or now resolves elsewhere, but never
// re-checks that the root is empty: the record proves the check passed
// before any copy, and a copy this restore began and was stopped fills
// the root itself. A resumed copy moves each local file it replaces
// into the displaced directory, with or without --into-nonempty.
func (r restorer) library(ctx context.Context, in store.RestoreIntent) error {
	remote, err := parseRemote(in.Remote)
	if err != nil {
		return fmt.Errorf("restore the library: %w", err)
	}
	root, err := resolveRoot(in.LibraryRoot)
	if err != nil {
		return fmt.Errorf("restore the library: the recorded library root: %w", err)
	}
	if root != in.LibraryRoot {
		return fmt.Errorf("restore the library: the recorded library root %s now resolves to %s", in.LibraryRoot, root)
	}
	t, err := r.rclone()
	if err != nil {
		return err
	}

	args := []string{"copy", remote.join("library"), root}
	var displaced string
	// A resume displaces whatever the first run's flags were: a person
	// may have placed a file in the root between the runs. It moves none
	// of the files the interrupted copy wrote, since rclone's copy skips
	// a file that is identical at the destination and --backup-dir takes
	// only a file the copy overwrites.
	if in.IntoNonempty || r.resumed {
		// A resume never ran checkRoot, and a link may have been made
		// since any run's check, while the fetch, quiesce, and swap ran.
		if err := refuseSymlinks(root, "restore the library"); err != nil {
			return err
		}
		displaced = displacedPath(root, r.sess.Stamp())
		if err := r.makeDisplaced(displaced); err != nil {
			return err
		}
		args = append(args, "--backup-dir", displaced)
	}
	if err := t.run(ctx, nil, args...); err != nil {
		return fmt.Errorf("restore the library into %s: %w", root, codeErr(err))
	}
	if displaced != "" {
		if err := removeIfEmpty(displaced); err != nil {
			return err
		}
	}
	stepHook(stepLibraryCopied)
	if err := r.copyPictures(ctx, t, remote); err != nil {
		return err
	}
	stepHook(stepCopied)
	return r.advance(ctx, in)
}

// report reconciles the restored catalog against the library root,
// writes the report, and removes the record, which ends the restore.
func (r restorer) report(ctx context.Context, in store.RestoreIntent) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	head, rep, err := r.reconcileReport(ctx, in)
	if err != nil {
		return err
	}
	path, err := r.sess.WriteReport(fullReport(head, rep))
	if err != nil {
		return err
	}
	stepHook(stepReported)
	if err := r.sayKept(); err != nil {
		return err
	}
	if err := r.sess.Complete(); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(r.out, "%s%s", head, rep.render(summaryLimit)); err != nil {
		return fmt.Errorf("restore: write output: %w", err)
	}
	return r.say("restored; the reconciliation report is %s", path)
}

// reconcileReport builds the restore's report head and reconciliation
// on a read handle the session's lock covers.
func (r restorer) reconcileReport(ctx context.Context, in store.RestoreIntent) (_ string, _ *report, err error) {
	h, err := r.sess.OpenRead(ctx)
	if err != nil {
		return "", nil, err
	}
	defer func() { err = errors.Join(err, h.Close()) }()
	return reportOf(ctx, h, r.sess.Stamp(), in, r.root)
}

// sayKept tells the operator where the pre-restore copy is, when the
// record owes one. No prune removes the copy, since no backup holds the
// writes the restore rolled away.
func (r restorer) sayKept() error {
	if p := r.sess.PreRestorePath(); p != "" {
		return r.say("the replaced store is kept at %s until you remove it by hand: no backup holds the writes the restore rolled away", p)
	}
	return nil
}

// say writes one line to the operator.
func (r restorer) say(format string, args ...any) error {
	if _, err := fmt.Fprintf(r.out, format+"\n", args...); err != nil {
		return fmt.Errorf("restore: write output: %w", err)
	}
	return nil
}

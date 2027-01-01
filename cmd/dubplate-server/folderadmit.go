package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/ops/jobs"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
	"github.com/spf13/cobra"
)

const (
	// folderAdmitPoll is how often a run reads each album's state while
	// the server works on it.
	folderAdmitPoll = 2 * time.Second
	// folderAdmitWidth is how many albums a run stages at once.
	folderAdmitWidth = 2
	// folderJobPoll is how often the verb reads its job's record while it
	// waits for the run to end.
	folderJobPoll = time.Second
)

// releaseIDPattern is a MusicBrainz id's shape, which --release must
// have before it reaches the store.
var releaseIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// folderAdmitFlags are the verb's flags.
type folderAdmitFlags struct {
	member, release string
	dryRun          bool
}

// newFolderAdmitCmd builds the folder-admit verb, whose Long text lists
// every exit status it assigns.
func newFolderAdmitCmd(environ []string, reg *config.Registry) *cobra.Command {
	var f folderAdmitFlags
	cmd := &cobra.Command{
		Use:   "folder-admit --member <address> [--dry-run] [--release <id>] <folder>",
		Short: "Hand the albums of a folder on disk to the running server",
		Long: `Hand the albums of a folder on disk to the running server, which checks,
matches, and admits each one as it does a member's upload (record 0074).

Each directory that directly holds FLAC files is one album, and its other
files are its extras. A directory holding audio that is not FLAC is left out.
The command reads the folder and never changes it. It prints one line an
album: admitted, already present, or left out with its reason. An album with
no confident match is listed with up to three closest releases; run the
command again on that album's directory with --release to name its release.
A run never admits an album with tracks missing.

Exit statuses:
  0    the run ended; the report says what each album came to
  1    the run failed, or a refusal stopped it before it started
  75   another folder-admit run is running
  130  canceled by a signal or another process's cancel`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFolderAdmit(cmd.Context(), environ, reg, f, args[0], cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(&f.member, "member", "", "the address of the member the albums are added by (required)")
	cmd.Flags().BoolVar(&f.dryRun, "dry-run", false, "list what a run would hand over, and write nothing")
	cmd.Flags().StringVar(&f.release, "release", "", "the MusicBrainz release of the folder's one album")
	_ = cmd.MarkFlagRequired("member")
	return cmd
}

// runFolderAdmit runs one folder-admit run over folder, as a job in this
// process, and waits for it to end. Like the backup verb, every store
// call runs on a copy of ctx that a signal does not cancel, so the verb
// can still answer the signal.
func runFolderAdmit(ctx context.Context, environ []string, reg *config.Registry, f folderAdmitFlags, folder string,
	stdout, stderr io.Writer) error {
	if f.release != "" && !releaseIDPattern.MatchString(f.release) {
		return fmt.Errorf("--release %q is not a MusicBrainz release id", f.release)
	}
	logger := verbLogger(stderr)
	opsCtx := context.WithoutCancel(ctx)
	storeCtx, cancelStore := context.WithTimeout(opsCtx, storeWait)
	defer cancelStore()

	h, cfg, err := openOperatorStore(storeCtx, environ, reg)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := h.Close(); cerr != nil {
			logger.Error("close store", "err", cerr)
		}
	}()
	staging := cfg.WallValue(intake.StagingKey)
	folder, err = folderToRead(folder, cfg.LibraryRoot, staging)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return fmt.Errorf("the folder can't be read: %w", err)
	}
	defer func() { _ = root.Close() }()
	if err := serverRunning(h); err != nil {
		return err
	}

	allowlist, err := intake.Allowlist(environ)
	if err != nil {
		return err
	}
	intakeSettings, err := intake.SettingsFrom(storeCtx, settings.NewAccessor(h, reg), allowlist)
	if err != nil {
		return err
	}
	in, err := intake.New(intake.Config{Store: h, Log: logger, Staging: staging, Now: time.Now,
		EarliestAdmin: member.EarliestAdmin, Settings: intakeSettings})
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	named, err := member.NewRoster(h, nil, nil, nil).Lookup(storeCtx, f.member)
	if errors.Is(err, member.ErrMemberNotFound) {
		return errors.New("--member names no live member")
	}
	if err != nil {
		return err
	}
	user := named.ID
	albums, left, err := intake.ScanFolder(root)
	if err != nil {
		return err
	}
	if f.release != "" && len(albums) != 1 {
		return fmt.Errorf("--release names one album's release, and the folder holds %d albums", len(albums))
	}

	report := &folderReport{w: stdout, folder: folder}
	for _, l := range left {
		report.line("left out", l.Dir, l.Reason)
	}
	if f.dryRun {
		for _, a := range albums {
			report.line("would hand over", a.Dir, fmt.Sprintf("%d files", len(a.Files)))
		}
		return report.err
	}

	runner, err := jobs.New(storeCtx, jobs.Config{
		Store: h, Retention: jobs.RetentionFrom(settings.NewAccessor(h, reg)), Logger: logger, Now: time.Now,
	})
	if err != nil {
		return err
	}
	defer func() {
		if cerr := runner.Close(); cerr != nil {
			logger.Error("close job runner", "err", cerr)
		}
	}()
	actor := identity.LocalActor(resolveActor())
	run := folderRun{in: in, root: root, albums: albums, report: report,
		run: intake.FolderRun{Member: user, Folder: folder, Release: f.release}}
	jobID, err := runner.StartFolderAdmit(storeCtx, actor, run.admitAll)
	if errors.Is(err, ops.CodeConflict) {
		return &exitError{code: exitTempFail, err: err}
	}
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stderr, "folder-admit %s: started over %d albums\n", jobID, len(albums)); err != nil {
		return err
	}
	return awaitFolderAdmit(ctx, opsCtx, runner, actor, jobID, stderr, logger)
}

// folderToRead resolves folder to an absolute path with no symbolic
// link, and refuses one inside the library or staging, or holding
// either: a run would read the music the server writes.
func folderToRead(folder, library, staging string) (string, error) {
	abs, err := filepath.Abs(folder)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs)
	}
	if err != nil {
		return "", fmt.Errorf("the folder can't be read: %w", err)
	}
	for _, served := range []string{library, staging} {
		if real, err := filepath.EvalSymlinks(served); err == nil {
			served = real
		}
		if within(abs, served) || within(served, abs) {
			return "", fmt.Errorf("the folder %s overlaps the server's directory %s; name a folder outside it", abs, served)
		}
	}
	return abs, nil
}

// within reports whether path is dir or lies under it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// serverRunning refuses unless another process holds the intake lease,
// which only a running server does; the kernel drops it when that
// process dies (record 0074).
func serverRunning(h *store.Handle) error {
	lease, err := h.TakeKindLease("intake")
	switch {
	case errors.Is(err, store.ErrLeaseBusy):
		return nil
	case err != nil:
		return err
	}
	if err := lease.Release(); err != nil {
		return err
	}
	return errors.New("no server is running: start serve, then run folder-admit, which hands its albums to the server")
}

// folderRun is one run's work: its albums, handed over two at a time.
type folderRun struct {
	in     *intake.Intake
	root   *os.Root
	run    intake.FolderRun
	albums []intake.FolderAlbum
	report *folderReport
}

// admitAll hands each album to the server, folderAdmitWidth at a time,
// reports each as it ends, and returns the run's counts.
func (r folderRun) admitAll(ctx context.Context, jobID id.ID, progress func(string) error) (string, error) {
	r.run.Job = jobID
	if err := r.in.ClearRunReservations(ctx); err != nil {
		return "", err
	}
	work := make(chan intake.FolderAlbum)
	var wg sync.WaitGroup
	for range folderAdmitWidth {
		wg.Go(func() {
			for a := range work {
				r.admitOne(ctx, a)
			}
		})
	}
send:
	for i, a := range r.albums {
		if err := progress(fmt.Sprintf("album %d of %d", i+1, len(r.albums))); err != nil {
			break
		}
		select {
		case work <- a:
		case <-ctx.Done():
			break send
		}
	}
	close(work)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return r.report.counts(), r.report.err
}

// admitOne hands album a to the server and reports what it came to. An
// album the server holds for a member, which a run has none of, is
// cancelled so cleanup takes its staged files.
func (r folderRun) admitOne(ctx context.Context, a intake.FolderAlbum) {
	sub, err := r.in.HandOver(ctx, r.root, r.run, a)
	if refusal, ok := errors.AsType[*intake.FolderRefusal](err); ok {
		r.report.line("left out", a.Dir, string(refusal.Code))
		return
	}
	if err != nil {
		r.report.line("left out", a.Dir, "it could not be handed over: "+err.Error())
		return
	}
	tick := time.NewTicker(folderAdmitPoll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		out, err := r.in.FolderOutcome(ctx, sub)
		if err != nil {
			r.report.line("left out", a.Dir, "its state could not be read: "+err.Error())
			return
		}
		if !out.Ended {
			continue
		}
		switch {
		case out.Admitted:
			r.report.line("admitted", a.Dir, "")
		case out.Held:
			r.report.line("already present", a.Dir, "")
		default:
			r.report.line("left out", a.Dir, leftOutReason(out))
			if err := r.in.SettleHeld(ctx, sub); err != nil {
				r.report.line("left out", a.Dir, "its staged files could not be released: "+err.Error())
			}
		}
		return
	}
}

// leftOutReason says why the server did not admit an album: its
// refusal's code, or the held state it reached, with the closest
// releases of one that found no confident match.
func leftOutReason(out intake.FolderOutcome) string {
	switch out.State {
	case "pushed_back":
		if len(out.Closest) == 0 {
			return "no confident match, and no release came close"
		}
		names := make([]string, len(out.Closest))
		for i, c := range out.Closest {
			names[i] = fmt.Sprintf("%s (%s, %s)", c.ReleaseID, c.Artist, c.Album)
		}
		return "no confident match; closest: " + strings.Join(names, "; ")
	case "match_unavailable":
		return "MusicBrainz did not answer; run it again"
	case "check_unfinished":
		return "the check could not run; run it again"
	}
	if out.Reason != "" {
		return out.Reason
	}
	return out.State
}

// folderReport writes a run's report, one line an album, from any of
// its workers, and counts each kind.
type folderReport struct {
	w      io.Writer
	folder string

	mu    sync.Mutex
	tally map[string]int
	err   error
}

// line writes one album's line: what happened to the album at dir,
// relative to the folder, and why where there is a reason.
func (r *folderReport) line(what, dir, why string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tally == nil {
		r.tally = map[string]int{}
	}
	r.tally[what]++
	text := what + ": " + filepath.Join(r.folder, filepath.FromSlash(dir))
	if why != "" {
		text += ": " + why
	}
	// A directory's name and MusicBrainz's text could carry a terminal
	// escape, a newline, or a bidi override that forges a line.
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1
		}
		return r
	}, text)
	if _, err := fmt.Fprintln(r.w, text); err != nil && r.err == nil {
		r.err = err
	}
}

func (r *folderReport) counts() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return fmt.Sprintf("%d admitted, %d already present, %d left out",
		r.tally["admitted"], r.tally["already present"], r.tally["left out"])
}

// awaitFolderAdmit polls jobID's record until it ends, asking for a
// cancel on the first signal, and reports how it ended on stderr. Like
// the backup verb, it answers SIGHUP too, whose default action would
// kill the verb mid-run when its terminal closes.
func awaitFolderAdmit(signalCtx, opsCtx context.Context, runner *jobs.Runner, actor identity.Actor, jobID id.ID,
	stderr io.Writer, logger *slog.Logger) error {
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	defer signal.Stop(hup)
	tick := time.NewTicker(folderJobPoll)
	defer tick.Stop()
	done, hupCh := signalCtx.Done(), hup
	for {
		select {
		case <-done:
			done = nil
			requestCancel(opsCtx, runner, actor, jobID, logger)
		case <-hupCh:
			hupCh = nil
			requestCancel(opsCtx, runner, actor, jobID, logger)
		case <-tick.C:
		}
		statusCtx, cancel := context.WithTimeout(opsCtx, storeWait)
		job, err := runner.JobStatus(statusCtx, actor, jobID)
		cancel()
		if err != nil {
			return err
		}
		switch job.State {
		case ops.JobSucceeded:
			_, err := fmt.Fprintf(stderr, "folder-admit %s: %s\n", jobID, job.Phase)
			return err
		case ops.JobCanceled:
			return &exitError{code: exitInterrupted, err: fmt.Errorf("folder-admit %s: canceled", jobID)}
		case ops.JobFailed:
			return fmt.Errorf("folder-admit %s: failed: %s", jobID, job.FailureMessage)
		case ops.JobInterrupted:
			return fmt.Errorf("folder-admit %s: interrupted", jobID)
		}
	}
}

// requestCancel asks the runner to cancel jobID through the cancel
// operation's write. When that write fails, the job would run on
// unanswered, so it cancels the job in-process instead and logs the
// error: the job still ends canceled, and the next poll reports it.
func requestCancel(opsCtx context.Context, runner *jobs.Runner, actor identity.Actor, jobID id.ID, logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(opsCtx, storeWait)
	defer cancel()
	if _, err := runner.CancelJob(ctx, actor, jobID); err != nil {
		logger.Error("cancel job", "job", jobID, "err", err)
		runner.CancelOwn(jobID)
	}
}

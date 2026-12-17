package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/reject"
	"github.com/glw907/dubplate/internal/store"
)

// work runs CheckWorkers checks and probes at a time until ctx ends. The
// store is the queue: work reads it, hands the first submission no worker
// holds to a worker, and reads it again, until every one listed is held;
// then it waits for a wake, which the sweep sends every interval. A job
// that commits nothing, on a store fault, is listed again at the next
// read, so it is tried again after the next job handed out, or at the
// next wake when none is waiting.
func (in *Intake) work(ctx context.Context) {
	jobs := make(chan queued)
	var mu sync.Mutex
	held := make(map[id.ID]bool)
	release := func(sub id.ID) {
		mu.Lock()
		delete(held, sub)
		mu.Unlock()
	}
	var workers sync.WaitGroup
	for range in.cfg.Settings.checkWorkers {
		workers.Go(func() {
			for job := range jobs {
				if job.state == stateMatching {
					in.probe(ctx, job.id)
				} else {
					in.check(ctx, job.id)
				}
				release(job.id)
			}
		})
	}
	defer workers.Wait()
	defer close(jobs)

	var expired time.Time
	for {
		// The sweep wakes the worker every interval, so a dead run's
		// reservations go within an interval of passing the window.
		if now := in.cfg.Now(); now.Sub(expired) >= in.cfg.Settings.sweepInterval {
			expired = now
			if err := in.expireRunReservations(ctx); err != nil && ctx.Err() == nil {
				in.cfg.Log.Error("intake: expire run reservations", "error", err)
			}
		}
		subs, err := in.queue(ctx)
		if err != nil && ctx.Err() == nil {
			in.cfg.Log.Error("intake: read the check queue", "error", err)
		}
		mu.Lock()
		i := slices.IndexFunc(subs, func(q queued) bool { return !held[q.id] })
		if i >= 0 {
			held[subs[i].id] = true
		}
		mu.Unlock()
		if i < 0 {
			if !in.await(ctx, in.subs.wake) {
				return
			}
			continue
		}
		// One job is handed out for each read of the queue, so a member's
		// upload that arrives while every worker is busy goes ahead of
		// the run's albums read before it (record 0079).
		select {
		case jobs <- subs[i]:
		case <-in.subs.wake:
			release(subs[i].id)
		case <-ctx.Done():
			return
		}
	}
}

// runPoll is how often the worker reads its queue while a folder-admit
// run is open. The run writes its rows from another process, which no
// poke reaches, and the sweep alone would leave each album for up to its
// interval.
const runPoll = 2 * time.Second

// await waits for a poke on wake, or for a run's poll tick while
// Config.RunOpen reports a run open, and reports false once ctx ends.
func (in *Intake) await(ctx context.Context, wake <-chan struct{}) bool {
	tick := time.NewTicker(runPoll)
	defer tick.Stop()
	for {
		select {
		case <-wake:
			return true
		case <-ctx.Done():
			return false
		case <-tick.C:
			if in.cfg.RunOpen == nil {
				continue
			}
			open, err := in.cfg.RunOpen(ctx)
			if err != nil && ctx.Err() == nil {
				in.cfg.Log.Error("intake: read whether a folder-admit run is open", "error", err)
			}
			if open {
				return true
			}
		}
	}
}

// queued is one submission waiting for a worker, in the state that
// says which job it waits for.
type queued struct {
	id    id.ID
	state state
}

// fromRun holds for a submission a folder-admit run wrote, whose row
// carries the run's job id (record 0074). Both queues rank on it, and the
// probe reads it, so the queues and the lane agree on what a run is
// (record 0079).
const fromRun = `job_id IS NOT NULL`

// queue lists the checking and matching submissions: a member's ahead
// of a run's; then the checks first, since a probe waits on
// MusicBrainz's pace and a check waits on nothing; and each longest
// waiting first.
func (in *Intake) queue(ctx context.Context) ([]queued, error) {
	return store.QueryAll(ctx, in.cfg.Store, func(rows *sql.Rows) (queued, error) {
		var q queued
		return q, rows.Scan(&q.id, &q.state)
	}, `SELECT id, state FROM submissions WHERE state IN (?, ?)
		ORDER BY `+fromRun+`, state = ?, updated_at, id`,
		stateChecking, stateMatching, stateMatching)
}

// check runs the gate over checking submission sub and commits its
// verdict, then removes the bytes the verdict leaves outside the staged
// set. A check that could not run commits check_unfinished, keeping the
// staged bytes and the reservation. A cancelled ctx commits nothing:
// the submission stays checking with its bytes and reservation for the
// next start, so a deploy never asks a member to retry. A store fault
// commits nothing either, and the next wake tries again.
func (in *Intake) check(ctx context.Context, sub id.ID) {
	log := in.cfg.Log.With("submission", sub.String())
	v, err := in.judgeContained(ctx, sub, log)
	if ctx.Err() != nil {
		return
	}
	switch {
	case errors.Is(err, errWrongState):
		// Settled already, by the reservation's own refusal or another
		// writer; the bytes it left are cleanup's.
		in.failures.clear(sub)
	case errors.Is(err, gate.ErrCouldNotRun):
		log.Warn("intake: a check could not run", "error", err)
		if err := in.unfinish(ctx, sub); err != nil {
			log.Error("intake: record a check that could not run", "error", err)
		}
		return
	case err != nil:
		log.Error("intake: a check could not read the store", "error", err)
		return
	default:
		err := in.subs.commitVerdict(ctx, sub, v)
		if err != nil && !errors.Is(err, errWrongState) {
			log.Error("intake: commit a verdict", "error", err)
			// The archive's members are scratch until a verdict, so the
			// check gives up as one that could not run.
			in.backstop(ctx, sub, err, log, in.unfinish)
			return
		}
		in.failures.clear(sub)
		if err == nil && v.to == stateMatching {
			in.subs.poke()
		}
	}
	if err := in.cleanSubmission(ctx, sub); err != nil {
		log.Error("intake: clean up after a verdict", "error", err)
	}
}

// maxCommitFailures is how many times one submission's verdict or probe
// may fail to commit, the store being busy aside, before the worker stops
// trying.
const maxCommitFailures = 3

// maxBusyFailures is how many busy failures in a row one submission's
// verdict or probe commit may meet before the worker stops trying (#219).
const maxBusyFailures = 10

// commitFailures counts, for each submission, the verdict and probe
// commits that failed since the process started. A fault no retry clears
// repeats, and without a limit the next wake would meet it again forever,
// so maxCommitFailures of them give up. A busy store is counted apart:
// maxBusyFailures busy failures in a row give up too (#219), and any
// other outcome between them starts that run again.
type commitFailures struct {
	mu   sync.Mutex
	n    map[id.ID]int
	busy map[id.ID]int
}

// failed counts err against sub and reports whether sub has now failed
// too often. A busy store is an error wrapping [store.ErrWriteBusy], which
// a write whose wait ran out returns, or a deadline that passed during
// the write. A shutdown, a context cancelled mid-write, counts as neither
// and ends a busy run.
func (c *commitFailures) failed(sub id.ID, err error) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n == nil {
		c.n, c.busy = make(map[id.ID]int), make(map[id.ID]int)
	}
	if errors.Is(err, store.ErrWriteBusy) || errors.Is(err, context.DeadlineExceeded) {
		c.busy[sub]++
		return c.busy[sub] >= maxBusyFailures
	}
	delete(c.busy, sub)
	if errors.Is(err, context.Canceled) {
		return false
	}
	c.n[sub]++
	return c.n[sub] >= maxCommitFailures
}

// clear forgets sub's failures once a commit of it lands or finds it
// moved on.
func (c *commitFailures) clear(sub id.ID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.n, sub)
	delete(c.busy, sub)
}

// backstop counts err, a failed verdict or probe commit, against sub.
// Once the count reaches its limit, it runs giveUp, the move that ends
// the job as one that could not run, and starts the count again. A
// giveUp that fails too is logged and left for the sweep's next wake.
func (in *Intake) backstop(ctx context.Context, sub id.ID, err error, log *slog.Logger,
	giveUp func(context.Context, id.ID) error) {
	if !in.failures.failed(sub, err) {
		return
	}
	log.Error("intake: a commit failed too often; giving up on it")
	if err := giveUp(ctx, sub); err != nil {
		log.Error("intake: record a job whose commit kept failing", "error", err)
		return
	}
	in.failures.clear(sub)
}

// judgeContained is judge with a panic in a decoder or the ZIP reader, on a
// member's bytes, turned into [gate.ErrCouldNotRun]. The panic would
// otherwise end the process, and the startup pass would queue the same
// submission to end it again.
func (in *Intake) judgeContained(ctx context.Context, sub id.ID, log *slog.Logger) (v verdict, err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Error("intake: a check panicked", "panic", r, "stack", string(debug.Stack()))
			v, err = verdict{}, fmt.Errorf("%w: panic: %v", gate.ErrCouldNotRun, r)
		}
	}()
	return in.judge(ctx, sub)
}

// unfinish moves checking submission sub to check_unfinished, keeping
// its staged bytes and its reservation. An archive's extracted members
// are scratch until a verdict, so they go first: the retry extracts
// again.
func (in *Intake) unfinish(ctx context.Context, sub id.ID) error {
	if err := in.root.RemoveAll(extractDir(sub)); err != nil {
		return fmt.Errorf("remove extracted members: %w", err)
	}
	return in.subs.commitVerdict(ctx, sub, verdict{to: stateCheckUnfinished, reason: string(reject.CouldNotCheck)})
}

// extractDir is where submission sub's archive extracts, under staging.
func extractDir(sub id.ID) string {
	return path.Join("submissions", sub.String(), "x")
}

// tusDir is the tus store's directory under staging.
const tusDir = "tus"

// uploadName is a tus upload's data file under staging.
func uploadName(file id.ID) string {
	return path.Join(tusDir, file.String())
}

// scanID scans a row holding one id column.
func scanID(rows *sql.Rows) (id.ID, error) {
	var v id.ID
	return v, rows.Scan(&v)
}

// checkingSubmission is a checking submission as its check reads it.
type checkingSubmission struct {
	id        id.ID
	unit      gate.Unit
	container gate.Container
	// allowlist is the collection's admission_format_allowlist.
	allowlist sql.NullString
	// route is the collection's intake_route, NULL for one the server
	// does not route to.
	route sql.NullString
	files []checkedFile
}

type checkedFile struct {
	id   id.ID
	path string
	role role
}

// judge reads checking submission subID and runs the gate over its
// staged bytes. An error wrapping [gate.ErrCouldNotRun] is the server
// failing, errWrongState says the submission is not checking, and any
// other error is a store fault.
func (in *Intake) judge(ctx context.Context, subID id.ID) (verdict, error) {
	sub, err := in.readChecking(ctx, subID)
	if err != nil {
		return verdict{}, err
	}
	lim, _, err := in.limitsFor(ctx, subID)
	if err != nil {
		return verdict{}, err
	}
	lim.policy.Allowlist = narrow(sub.allowlist, lim.policy.Allowlist)
	if sub.container == gate.ContainerZip {
		return in.judgeZIP(ctx, sub, lim)
	}
	return in.judgeFiles(ctx, sub, lim.policy)
}

// readChecking reads submission subID and its files, in path order,
// while it is checking, and returns errWrongState when it is not.
func (in *Intake) readChecking(ctx context.Context, subID id.ID) (checkingSubmission, error) {
	sub := checkingSubmission{id: subID}
	err := in.cfg.Store.QueryRow(ctx, `SELECT s.verdict_unit, s.container, c.admission_format_allowlist, c.intake_route
		FROM submissions s JOIN collections c ON c.id = s.collection_id WHERE s.id = ? AND s.state = ?`,
		subID, stateChecking).Scan(&sub.unit, &sub.container, &sub.allowlist, &sub.route)
	if errors.Is(err, sql.ErrNoRows) {
		return checkingSubmission{}, fmt.Errorf("%w: %s is not checking", errWrongState, subID)
	}
	if err != nil {
		return checkingSubmission{}, fmt.Errorf("read submission: %w", err)
	}
	sub.files, err = store.QueryAll(ctx, in.cfg.Store, func(rows *sql.Rows) (checkedFile, error) {
		var f checkedFile
		return f, rows.Scan(&f.id, &f.path, &f.role)
	}, `SELECT id, rel_path, role FROM submission_files WHERE submission_id = ? ORDER BY rel_path`, subID)
	if err != nil {
		return checkingSubmission{}, fmt.Errorf("read submission files: %w", err)
	}
	return sub, nil
}

// judgeFiles checks each loose audio file where tusd left it. The
// extras ride along unchecked.
func (in *Intake) judgeFiles(ctx context.Context, sub checkingSubmission, p gate.Policy) (verdict, error) {
	var v verdict
	var results []gate.FileResult
	var extras []string
	for _, f := range sub.files {
		if f.role != roleAudio {
			extras = append(extras, f.path)
			continue
		}
		res, err := gate.CheckFile(ctx, gate.StagedFile{Root: in.root, Name: uploadName(f.id), Path: f.path}, p, sub.unit)
		if err != nil {
			return verdict{}, err
		}
		v.files = append(v.files, fileVerdict{id: f.id, result: res})
		results = append(results, res)
	}
	v.conclude(sub.unit, sub.route.String == string(routeUnlisted), results, extras, p)
	return v, nil
}

// judgeZIP walks the staged archive, reserves its extracted total,
// extracts it under names the server mints, and checks each audio
// member. A reservation the space limits refuse rejects the submission
// in its own write, which judgeZIP reports as errWrongState.
func (in *Intake) judgeZIP(ctx context.Context, sub checkingSubmission, lim limits) (verdict, error) {
	archive := sub.files[0].id
	walk, err := gate.WalkZIP(in.root, uploadName(archive), lim.policy, sub.unit)
	if err != nil {
		return zipFault(archive, err)
	}
	defer func() { _ = walk.Close() }()

	// The archive's own row carries the manifest's path, and a member of the
	// same name would collide with it on (submission_id, rel_path) when the
	// verdict commits, which reads as a store fault and never settles.
	if slices.ContainsFunc(walk.Members, func(m gate.ZIPMember) bool { return m.Path == sub.files[0].path }) {
		return zipFault(archive, &gate.ZIPError{Reason: reject.Of(reject.UnsafePath), Path: sub.files[0].path})
	}

	refused, err := in.subs.reserveExtracted(ctx, sub.id, walk.Total, lim)
	switch {
	case err != nil:
		return verdict{}, err
	case refused != "":
		return verdict{}, fmt.Errorf("%w: refused %s at extraction", errWrongState, refused)
	}

	dir := extractDir(sub.id)
	ids := make([]id.ID, len(walk.Members))
	names := make([]string, len(walk.Members))
	for i := range walk.Members {
		ids[i] = id.New()
		names[i] = ids[i].String()
	}
	if err := walk.Extract(ctx, in.root, dir, names); err != nil {
		return zipFault(archive, err)
	}

	var v verdict
	var results []gate.FileResult
	var extras []string
	for i, m := range walk.Members {
		member := memberVerdict{id: ids[i], path: m.Path, size: m.Size}
		if gate.IsAudio(m.Path) {
			res, err := gate.CheckFile(ctx, gate.StagedFile{Root: in.root, Name: path.Join(dir, names[i]), Path: m.Path},
				lim.policy, sub.unit)
			if err != nil {
				return verdict{}, err
			}
			member.result = res
			results = append(results, res)
		} else {
			extras = append(extras, m.Path)
		}
		v.members = append(v.members, member)
	}
	extras = append(extras, walk.Extras...)
	v.conclude(sub.unit, sub.route.String == string(routeUnlisted), results, extras, lim.policy)
	return v, nil
}

// zipFault turns an error from the archive's walk or extraction into a
// verdict when it is the archive's fault, recorded on the submission and
// on its archive. Any other error is the server's and wraps
// [gate.ErrCouldNotRun], so the archive stays for a retry.
func zipFault(archive id.ID, err error) (verdict, error) {
	var refusal *gate.ZIPError
	if !errors.As(err, &refusal) {
		return verdict{}, fmt.Errorf("%w: %w", gate.ErrCouldNotRun, err)
	}
	code := refusal.Reason.Code
	return verdict{to: stateRejected, reason: string(code),
		files: []fileVerdict{{id: archive, result: gate.FileResult{Code: code}}}}, nil
}

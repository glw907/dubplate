package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

// A state is a submission's place in its journey, as submissions.state
// stores it.
type state string

const (
	stateUploading       state = "uploading"
	stateChecking        state = "checking"
	stateCheckUnfinished state = "check_unfinished"
	stateMatching        state = "matching"
	// statePushedBack holds an album MusicBrainz matched too weakly, or
	// not at all, for the member to name.
	statePushedBack state = "pushed_back"
	// stateAsked holds a pushed-back album its uploader asked an admin
	// about, for as long as its ask is open (record 0096).
	stateAsked state = "asked"
	// stateMatchUnavailable holds an album whose probe could not run.
	stateMatchUnavailable state = "match_unavailable"
	stateAccepted         state = "accepted"
	// stateAdmitted holds an album in the library: its files left
	// staging for the collection's root, and its rows are the catalog's.
	stateAdmitted  state = "admitted"
	stateRejected  state = "rejected"
	stateCancelled state = "cancelled"
	stateExpired   state = "expired"
)

// states is every state a submission can hold, in journey order.
var states = []state{
	stateUploading, stateChecking, stateCheckUnfinished, stateMatching, statePushedBack, stateAsked,
	stateMatchUnavailable, stateAccepted, stateAdmitted, stateRejected, stateCancelled, stateExpired,
}

// terminalStates are the states that end a submission's journey: no
// transition leaves one, and cleanup takes all its staged bytes. An
// admitted submission's bytes are in the library, outside staging.
var terminalStates = []state{stateAdmitted, stateRejected, stateCancelled, stateExpired}

func (st state) terminal() bool {
	return slices.Contains(terminalStates, st)
}

// role is a file's part in its submission. The schema's CHECK closes
// the set.
type role string

const (
	roleAudio   role = "audio"
	roleExtra   role = "extra"
	roleArchive role = "archive"
)

// eventStalled is the one event kind that is not a state: a submission
// past the stall threshold keeps its state, so recovery needs no extra
// transition.
const eventStalled = "stalled"

// openSubmission is the SQL test for a submission that still holds its
// reservation: every state but the terminal ones. It quotes the states
// rather than binding them so a query can prefix a table alias.
var openSubmission = "state NOT IN (" + sqlStates(terminalStates) + ")"

// sqlStates renders sts as a list of SQL string literals. No state
// holds a quote.
func sqlStates(sts []state) string {
	quoted := make([]string, len(sts))
	for i, st := range sts {
		quoted[i] = "'" + string(st) + "'"
	}
	return strings.Join(quoted, ", ")
}

var (
	errNotFound   = errors.New("no such submission")
	errWrongState = errors.New("submission is not in a state this action leaves")
)

// writeWait bounds each intake write's wait for the store's write
// connection.
const writeWait = 10 * time.Second

// submissions writes intake's rows. Every write is one store Update
// stamped from now, and a write that moves a submission to checking
// pokes wake.
type submissions struct {
	store     *store.Handle
	log       *slog.Logger
	staging   string
	now       func() time.Time
	freeBytes func(dir string) (uint64, error)
	// earliestAdmin names the owner of a collection the server creates.
	earliestAdmin func(context.Context, *store.Tx) (identity.UserID, bool, error)
	// sync flushes one file or directory to disk.
	sync func(path string) error
	// wake holds at most one poke. The store is the worker's queue, so a
	// poke only says to look, and one already waiting says the same.
	wake chan struct{}
	// admitWake is the admitter's poke, held the same way. Every write
	// that commits sends one, so an album that reached accepted is taken
	// without waiting for the sweep.
	admitWake chan struct{}
}

func newSubmissions(h *store.Handle, log *slog.Logger, staging string, now func() time.Time,
	earliestAdmin func(context.Context, *store.Tx) (identity.UserID, bool, error)) *submissions {
	return &submissions{
		store: h, log: log, staging: staging, now: now, freeBytes: fsys.FreeBytes,
		earliestAdmin: earliestAdmin, sync: syncPath, wake: make(chan struct{}, 1), admitWake: make(chan struct{}, 1),
	}
}

// update runs fn in one store Update, handing it the instant every row
// the write stamps carries. The instant is read inside the write, once
// it holds the store's write lock, so writes stamp in the order they
// commit, which the admitter's order reads (#237). A write that moved a
// submission to accepted pokes the admitter once it commits, and no
// other write does, so the admitter's own writes never wake it again.
func (s *submissions) update(ctx context.Context, fn func(ctx context.Context, tx *store.Tx, at int64) error) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	accepted := new(bool)
	ctx = context.WithValue(ctx, acceptedKey{}, accepted)
	err := s.store.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		*accepted = false
		return fn(ctx, tx, s.now().UnixMicro())
	})
	if err == nil && *accepted {
		nudge(s.admitWake)
	}
	return err
}

// acceptedKey keys the flag an update's context carries, which move sets
// when the write moves a submission to accepted.
type acceptedKey struct{}

// poke tells the worker to look at the queue without blocking.
func (s *submissions) poke() {
	nudge(s.wake)
}

// nudge sends c a poke unless one already waits there.
func nudge(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// submissionRequest is a member's request to create a submission.
type submissionRequest struct {
	manifest gate.Manifest
	// sourceNote and storeURL are optional, and empty stores NULL. The
	// [Service] has already refused a store URL that is not https.
	sourceNote, storeURL string
	// route is routeUnlisted for an album the member sends there; any
	// other album takes the main route, and separate tracks always take
	// the unlisted one.
	route intakeRoute
	// entered holds the album's names, and files each manifest file's,
	// in manifest order, as [Service] checked them. An empty name stores
	// NULL.
	entered entered
	files   []fileNames
}

// fileNames are the names a member gives one file.
type fileNames struct {
	artist, title string
}

// createdSubmission is a new submission's id and its files' ids, which
// the member uploads each file to.
type createdSubmission struct {
	id    id.ID
	files []createdFile
}

type createdFile struct {
	id   id.ID
	path string
}

// manifestError is a create refused by its manifest, carrying every
// reason found.
type manifestError struct {
	rejects gate.Rejects
}

func (e *manifestError) Error() string {
	return fmt.Sprintf("manifest refused: %d submission reasons, %d files", len(e.rejects.Submission), len(e.rejects.Files))
}

// create checks a member's manifest, then the create limits, and writes
// the submission with its reservation in one Update, so two creates can
// never each pass a limit that together they exceed. The manifest's
// reasons come back as a [*manifestError], the first failing limit as a
// [*limitError], and a malformed manifest as the gate's error.
//
// An album takes the main route unless n names the unlisted one, and
// separate tracks always take the unlisted one. Free space is read
// before the Update, the last thing create does outside it, so no
// syscall runs under the write lock.
func (s *submissions) create(ctx context.Context, uploader identity.UserID, n submissionRequest, lim limits) (createdSubmission, error) {
	route := routeDefault
	if n.manifest.Unit == gate.UnitTrack || n.route == routeUnlisted {
		route = routeUnlisted
	}
	free := s.readFree()
	var c createdSubmission
	err := s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		coll, err := routeCollection(ctx, tx, s.log, route, s.earliestAdmin)
		if err != nil {
			return err
		}
		policy := lim.policy
		if policy.Allowlist, err = effectiveAllowlist(tx.QueryRow(ctx, collectionAllowlist, coll), policy.Allowlist); err != nil {
			return err
		}
		refusal, err := gate.CheckManifest(n.manifest, policy)
		if err != nil {
			return err
		}
		if len(refusal.Submission) > 0 || len(refusal.Files) > 0 {
			return &manifestError{rejects: refusal}
		}

		// A clean manifest's sizes are non-negative and sum within the
		// album cap, so the total cannot overflow.
		var total int64
		for _, f := range n.manifest.Files {
			total += f.Size
		}
		if err := checkCreate(ctx, tx, uploader, total, lim, free); err != nil {
			return err
		}

		c = createdSubmission{id: id.New()}
		// database/sql binds a nil *int as NULL and any other as its value.
		_, err = tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
			source, source_note, store_url, entered_artist, entered_album, entered_year, entered_kind,
			declared_bytes, reserved_bytes, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.id, uploader, coll, string(n.manifest.Unit), string(n.manifest.Container), stateUploading,
			n.manifest.Source, nullable(n.sourceNote), nullable(n.storeURL),
			nullable(n.entered.artist), nullable(n.entered.album), n.entered.year, nullable(n.entered.kind), total, total, at, at)
		if err != nil {
			return fmt.Errorf("write submission: %w", err)
		}
		for i, f := range n.manifest.Files {
			file := createdFile{id: id.New(), path: f.Path}
			var names fileNames
			if i < len(n.files) {
				names = n.files[i]
			}
			_, err := tx.Exec(ctx, `INSERT INTO submission_files (id, submission_id, rel_path, size, role,
				entered_artist, entered_title) VALUES (?, ?, ?, ?, ?, ?, ?)`, file.id, c.id, []byte(f.Path), f.Size,
				roleOf(n.manifest.Container, f.Path), nullable(names.artist), nullable(names.title))
			if err != nil {
				return fmt.Errorf("write submission file: %w", err)
			}
			c.files = append(c.files, file)
		}
		return appendEvent(ctx, tx, c.id, at, string(stateUploading), "")
	})
	if err != nil {
		return createdSubmission{}, err
	}
	return c, nil
}

// roleOf is a declared file's role, which the server derives from the
// extension and never takes from a request.
func roleOf(c gate.Container, path string) role {
	switch {
	case c == gate.ContainerZip:
		return roleArchive
	case gate.IsAudio(path):
		return roleAudio
	}
	return roleExtra
}

// heldStates are the states that wait on the member: retry and cancel
// leave each, and the sweep expires each held past the hold. asked is
// not among them: it waits on an admin, however long they take.
var heldStates = []state{stateCheckUnfinished, statePushedBack, stateMatchUnavailable}

// unpackedStates are the open states in which staging holds a ZIP as its
// kept members, its archive spent.
var unpackedStates = []state{stateMatching, statePushedBack, stateAsked, stateMatchUnavailable, stateAccepted}

// retryTo is where retry sends a submission from each held state: a
// check that could not run is checked again, and an album whose match
// was not taken is matched again.
var retryTo = map[state]state{
	stateCheckUnfinished:  stateChecking,
	statePushedBack:       stateMatching,
	stateMatchUnavailable: stateMatching,
}

// retry moves the uploader's submission on by retryTo and pokes the
// worker.
func (s *submissions) retry(ctx context.Context, uploader identity.UserID, sub id.ID) error {
	err := s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		current, err := ownedState(ctx, tx, uploader, sub)
		if err != nil {
			return err
		}
		to, ok := retryTo[current]
		if !ok {
			return fmt.Errorf("%w: retry from %s", errWrongState, current)
		}
		return move(ctx, tx, sub, at, to, "", current)
	})
	if err != nil {
		return err
	}
	s.poke()
	return nil
}

// nameRelease stores the release the uploader named for their
// pushed-back album and moves it to matching, where the probe scores
// that release alone.
func (s *submissions) nameRelease(ctx context.Context, uploader identity.UserID, sub id.ID, r ops.Release) error {
	err := s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		current, err := ownedState(ctx, tx, uploader, sub)
		if err != nil {
			return err
		}
		if current != statePushedBack {
			return fmt.Errorf("%w: name_release from %s", errWrongState, current)
		}
		return matchAgainst(ctx, tx, sub, at, r, statePushedBack)
	})
	if err != nil {
		return err
	}
	s.poke()
	return nil
}

// matchAgainst stores r as the release named for sub and moves sub from
// from to matching.
func matchAgainst(ctx context.Context, tx *store.Tx, sub id.ID, at int64, r ops.Release, from state) error {
	stored, err := json.Marshal(namedRelease{Title: r.Title, Label: r.Label, Year: r.Year, Country: r.Country})
	if err != nil {
		return fmt.Errorf("encode the named release: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE submissions SET requested_release_id = ?, requested_release = ? WHERE id = ?`,
		r.ReleaseID, string(stored), sub); err != nil {
		return fmt.Errorf("write the named release: %w", err)
	}
	return move(ctx, tx, sub, at, stateMatching, "", from)
}

// entered is the form that places an album in the unlisted collection,
// its names trimmed. year is nil and kind empty when the form gives none.
type entered struct {
	artist, album string
	year          *int
	kind          string
}

// routeUnlisted places the uploader's pushed-back album in the unlisted
// route's collection under form's names.
func (s *submissions) routeUnlisted(ctx context.Context, uploader identity.UserID, sub id.ID, form entered) error {
	return s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		current, err := ownedState(ctx, tx, uploader, sub)
		if err != nil {
			return err
		}
		if current != statePushedBack {
			return fmt.Errorf("%w: route_unlisted from %s", errWrongState, current)
		}
		return s.acceptUnlisted(ctx, tx, sub, at, form, statePushedBack)
	})
}

// acceptUnlisted moves sub from from into the unlisted route's
// collection under form's names, clearing the match it was pushed back
// over, and accepts it there unless accept finds a twin. The staged
// bytes stay where they are.
func (s *submissions) acceptUnlisted(ctx context.Context, tx *store.Tx, sub id.ID, at int64, form entered, from state) error {
	coll, err := routeCollection(ctx, tx, s.log, routeUnlisted, s.earliestAdmin)
	if err != nil {
		return err
	}
	// database/sql binds a nil *int as NULL and any other as its value.
	if _, err := tx.Exec(ctx, `UPDATE submissions SET collection_id = ?, entered_artist = ?, entered_album = ?,
		entered_year = ?, entered_kind = ?, mb_release_id = NULL, match_candidate = NULL WHERE id = ?`,
		coll, form.artist, form.album, form.year, nullable(form.kind), sub); err != nil {
		return fmt.Errorf("route to the unlisted collection: %w", err)
	}
	to, reason, err := accept(ctx, tx, sub)
	if err != nil {
		return err
	}
	return move(ctx, tx, sub, at, to, reason, from)
}

// cancel ends the uploader's submission while it uploads, waits on a
// check that could not run, or waits on the member or an admin after
// its match, and closes its open ask.
func (s *submissions) cancel(ctx context.Context, uploader identity.UserID, sub id.ID) error {
	return s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if _, err := ownedState(ctx, tx, uploader, sub); err != nil {
			return err
		}
		if err := move(ctx, tx, sub, at, stateCancelled, "", append([]state{stateUploading, stateAsked}, heldStates...)...); err != nil {
			return err
		}
		return queue.CloseAsk(ctx, tx, sub, queue.AskCancelled, at)
	})
}

// expire ends submission sub in one of from, recording reason: the
// sweep's windows, or the startup pass finding its staged bytes gone.
// Only the second ends an asked submission, so an ask it closes is gone.
func (s *submissions) expire(ctx context.Context, sub id.ID, reason string, from ...state) error {
	return s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if err := move(ctx, tx, sub, at, stateExpired, reason, from...); err != nil {
			return err
		}
		return queue.CloseAsk(ctx, tx, sub, queue.AskGone, at)
	})
}

// ownedState is submission sub's state, or errNotFound unless uploader
// uploaded it, so another member's id reads as an unknown one. A
// folder-admit run's row is no member's to act on, the member it names
// included.
func ownedState(ctx context.Context, tx *store.Tx, uploader identity.UserID, sub id.ID) (state, error) {
	var current state
	err := tx.QueryRow(ctx, `SELECT state FROM submissions WHERE id = ? AND user_id = ? AND job_id IS NULL`,
		sub, uploader).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read submission state: %w", err)
	}
	return current, nil
}

// move compare-and-sets submission sub from one of from to to and
// appends to's event at the next seq. It returns errNotFound for no
// such submission and errWrongState for one in no state of from, and
// the caller returns either, so its Update discards everything else it
// wrote. A move that ends a submission drops its held tracks' tags, and
// one that ends an accepted submission without admitting it releases the
// tracks held against it.
func move(ctx context.Context, tx *store.Tx, sub id.ID, at int64, to state, reason string, from ...state) error {
	var current state
	err := tx.QueryRow(ctx, `SELECT state FROM submissions WHERE id = ?`, sub).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return fmt.Errorf("read submission state: %w", err)
	}
	if !slices.Contains(from, current) {
		return fmt.Errorf("%w: %s to %s", errWrongState, current, to)
	}
	if _, err := tx.Exec(ctx, `UPDATE submissions SET state = ?, updated_at = ? WHERE id = ? AND state = ?`,
		to, at, sub, current); err != nil {
		return fmt.Errorf("move submission to %s: %w", to, err)
	}
	if flag, ok := ctx.Value(acceptedKey{}).(*bool); ok && to == stateAccepted {
		*flag = true
	}
	if to.terminal() {
		if err := dropHeldTags(ctx, tx, sub); err != nil {
			return err
		}
	}
	if current == stateAccepted && to.terminal() && to != stateAdmitted {
		if err := releaseHeld(ctx, tx, sub); err != nil {
			return err
		}
	}
	return appendEvent(ctx, tx, sub, at, string(to), reason)
}

// appendEvent writes an event for submission sub at the seq after its
// latest. kind must be a state or the stalled event: the column carries
// no CHECK, so a new state needs no table rebuild, and this is where
// the vocabulary is closed.
func appendEvent(ctx context.Context, tx *store.Tx, sub id.ID, at int64, kind, reason string) error {
	if !slices.Contains(states, state(kind)) && kind != eventStalled {
		return fmt.Errorf("event kind %q is outside the journey's vocabulary", kind)
	}
	_, err := tx.Exec(ctx, `INSERT INTO submission_events (id, submission_id, seq, at, kind, reason)
		SELECT ?, ?, coalesce(max(seq), 0) + 1, ?, ?, ? FROM submission_events WHERE submission_id = ?`,
		id.New(), sub, at, kind, nullable(reason), sub)
	if err != nil {
		return fmt.Errorf("append %s event: %w", kind, err)
	}
	return nil
}

// nullID binds the zero id as NULL, which `id IS NOT ?` leaves every
// row past.
func nullID(v id.ID) any {
	if v.IsZero() {
		return nil
	}
	return v
}

// nullable stores an empty string as NULL.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

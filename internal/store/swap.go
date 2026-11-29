package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// discardedPrefix begins the name of a current store a restore moved
// aside unopened, in snapshots/. No prune matches it, and the check for
// a lost database never names it as a store to restore.
const discardedPrefix = "discarded-"

// sidecars are every file SQLite may keep beside a database, in either
// journal mode.
var sidecars = []string{"-wal", "-shm", "-journal"}

// inUseHint closes every refusal of a current store another process
// may still hold.
const inUseHint = "another process may have the database open"

// discardHint closes every refusal a restore with --discard-current
// would pass.
const discardHint = "restore --discard-current moves the current files aside"

// currentFound is what a restore found at db/ before it wrote its
// record.
type currentFound int

const (
	// currentUnsettled is a session that has not quiesced the current
	// store.
	currentUnsettled currentFound = iota

	// currentAbsent is a db/ holding no database and no sidecar.
	currentAbsent

	// currentQuiesced is a current store left in rollback-journal mode
	// with no sidecar, ready to be renamed whole.
	currentQuiesced

	// currentDiscard is a current store to be moved aside unopened.
	currentDiscard
)

// quiesce readies the store at path to be renamed as one file. On a
// maintenance connection, which leaves the journal mode as the file
// has it, it checkpoints the WAL into the database and truncates it,
// then leaves WAL mode, whose last close deletes the -wal and -shm. It
// refuses a file that is not a marked store, naming --discard-current,
// and refuses naming another process when the checkpoint reports a
// reader, the switch answers SQLITE_BUSY, or the switch answers any
// mode but delete. It closes the connection before it returns.
func quiesce(ctx context.Context, path string, busyTimeout time.Duration) (err error) {
	db, err := openMaintenanceConn(path, busyTimeout)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	var marker, version int64
	err = db.QueryRowContext(ctx, "SELECT application_id, user_version FROM pragma_application_id, pragma_user_version").Scan(&marker, &version)
	if err != nil {
		return fmt.Errorf("current store %s cannot be opened: %v: %s", path, err, discardHint)
	}
	if marker != storeMarker {
		return fmt.Errorf("current store %s is not a dubplate store (application_id %#x): %s", path, marker, discardHint)
	}

	// The busy column names a reader holding an old snapshot before
	// the switch below fails less specifically on the same reader.
	busy, _, _, err := checkpointTruncate(ctx, db)
	if err != nil {
		return fmt.Errorf("quiesce %s: %w", path, err)
	}
	if busy {
		return fmt.Errorf("quiesce %s: a reader kept the checkpoint from finishing: %s", path, inUseHint)
	}
	var mode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode=DELETE").Scan(&mode); err != nil {
		err = classifyErr(err)
		if errors.Is(err, ErrWriteBusy) {
			return fmt.Errorf("quiesce %s: leave WAL mode: %v: %s", path, err, inUseHint)
		}
		return fmt.Errorf("quiesce %s: leave WAL mode: %w", path, err)
	}
	if mode != "delete" {
		return fmt.Errorf("quiesce %s: journal mode %s after the switch to delete: %s", path, mode, inUseHint)
	}
	return nil
}

// presentSidecars names each of suffixes that exists beside path.
func presentSidecars(path string, suffixes []string) ([]string, error) {
	var present []string
	for _, suffix := range suffixes {
		ok, err := pathExists(path + suffix)
		if err != nil {
			return nil, err
		}
		if ok {
			present = append(present, path+suffix)
		}
	}
	return present, nil
}

// Quiesce readies the current store in db/ to be renamed as one file,
// before the restore records its intent. It checkpoints the store's WAL
// into the database and leaves WAL mode, so the store is one file with
// no -wal or -shm beside it, and refuses, naming another process, when
// any other connection holds the store or a sidecar remains after the
// close. A store newer than this binary is quiesced too, since a
// restore may roll it back. A database that is not a marked store, or
// a sidecar in db/ beside no database, is refused naming
// --discard-current.
//
// With discard, Quiesce opens nothing: the swap moves every current
// file aside unopened, and only after the record names them, so a
// crash between leaves them in db/.
func (s *RestoreSession) Quiesce(ctx context.Context, discard bool) error {
	if s.intent != nil {
		return fmt.Errorf("quiesce: restore-intent record %s exists, so the current store was settled before it", s.leaf.restoreIntentPath)
	}
	db := s.leaf.dbPath
	current, err := pathExists(db)
	if err != nil {
		return err
	}
	present, err := presentSidecars(db, sidecars)
	if err != nil {
		return err
	}
	switch {
	case discard:
		if slices.Contains(present, db+"-journal") {
			return fmt.Errorf("quiesce: %s-journal exists, which the discard does not move: %s", db, manualRecovery)
		}
		s.current = currentAbsent
		if current || len(present) > 0 {
			s.current = currentDiscard
		}
		return nil
	case !current && len(present) > 0:
		return fmt.Errorf("quiesce: found %s beside no database %s: %s", strings.Join(present, ", "), db, discardHint)
	case !current:
		s.current = currentAbsent
		return nil
	}

	if err := quiesce(ctx, db, s.busyTimeout); err != nil {
		return err
	}
	left, err := presentSidecars(db, sidecars)
	if err != nil {
		return err
	}
	if len(left) > 0 {
		return fmt.Errorf("quiesce %s: found %s after the close: %s", db, strings.Join(left, ", "), inUseHint)
	}
	s.current = currentQuiesced
	return nil
}

// discardedPath is where a restore stamped stamp moves an unopenable
// current database, in l's snapshots/; its sidecars go beside it.
func (l leaf) discardedPath(stamp string) string {
	return filepath.Join(l.snapshotsDir, discardedPrefix+stamp+dbSuffix)
}

// A move renames one leaf file.
type move struct {
	from, to string
}

// manualRecovery closes a refusal restore --resume cannot get past.
const manualRecovery = "recover the leaf by hand as the runbook's restore-intent procedure describes"

// SwapOut is the swap's first half: it sets the current store aside,
// renaming the quiesced database to its pre-restore copy in
// snapshots/, or moving the database, its -wal, and its -shm, each
// when present and in that order, to their discarded names there. It
// returns the path each file moved to. A leaf with no current store
// moves nothing.
//
// SwapOut acts only on a record in state swap, and decides from which
// of the files the record names exist, so a resume after a crash
// anywhere in the swap takes up where it stopped. On a resume it
// first judges the incoming store against this binary, refusing one
// newer, since the binary may have changed since the record was
// written. It refuses every combination a swap cannot leave.
func (s *RestoreSession) SwapOut(ctx context.Context) ([]string, error) {
	r := s.intent
	switch {
	case r == nil:
		return nil, errors.New("no restore-intent record to swap from: record the restore before the swap")
	case r.State != intentSwap:
		return nil, fmt.Errorf("swap: restore-intent record %s is in state %s, past the swap", s.leaf.restoreIntentPath, r.State)
	}
	moves, in, err := s.leaf.swapPlan(r)
	if err != nil {
		return nil, err
	}
	if s.resumed {
		if err := s.recheckVersion(ctx, in); err != nil {
			return nil, err
		}
	}
	var moved []string
	for _, m := range moves {
		if err := os.Rename(m.from, m.to); err != nil {
			return moved, fmt.Errorf("swap: set the current store aside: %w", err)
		}
		moved = append(moved, m.to)
	}
	if len(moves) > 0 {
		// The incoming rename replaces nothing only if these renames
		// reached the disk first.
		if err := errors.Join(syncDir(s.leaf.dbDir), syncDir(s.leaf.snapshotsDir)); err != nil {
			return moved, err
		}
	}
	s.setAside = true
	return moved, nil
}

// recheckVersion refuses an incoming store newer than this binary: the
// stage, verified again, while it is in staging/, and db/'s store once
// the swap has renamed it there.
func (s *RestoreSession) recheckVersion(ctx context.Context, staged bool) error {
	if staged {
		_, err := s.VerifyStage(ctx)
		return err
	}
	c, err := classify(ctx, s.leaf, s.busyTimeout, s.files)
	if err != nil {
		return err
	}
	if head := len(s.files); c.version > head {
		return fmt.Errorf("swap: %w", newerRestored(s.leaf.dbPath, c.version, head))
	}
	return nil
}

// SwapIn is the swap's second half, after [RestoreSession.SwapOut]: it
// renames the incoming store from staging/ to db/, unless a crash left
// it already there, and then syncs snapshots/, db/, and staging/, so
// every rename of the swap is durable. It refuses while a current file
// is still to be set aside.
func (s *RestoreSession) SwapIn() error {
	if !s.setAside {
		return errors.New("swap in: the current store is not set aside: run SwapOut first")
	}
	moves, in, err := s.leaf.swapPlan(s.intent)
	if err != nil {
		return err
	}
	if len(moves) > 0 {
		return fmt.Errorf("swap in: %s is still to be set aside", moves[0].from)
	}
	if in {
		if err := os.Rename(s.stage, s.leaf.dbPath); err != nil {
			return fmt.Errorf("swap in: %w", err)
		}
	}
	return errors.Join(syncDir(s.leaf.snapshotsDir), syncDir(s.leaf.dbDir), syncDir(s.leaf.stagingDir))
}

// swapPlan is what remains of the swap r records, decided from which
// of the files it names exist: the moves that set the current store
// aside, and whether the incoming store in staging/ is still to be
// renamed into db/. A swap that has finished plans nothing. It refuses
// every combination a swap cannot have left, naming each file and
// whether it exists, and refuses before the incoming store would land
// beside a sidecar the plan does not move.
func (l leaf) swapPlan(r *intentRecord) (moves []move, in bool, err error) {
	incoming := filepath.Join(l.stagingDir, r.Incoming)
	aside := l.asideMoves(r)
	names := []string{incoming}
	if aside == nil {
		names = append(names, l.dbPath)
	}
	for _, m := range aside {
		names = append(names, m.from, m.to)
	}
	exists := make(map[string]bool, len(names))
	for _, p := range names {
		if exists[p], err = pathExists(p); err != nil {
			return nil, false, err
		}
	}

	staged, current := exists[incoming], exists[l.dbPath]
	ok := false
	switch {
	case r.DiscardCurrent:
		moves, in, ok = discardPlan(aside, exists, staged)
	case r.PreRestore != "":
		if moves, in, ok, err = l.preRestorePlan(aside, exists, staged, current); err != nil {
			return nil, false, err
		}
	default:
		in, ok = staged && !current, staged != current
	}
	if !ok {
		return nil, false, l.unknownSwap(names, exists)
	}
	if !in {
		return moves, false, nil
	}
	if err := l.refuseStaleSidecars(moves); err != nil {
		return nil, false, err
	}
	return moves, true, nil
}

// asideMoves returns the moves that set r's current store aside: the
// database and its sidecars to the discarded path for a record owing a
// discard, or the database alone to its snapshot for one with a
// pre-restore snapshot. Any other record returns nil.
func (l leaf) asideMoves(r *intentRecord) []move {
	switch {
	case r.DiscardCurrent:
		var aside []move
		discarded := l.discardedPath(r.Stamp)
		for _, suffix := range []string{"", "-wal", "-shm"} {
			aside = append(aside, move{from: l.dbPath + suffix, to: discarded + suffix})
		}
		return aside
	case r.PreRestore != "":
		return []move{{from: l.dbPath, to: filepath.Join(l.snapshotsDir, r.PreRestore)}}
	}
	return nil
}

// preRestorePlan is swapPlan for a record with a pre-restore snapshot,
// whose one aside move copies the database to it. It refuses a current
// store with a sidecar while the move is still to be made.
func (l leaf) preRestorePlan(aside []move, exists map[string]bool, staged, current bool) (moves []move, in, ok bool, err error) {
	switch copied := exists[aside[0].to]; {
	case staged && current && !copied:
		// The quiesce left the current store without sidecars, so
		// one here was written after the record.
		written, err := presentSidecars(l.dbPath, sidecars)
		if err != nil {
			return nil, false, false, err
		}
		if len(written) > 0 {
			return nil, false, false, fmt.Errorf("restore-intent record %s (state swap): found %s beside the current store: a process wrote to it after the record: %s", l.restoreIntentPath, strings.Join(written, ", "), manualRecovery)
		}
		return aside, true, true, nil
	case staged && !current && copied:
		return nil, true, true, nil
	case !staged && current && copied:
		return nil, false, true, nil
	}
	return nil, false, false, nil
}

// refuseStaleSidecars refuses a sidecar of the current store that
// moves leaves in db/: SQLite would apply it to the incoming store.
func (l leaf) refuseStaleSidecars(moves []move) error {
	var stale []string
	for _, suffix := range sidecars {
		p := l.dbPath + suffix
		if slices.ContainsFunc(moves, func(m move) bool { return m.from == p }) {
			continue
		}
		ok, err := pathExists(p)
		if err != nil {
			return err
		}
		if ok {
			stale = append(stale, p)
		}
	}
	if len(stale) > 0 {
		return fmt.Errorf("restore-intent record %s (state swap): the incoming store would land beside %s: %s", l.restoreIntentPath, strings.Join(stale, ", "), manualRecovery)
	}
	return nil
}

// discardPlan is swapPlan for a record owing a discard, whose aside
// moves are the database's, then its -wal's, then its -shm's. While the
// incoming store waits in staging/, each current file still in db/ is
// to be moved, and no file may be in both places; once the incoming
// store is in db/, some current file must already have moved: the
// database, or a sidecar when db/ held no database.
func discardPlan(aside []move, exists map[string]bool, staged bool) (moves []move, in, ok bool) {
	if !staged {
		discarded := slices.ContainsFunc(aside, func(m move) bool { return exists[m.to] })
		return nil, false, exists[aside[0].from] && discarded
	}
	for _, m := range aside {
		if exists[m.from] && exists[m.to] {
			return nil, false, false
		}
		if exists[m.from] {
			moves = append(moves, m)
		}
	}
	return moves, true, true
}

// unknownSwap refuses a swap whose files are in no state a swap
// leaves, naming each file and whether it exists.
func (l leaf) unknownSwap(names []string, exists map[string]bool) error {
	found := make([]string, len(names))
	for i, p := range names {
		found[i] = p + " absent"
		if exists[p] {
			found[i] = p + " present"
		}
	}
	return fmt.Errorf("restore-intent record %s (state swap) names files in no state a swap leaves (%s): %s", l.restoreIntentPath, strings.Join(found, ", "), manualRecovery)
}

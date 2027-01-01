package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// childActionEnv and childStateDirEnv tell a re-executed test binary
// which write TestInspectChildWrite makes, and on which store.
const (
	childActionEnv   = "DUBPLATE_STORE_TEST_CHILD"
	childStateDirEnv = "DUBPLATE_STORE_TEST_CHILD_STATE_DIR"
)

// TestInspectChildWrite is not a test on its own: it does nothing
// unless a parent test re-executes the binary naming it. The child
// makes the write that decides the store's state with automatic
// checkpoints off, and exits without closing, so the write lives only
// in the -wal the way a crashed or still-running process leaves it.
func TestInspectChildWrite(t *testing.T) {
	action := os.Getenv(childActionEnv)
	if action == "" {
		return
	}
	l := newLeaf(os.Getenv(childStateDirEnv))
	h, err := openHandle(l, 0, openBusy)
	if err != nil {
		t.Fatalf("child open: %v", err)
	}
	ctx := context.Background()
	if _, err := h.write.ExecContext(ctx, "PRAGMA wal_autocheckpoint = 0"); err != nil {
		t.Fatalf("child autocheckpoint off: %v", err)
	}
	switch action {
	case "older":
		if err := migrate(ctx, h, l, readMigrationsT(t, migrationSourceThrough(t, 2)), defaultOpts()); err != nil {
			t.Fatalf("child migrate: %v", err)
		}
	case "newer":
		if _, err := h.write.ExecContext(ctx, futureLedgerRow); err != nil {
			t.Fatalf("child newer: %v", err)
		}
	default:
		t.Fatalf("child action %q", action)
	}
	os.Exit(0)
}

// runChildWrite re-executes the test binary to make action's write on
// stateDir's store, leaving it in a hot -wal.
func runChildWrite(t *testing.T, stateDir, action string) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestInspectChildWrite$", "-test.count=1")
	cmd.Env = append(os.Environ(), childActionEnv+"="+action, childStateDirEnv+"="+stateDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child %s: %v\n%s", action, err, out)
	}
	info, err := os.Stat(newLeaf(stateDir).dbPath + "-wal")
	if err != nil || info.Size() == 0 {
		t.Fatalf("child %s left no hot -wal: %v", action, err)
	}
}

// TestInspect_HotWAL is spec criterion 15's in-package half: inspect
// reports an absent, an older, and a newer store by name and leaves the
// database file's bytes and mode unchanged. The older and newer stores
// carry the write that decides their state only in a hot -wal, so the
// reported version proves inspect read through it, and a read that
// checkpoints on close would change the main file.
func TestInspect_HotWAL(t *testing.T) {
	tests := []struct {
		name        string
		through     int
		child       string
		wantState   State
		wantVersion int
		wantPending []string
	}{
		{name: "absent", wantState: StateAbsent},
		{name: "older", through: 1, child: "older", wantState: StateOlder, wantVersion: 2, wantPending: []string{"0003_catalog.sql", "0004_settings.sql", "0005_routed.sql", "0006_intake.sql", "0007_snake_case.sql", "0008_pictures.sql", "0009_artist_photos.sql", "0010_picture_walks.sql", "0011_gate_facts.sql", "0012_catalog.sql", "0013_matched.sql", "0014_cover_hash.sql", "0015_origin.sql", "0016_app_passwords.sql", "0017_wire_ids.sql", "0018_search.sql", "0019_served.sql", "0020_shares.sql", "0021_member_state.sql", "0022_share_lookup.sql", "0023_removal_ends_access.sql", "0024_decision_queue.sql"}}, // migration names; gitleaks:allow
		{name: "newer", through: binaryHead, child: "newer", wantState: StateNewer, wantVersion: 25},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stateDir := t.TempDir()
			if tt.through == 0 {
				r := Inspect(context.Background(), InspectOptions{StateDir: stateDir, BusyTimeout: openBusy})
				if r.State != tt.wantState {
					t.Errorf("state = %v (%s), want %v", r.State, r.Reason, tt.wantState)
				}
				if left := listDir(t, stateDir); len(left) != 0 {
					t.Errorf("inspect created %q", left)
				}
				return
			}
			l := buildStore(t, stateDir, tt.through)
			runChildWrite(t, stateDir, tt.child)
			hash := hashFile(t, l.dbPath)
			before, err := os.Stat(l.dbPath)
			if err != nil {
				t.Fatal(err)
			}

			r := Inspect(context.Background(), InspectOptions{StateDir: stateDir, BusyTimeout: openBusy})
			if r.State != tt.wantState {
				t.Errorf("state = %v (%s), want %v", r.State, r.Reason, tt.wantState)
			}
			if r.StoreVersion != tt.wantVersion || r.BinaryVersion != binaryHead {
				t.Errorf("versions = store %d, binary %d; want %d, %d", r.StoreVersion, r.BinaryVersion, tt.wantVersion, binaryHead)
			}
			if !slices.Equal(r.Pending, tt.wantPending) {
				t.Errorf("pending = %q, want %q", r.Pending, tt.wantPending)
			}
			if hashFile(t, l.dbPath) != hash {
				t.Error("the database file's bytes changed")
			}
			after, err := os.Stat(l.dbPath)
			if err != nil {
				t.Fatal(err)
			}
			if after.Mode() != before.Mode() {
				t.Errorf("mode = %v, want %v unchanged", after.Mode(), before.Mode())
			}
		})
	}
}

// TestInspect_EveryOtherState produces each remaining report state once
// from a real fixture.
func TestInspect_EveryOtherState(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(t *testing.T, stateDir string)
		euid       int
		wantState  State
		wantReason string
	}{
		{
			name: "restore in progress",
			setup: func(t *testing.T, stateDir string) {
				l := buildStore(t, stateDir, binaryHead)
				if err := os.WriteFile(l.restoreIntentPath, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantState:  StateRestoreInProgress,
			wantReason: "docs/server-runbook.md",
		},
		{
			name: "busy",
			setup: func(t *testing.T, stateDir string) {
				takeRawExclusive(t, buildStore(t, stateDir, binaryHead).lockPath)
			},
			wantState:  StateBusy,
			wantReason: "store.lock: ",
		},
		{
			name: "not a store",
			setup: func(t *testing.T, stateDir string) {
				l := newLeaf(stateDir)
				if err := l.create(stateDir); err != nil {
					t.Fatal(err)
				}
				precreateFile(t, l.dbPath)
			},
			wantState:  StateNotAStore,
			wantReason: "start serve to finish creating it",
		},
		{
			name:       "refused, owner",
			setup:      func(t *testing.T, stateDir string) { buildStore(t, stateDir, binaryHead) },
			euid:       os.Geteuid() + 1,
			wantState:  StateRefused,
			wantReason: "with the server's environment file loaded",
		},
		{
			name:      "current",
			setup:     func(t *testing.T, stateDir string) { buildStore(t, stateDir, binaryHead) },
			wantState: StateCurrent,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stateDir := t.TempDir()
			tt.setup(t, stateDir)
			if tt.euid != 0 {
				withGeteuid(t, tt.euid)
			}

			r := Inspect(context.Background(), InspectOptions{StateDir: stateDir, BusyTimeout: openBusy})
			if r.State != tt.wantState {
				t.Errorf("state = %v (%s), want %v", r.State, r.Reason, tt.wantState)
			}
			if !strings.Contains(r.Reason, tt.wantReason) {
				t.Errorf("reason %q does not name %q", r.Reason, tt.wantReason)
			}
			if tt.wantState == StateCurrent && r.StoreVersion != binaryHead {
				t.Errorf("store version = %d, want %d", r.StoreVersion, binaryHead)
			}
		})
	}
}

// TestInspect_AbsentLeafSkipsOwnerCheck: a state directory with no
// leaf is absent whatever uid asks, since there is nothing yet to own.
// The euid differs from the state directory's owner, so an owner check
// on the absent branch would refuse.
func TestInspect_AbsentLeafSkipsOwnerCheck(t *testing.T) {
	stateDir := t.TempDir()
	withGeteuid(t, os.Geteuid()+1)
	r := Inspect(context.Background(), InspectOptions{StateDir: stateDir, BusyTimeout: openBusy})
	if r.State != StateAbsent {
		t.Errorf("state = %v (%s), want absent", r.State, r.Reason)
	}
}

// TestInspect_FUSEWarns: a store on FUSE opens and reports its state,
// carrying a warning that names FUSE.
func TestInspect_FUSEWarns(t *testing.T) {
	stateDir := t.TempDir()
	buildStore(t, stateDir, binaryHead)
	orig := statfsFunc
	t.Cleanup(func() { statfsFunc = orig })
	statfsFunc = func(_ string, st *syscall.Statfs_t) error {
		st.Type = fuseSuperMagic
		return nil
	}

	r := Inspect(context.Background(), InspectOptions{StateDir: stateDir, BusyTimeout: openBusy})
	if r.State != StateCurrent {
		t.Errorf("state = %v (%s), want current", r.State, r.Reason)
	}
	if !strings.Contains(r.Warning, "FUSE") {
		t.Errorf("warning %q does not name FUSE", r.Warning)
	}
}

// TestStateString pins each state's printed name, which status lines
// carry.
func TestStateString(t *testing.T) {
	want := map[State]string{
		StateAbsent:            "absent",
		StateRestoreInProgress: "restore in progress",
		StateBusy:              "busy",
		StateNotAStore:         "not a store",
		StateRefused:           "refused",
		StateOlder:             "older",
		StateNewer:             "newer",
		StateCurrent:           "current",
		0:                      "unknown",
	}
	for s, name := range want {
		if got := s.String(); got != name {
			t.Errorf("State(%d).String() = %q, want %q", int(s), got, name)
		}
	}
}

// TestInspect_Facts: a current store reports its -wal size, the free
// space on its filesystem, and the count and size of its copies, a
// backup reference not among them. Fixture: a write handle held open,
// so the -wal holds the insert.
func TestInspect_Facts(t *testing.T) {
	stateDir := currentStore(t)
	l := newLeaf(stateDir)
	h := writeHandle(t, stateDir)
	if err := insertJob(deadline(t, 5*time.Second), h, "scan"); err != nil {
		t.Fatalf("insert job: %v", err)
	}

	if err := os.WriteFile(filepath.Join(l.snapshotsDir, "pre-migrate-v1.db"), []byte("five!"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.snapshotsDir, "pre-restore-20260101T000000.000000Z.db"), []byte("seven!!"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.snapshotsDir, "notes.txt"), []byte("not a copy"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.WriteBackupRef("20260925T120000.000000Z", "remote:path"); err != nil {
		t.Fatalf("WriteBackupRef: %v", err)
	}

	wal, err := os.Stat(l.dbPath + "-wal")
	if err != nil || wal.Size() == 0 {
		t.Fatalf("fixture needs a non-empty -wal: %v", err)
	}
	r := Inspect(context.Background(), InspectOptions{StateDir: stateDir, BusyTimeout: openBusy})
	if r.State != StateCurrent || r.Facts == nil {
		t.Fatalf("inspect = %v (%s), facts %v, want current with facts", r.State, r.Reason, r.Facts)
	}
	f := r.Facts
	if f.WALSize != wal.Size() {
		t.Errorf("-wal size = %d, want %d", f.WALSize, wal.Size())
	}
	if !f.FreeKnown || f.FreeBytes == 0 {
		t.Errorf("free space = %d (known %v), want a positive known count", f.FreeBytes, f.FreeKnown)
	}
	if f.Copies != 2 || f.CopiesSize != 12 {
		t.Errorf("copies = %d totaling %d bytes, want 2 totaling 12", f.Copies, f.CopiesSize)
	}
}

// TestInspect_FactsEdges: a failed statfs reads unknown without
// failing the inspection, and no copy reads 0 and 0.
func TestInspect_FactsEdges(t *testing.T) {
	stateDir := currentStore(t)
	l := newLeaf(stateDir)
	orig := statfsFunc
	t.Cleanup(func() { statfsFunc = orig })
	statfsFunc = func(path string, st *syscall.Statfs_t) error {
		if path == l.root {
			return syscall.EIO
		}
		return orig(path, st)
	}

	r := Inspect(context.Background(), InspectOptions{StateDir: stateDir, BusyTimeout: openBusy})
	if r.State != StateCurrent || r.Facts == nil {
		t.Fatalf("inspect = %v (%s), facts %v, want current with facts", r.State, r.Reason, r.Facts)
	}
	if f := *r.Facts; f.FreeKnown || f.FreeBytes != 0 || f.Copies != 0 || f.CopiesSize != 0 {
		t.Errorf("facts = %+v, want free space unknown and no copies", f)
	}
}

// TestReadFacts_AbsentWAL: a store with no -wal reads a size of 0.
// Inspect's own read-only connection creates an empty -wal before the
// facts are read, so the absent state is met here directly.
func TestReadFacts_AbsentWAL(t *testing.T) {
	stateDir := currentStore(t)
	l := newLeaf(stateDir)
	// The last close checkpoints the store and leaves a zero-byte -wal,
	// which no connection now holds.
	if err := os.Remove(l.dbPath + "-wal"); err != nil {
		t.Fatalf("remove the empty -wal: %v", err)
	}

	f, err := readFacts(context.Background(), l, InspectOptions{BusyTimeout: openBusy}, binaryHead)
	if err != nil {
		t.Fatalf("readFacts: %v", err)
	}
	if f.WALSize != 0 {
		t.Errorf("-wal size = %d, want 0", f.WALSize)
	}
}

// TestInspect_NewerStoreHasNoFacts: this binary cannot trust a newer
// store's schema, so it reads none of its facts and runs no reader.
func TestInspect_NewerStoreHasNoFacts(t *testing.T) {
	stateDir := t.TempDir()
	l := buildStore(t, stateDir, binaryHead)
	rawExec(t, l.dbPath, futureLedgerRow)

	ran := false
	read := func(context.Context, Querier, int) error { ran = true; return nil }
	r := Inspect(context.Background(), InspectOptions{StateDir: stateDir, BusyTimeout: openBusy, Readers: []Reader{read}})
	if r.State != StateNewer {
		t.Fatalf("inspect = %v (%s), want newer", r.State, r.Reason)
	}
	if r.Facts != nil {
		t.Errorf("facts = %+v, want none for a newer store", r.Facts)
	}
	if ran {
		t.Error("a reader ran against a newer store")
	}
}

// TestInspect_Readers: Inspect runs its readers in order, each with the
// store's version and a connection that reads the store, on an older
// store as on a current one. Fixture state: the ledger table holds a
// row per applied migration, so a reader handed some other database
// reads a different count.
func TestInspect_Readers(t *testing.T) {
	for _, through := range []int{factsVersion, binaryHead} {
		t.Run(fmt.Sprintf("through %d", through), func(t *testing.T) {
			stateDir := t.TempDir()
			buildStore(t, stateDir, through)

			var order []string
			read := func(name string) Reader {
				return func(ctx context.Context, q Querier, version int) error {
					var applied int
					if err := q.QueryRowContext(ctx, "SELECT count(*) FROM migrations").Scan(&applied); err != nil {
						return err
					}
					order = append(order, fmt.Sprintf("%s v%d n%d", name, version, applied))
					return nil
				}
			}
			r := Inspect(context.Background(), InspectOptions{
				StateDir:    stateDir,
				BusyTimeout: openBusy,
				Readers:     []Reader{read("first"), read("second")},
			})
			if r.Facts == nil {
				t.Fatalf("inspect = %v (%s), want facts", r.State, r.Reason)
			}
			want := []string{
				fmt.Sprintf("first v%d n%d", through, through),
				fmt.Sprintf("second v%d n%d", through, through),
			}
			if !slices.Equal(order, want) {
				t.Errorf("readers ran %q, want %q", order, want)
			}
		})
	}
}

// TestInspect_ReaderErrorRefuses: a reader's error refuses the
// inspection naming it, leaves no facts, and stops the readers after
// it.
func TestInspect_ReaderErrorRefuses(t *testing.T) {
	stateDir := currentStore(t)
	errRead := errors.New("the table is unreadable")
	later := false
	r := Inspect(context.Background(), InspectOptions{
		StateDir:    stateDir,
		BusyTimeout: openBusy,
		Readers: []Reader{
			func(context.Context, Querier, int) error { return errRead },
			func(context.Context, Querier, int) error { later = true; return nil },
		},
	})
	if r.State != StateRefused || !strings.Contains(r.Reason, errRead.Error()) {
		t.Errorf("inspect = %v (%s), want refused naming %q", r.State, r.Reason, errRead)
	}
	if r.Facts != nil {
		t.Errorf("facts = %+v, want none for a refused inspection", r.Facts)
	}
	if later {
		t.Error("a reader after the failing one ran")
	}
}

func TestRefusal_KeepsCause(t *testing.T) {
	cause := errors.New("disk read failed")
	inner := refusal(StateNotAStore, "inner")
	err := refusal(StateRefused, "read store: %w: %w", cause, inner)

	if !errors.Is(err, cause) {
		t.Errorf("errors.Is(refusal, cause) = false; the cause left the chain")
	}
	if got := (Report{}).withError(err).State; got != StateRefused {
		t.Errorf("withError state = %v, want %v: the outer refusal must win", got, StateRefused)
	}
}

package jobs

import (
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/backup"
	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
)

// defaultPolicy is the policy reader a test fills in when it does not
// set its own, returning each registry default literally:
// DUBPLATE_BACKUP_GUARD_FRACTION at 0.5, DUBPLATE_BACKUP_SNAPSHOT_KEEP
// at 14, and DUBPLATE_BACKUP_ARCHIVE_RETENTION at 2160h.
func defaultPolicy(context.Context) (backup.Policy, error) {
	return backup.Policy{GuardFraction: 0.5, SnapshotKeep: 14, ArchiveRetention: 2160 * time.Hour}, nil
}

// backupConfig returns a Config with a fresh store and every backup
// reader at its passing default, for a test to override the one
// reader it means to fail.
func backupConfig(t *testing.T) Config {
	t.Helper()
	_, h := newStore(t)
	return Config{
		Now:       time.Now,
		Store:     h,
		Retention: defaultRetention,
		Backup: BackupConfig{
			Enabled:     true,
			Remote:      "name:dir",
			LibraryRoot: t.TempDir(),
			Policy:      defaultPolicy,
		},
		Logger: slog.New(slog.DiscardHandler),
	}
}

// TestNew_RefusesNilBackupPolicy pins that New refuses a nil backup
// policy reader while backup is on, taking no lease, and allows one
// while backup is off.
func TestNew_RefusesNilBackupPolicy(t *testing.T) {
	t.Run("enabled", func(t *testing.T) {
		dir, h := newStore(t)
		r, err := New(context.Background(), Config{Store: h, Now: time.Now, Retention: defaultRetention, Backup: BackupConfig{Enabled: true}, Logger: slog.New(slog.DiscardHandler)})
		if err == nil {
			_ = r.Close()
		}
		if want := "open job runner: nil backup policy"; err == nil || err.Error() != want {
			t.Fatalf("New() = %v, want %q", err, want)
		}
		if names := leaseNames(t, dir); len(names) != 0 {
			t.Errorf("leases/ holds %v after a refused New, want nothing", names)
		}
	})

	t.Run("disabled", func(t *testing.T) {
		_, h := newStore(t)
		r, err := New(context.Background(), Config{Store: h, Now: time.Now, Retention: defaultRetention, Logger: slog.New(slog.DiscardHandler)})
		if err != nil {
			t.Fatalf("New() = %v, want a runner: Policy may be nil while backup is off", err)
		}
		_ = r.Close()
	})
}

// TestStartBackup_ReaderErrorNoRecord pins the "Backup start ... a
// stored key outside its bounds" row for each of the four values a
// backup start reads before it queues a record: a start refuses on
// the failing reader's own error and leaves no job record. The
// retention reader fails by a literal error; each backup key fails by
// its own stored row outside its bounds, read through
// [backup.PolicyFrom] with the other two keys at their defaults, and
// the refusal names that key.
func TestStartBackup_ReaderErrorNoRecord(t *testing.T) {
	t.Run("Retention", func(t *testing.T) {
		wantErr := errors.New("value outside its bounds")
		cfg := backupConfig(t)
		cfg.Retention = func(context.Context) (time.Duration, error) { return 0, wantErr }
		r, err := New(context.Background(), cfg)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		t.Cleanup(func() { _ = r.Close() })

		_, err = r.StartBackup(deadline(t), testActor)
		if !errors.Is(err, wantErr) {
			t.Fatalf("StartBackup() = %v, want it to wrap %v", err, wantErr)
		}
		if n := countRecords(t, r.store); n != 0 {
			t.Errorf("%d records after a refused start, want 0", n)
		}
	})

	tests := []struct {
		key   string
		value string
	}{
		{key: "DUBPLATE_BACKUP_GUARD_FRACTION", value: "0.1"},
		{key: "DUBPLATE_BACKUP_SNAPSHOT_KEEP", value: "2"},
		{key: "DUBPLATE_BACKUP_ARCHIVE_RETENTION", value: "1h"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			cfg := backupConfig(t)
			reg := config.NewRegistry()
			store.Register(reg)
			backup.Register(reg)
			cfg.Backup.Policy = backup.PolicyFrom(settings.NewAccessor(cfg.Store, reg))
			seedSettingRow(t, cfg.Store, tt.key, tt.value)
			r, err := New(context.Background(), cfg)
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			t.Cleanup(func() { _ = r.Close() })

			_, err = r.StartBackup(deadline(t), testActor)
			re, ok := errors.AsType[*settings.ReadError](err)
			if !ok || re.Key != tt.key {
				t.Fatalf("StartBackup() = %v, want a read error naming %s", err, tt.key)
			}
			if n := countRecords(t, r.store); n != 0 {
				t.Errorf("%d records after a refused start, want 0", n)
			}
		})
	}
}

// TestStartBackup_PolicySeesTheCallersContext pins that the backup
// policy read runs on the context StartBackup was given, so a canceled
// request stops it.
func TestStartBackup_PolicySeesTheCallersContext(t *testing.T) {
	type ctxKey struct{}
	ctx := context.WithValue(deadline(t), ctxKey{}, "caller")
	saw := false
	cfg := backupConfig(t)
	cfg.Backup.Policy = func(ctx context.Context) (backup.Policy, error) {
		saw = ctx.Value(ctxKey{}) == "caller"
		return defaultPolicy(ctx)
	}
	r, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	if _, err := r.StartBackup(ctx, testActor); err != nil {
		t.Fatalf("StartBackup: %v", err)
	}
	if !saw {
		t.Error("the policy reader did not run on the caller's context")
	}
}

// TestNew_BindsBackupBody pins the backup kind's binding: a start
// through [New] runs the backup body with the configuration's remote
// and library root, each refused in turn before rclone runs.
func TestNew_BindsBackupBody(t *testing.T) {
	if _, err := exec.LookPath("rclone"); err != nil {
		t.Fatalf("rclone is a prerequisite of this test: %v", err)
	}
	absent := filepath.Join(t.TempDir(), "absent")
	tests := []struct {
		name     string
		remote   string
		root     string
		wantCode string
		wantMsg  string
	}{
		{name: "remote", remote: "no-colon", root: absent, wantCode: "remote_invalid", wantMsg: `"no-colon"`},
		{name: "library root", remote: "name:dir", root: absent, wantCode: "library_missing", wantMsg: absent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, h := newStore(t)
			r, err := New(context.Background(), Config{
				Now:       time.Now,
				Store:     h,
				Retention: defaultRetention,
				Backup: BackupConfig{
					Enabled: true, Remote: tt.remote, LibraryRoot: tt.root,
					Policy: defaultPolicy,
				},
				Logger: slog.New(slog.DiscardHandler),
			})
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			jobID, err := r.StartBackup(deadline(t), testActor)
			if err != nil {
				t.Fatalf("StartBackup: %v", err)
			}
			if err := r.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			rec := mustRecord(t, h, jobID[:])
			if rec.state != "failed" || rec.code != tt.wantCode || !strings.Contains(rec.message, tt.wantMsg) {
				t.Errorf("record = %s, %q, %q; want failed, %q, naming %q", rec.state, rec.code, rec.message, tt.wantCode, tt.wantMsg)
			}
		})
	}
}

// TestBackupConfigFrom proves the assembler fills each field of the
// backup configuration from its own source: the flag and the remote
// from the loaded wall, the library root from its wall row, the
// pictures leaf under the state directory, and the policy from the
// store, each of its values a stored non-default one so a value read
// from the wrong key shows.
func TestBackupConfigFrom(t *testing.T) {
	_, h := newStore(t)
	reg := config.NewRegistry()
	store.Register(reg)
	backup.Register(reg)
	cfg, err := config.Load([]string{
		"DUBPLATE_LIBRARY_ROOT=/srv/music/library",
		"DUBPLATE_STATE_DIR=/var/lib/dubplate",
		"DUBPLATE_SITE_NAME=Test Group",
		"DUBPLATE_ADMIN_EMAIL=admin@example.org",
		"DUBPLATE_BACKUP_ENABLED=true",
		"DUBPLATE_BACKUP_REMOTE=offsite:dubplate",
	}, reg)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	seedSettingRow(t, h, "DUBPLATE_BACKUP_GUARD_FRACTION", "0.9")
	seedSettingRow(t, h, "DUBPLATE_BACKUP_SNAPSHOT_KEEP", "3")
	seedSettingRow(t, h, "DUBPLATE_BACKUP_ARCHIVE_RETENTION", "168h")

	got := BackupConfigFrom(cfg, settings.NewAccessor(h, reg))

	if !got.Enabled {
		t.Error("Enabled = false, want true")
	}
	if got.Remote != "offsite:dubplate" {
		t.Errorf("Remote = %q, want %q", got.Remote, "offsite:dubplate")
	}
	if got.LibraryRoot != "/srv/music/library" {
		t.Errorf("LibraryRoot = %q, want %q", got.LibraryRoot, "/srv/music/library")
	}
	if got.PicturesDir != "/var/lib/dubplate/pictures" {
		t.Errorf("PicturesDir = %q, want %q", got.PicturesDir, "/var/lib/dubplate/pictures")
	}
	want := backup.Policy{GuardFraction: 0.9, SnapshotKeep: 3, ArchiveRetention: 168 * time.Hour}
	if p, err := got.Policy(t.Context()); err != nil || p != want {
		t.Errorf("Policy = %+v, %v, want %+v", p, err, want)
	}
}

// TestStartBackup_FlagOff pins spec criterion 8's start half: the
// start answers unavailable with the exact reason, writes no record,
// and takes no kind lease.
func TestStartBackup_FlagOff(t *testing.T) {
	dir, h := newStore(t)
	r, err := New(context.Background(), Config{Store: h, Now: time.Now, Retention: defaultRetention, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	_, err = r.StartBackup(deadline(t), testActor)
	var opsErr *ops.Error
	if !errors.As(err, &opsErr) || !errors.Is(err, ops.CodeUnavailable) {
		t.Fatalf("StartBackup() = %v, want an unavailable *ops.Error", err)
	}
	if opsErr.Reason != "backup integration disabled" {
		t.Errorf("reason = %q, want %q", opsErr.Reason, "backup integration disabled")
	}
	if n := countRecords(t, h); n != 0 {
		t.Errorf("%d records after a refused start, want 0", n)
	}
	if !onlyLease(t, dir, r.lease.Instance()) {
		t.Errorf("leases/ holds %v, want only the instance lease %s", leaseNames(t, dir), r.lease.Instance())
	}
}

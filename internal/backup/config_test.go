package backup_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/backup"
	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
)

// TestPolicyFrom proves the policy reader reads each backup key: with
// no stored row it returns the registry defaults, and once an env_seed
// row exists for one key it returns that row's non-default value in
// that key's field alone. Each stored value sits at or above its
// floor. A canceled context fails the read.
func TestPolicyFrom(t *testing.T) {
	defaults := backup.Policy{GuardFraction: 0.5, SnapshotKeep: 14, ArchiveRetention: 2160 * time.Hour}
	tests := []struct {
		name string
		key  string
		seed string
		want backup.Policy
	}{
		{
			name: "backup guard fraction", key: "DUBPLATE_BACKUP_GUARD_FRACTION", seed: "0.9",
			want: backup.Policy{GuardFraction: 0.9, SnapshotKeep: 14, ArchiveRetention: 2160 * time.Hour},
		},
		{
			name: "backup snapshot keep", key: "DUBPLATE_BACKUP_SNAPSHOT_KEEP", seed: "3",
			want: backup.Policy{GuardFraction: 0.5, SnapshotKeep: 3, ArchiveRetention: 2160 * time.Hour},
		},
		{
			name: "backup archive retention", key: "DUBPLATE_BACKUP_ARCHIVE_RETENTION", seed: "168h",
			want: backup.Policy{GuardFraction: 0.5, SnapshotKeep: 14, ArchiveRetention: 168 * time.Hour},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := openWrite(t, newStateDir(t))
			policy := backup.PolicyFrom(policyAccessor(h))
			if got, err := policy(context.Background()); err != nil || got != defaults {
				t.Fatalf("policy with no row = %+v, %v, want the defaults %+v", got, err, defaults)
			}
			seedSettingRow(t, h, tt.key, tt.seed)
			if got, err := policy(context.Background()); err != nil || got != tt.want {
				t.Errorf("policy after an env_seed %s row = %+v, %v, want %+v", tt.key, got, err, tt.want)
			}
		})
	}

	t.Run("canceled context", func(t *testing.T) {
		h := openWrite(t, newStateDir(t))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if got, err := backup.PolicyFrom(policyAccessor(h))(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("policy on a canceled context = %+v, %v, want context.Canceled", got, err)
		}
	})
}

// policyAccessor returns an accessor over h whose registry declares
// the backup settings.
func policyAccessor(h *store.Handle) *settings.Accessor {
	reg := config.NewRegistry()
	store.Register(reg)
	backup.Register(reg)
	return settings.NewAccessor(h, reg)
}

// seedSettingRow writes key as a literal env_seed settings row and
// bumps the generation, in one transaction: production writes a
// settings row only through the seed apply, so a test seeds one
// directly by literal SQL.
func seedSettingRow(t *testing.T, h *store.Handle, key, value string) {
	t.Helper()
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO settings (key, value, source, seed_value, actor, updated_at)
VALUES (?, ?, 'env_seed', ?, 'fixture', 1)`, key, value, value)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE settings_generation SET generation = generation + 1 WHERE singleton = 1`)
		return err
	})
	if err != nil {
		t.Fatalf("seed setting %s: %v", key, err)
	}
}

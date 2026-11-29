package settings

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// errNoGeneration reports a store whose settings_generation table has
// lost its one row, so no cache could ever see a change.
var errNoGeneration = errors.New("settings_generation holds no row")

// Apply runs the seed rule for reg's settings against h's store and
// environ, and writes the result in one transaction: each changed row,
// an audit row per change, and one generation bump when anything
// changed. When the rule refuses, it writes nothing and returns the
// joined refusal. now stamps every row it writes, and log receives a
// line per change once the transaction commits.
//
// The rows are read inside the write's own transaction, so a write
// another process commits between the read and the write cannot be
// overwritten. Every row it writes carries [SourceEnvSeed].
//
// h.Update refuses a context with no deadline, so ctx must carry one.
func Apply(ctx context.Context, h *store.Handle, reg *config.Registry, environ []string, now time.Time, log *slog.Logger) error {
	var ev Evaluation
	err := h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		rows, err := readTxRows(ctx, tx)
		if err != nil {
			return err
		}

		ev = evaluate(reg, environ, rows)
		if ev.Err != nil {
			return ev.Err
		}
		return writeChanges(ctx, tx, ev.Outcomes, now)
	})
	if err != nil {
		return err
	}

	for _, o := range ev.Outcomes {
		if o.Change != ChangeNone {
			log.Info("setting "+o.Change.String(), "key", o.Key, "outcome", o.Report)
		}
	}
	return nil
}

// writeChanges writes every changed outcome's row and audit row
// through tx, then bumps the settings generation once if anything
// changed.
func writeChanges(ctx context.Context, tx *store.Tx, outcomes []Outcome, now time.Time) error {
	at := now.UnixMicro()
	changed := false
	for _, o := range outcomes {
		// oldValue and newValue stay nil, stored as NULL, for a seed
		// from no row and a removal to none.
		var oldValue, newValue any
		var err error
		switch o.Change {
		case ChangeNone:
			continue
		case ChangeSeed:
			newValue = o.Env
			_, err = tx.Exec(ctx, `INSERT INTO settings (key, value, source, seed_value, actor, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)`, o.Key, o.Env, SourceEnvSeed, o.Env, seedAuthor.actor, at)
		case ChangeReseed:
			oldValue, newValue = o.Stored.Value, o.Env
			_, err = tx.Exec(ctx, `UPDATE settings SET value = ?, seed_value = ?, actor = ?, updated_at = ?
				WHERE key = ? AND source = ?`, o.Env, o.Env, seedAuthor.actor, at, o.Key, SourceEnvSeed)
		case ChangeRemove:
			oldValue = o.Stored.Value
			_, err = tx.Exec(ctx, `DELETE FROM settings WHERE key = ? AND source = ?`, o.Key, SourceEnvSeed)
		}
		if err != nil {
			return fmt.Errorf("%s: write %s: %w", o.Key, o.Change, err)
		}
		if err := insertAudit(ctx, tx, at, o.Change.String(), seedAuthor, o.Key, oldValue, newValue); err != nil {
			return fmt.Errorf("%s: audit %s: %w", o.Key, o.Change, err)
		}
		changed = true
	}
	if !changed {
		return nil
	}

	return bumpGeneration(ctx, tx)
}

// readTxRows reads every settings row through tx, so the rows a write
// decides on are the ones it writes over.
func readTxRows(ctx context.Context, tx *store.Tx) ([]Row, error) {
	rs, err := tx.Query(ctx, selectRows)
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	rows, err := scanRows(rs)
	if closeErr := rs.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	return rows, nil
}

// The kinds a settings_audit row records.
const (
	auditSet    = "set"
	auditReset  = "reset"
	auditSeed   = "seed"
	auditReseed = "reseed"
	auditRemove = "remove"
)

// An author is who a settings_audit row records as making a change.
type author struct {
	actor, channel string
}

// seedAuthor is the author of every change the seed rule writes.
var seedAuthor = author{actor: "system", channel: "env_seed"}

func authorOf(by identity.Actor) author {
	return author{actor: by.String(), channel: by.Channel().String()}
}

// insertAudit writes one settings_audit row through tx. A nil oldValue
// or newValue is stored as NULL.
func insertAudit(ctx context.Context, tx *store.Tx, at int64, kind string, by author, key string, oldValue, newValue any) error {
	_, err := tx.Exec(ctx, `INSERT INTO settings_audit (id, at, kind, actor, channel, key, old_value, new_value)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id.New(), at, kind, by.actor, by.channel, key, oldValue, newValue)
	return err
}

// bumpGeneration advances the settings generation every Accessor
// compares against.
func bumpGeneration(ctx context.Context, tx *store.Tx) error {
	res, err := tx.Exec(ctx, `UPDATE settings_generation SET generation = generation + 1 WHERE singleton = 1`)
	if err != nil {
		return fmt.Errorf("bump settings_generation: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("bump settings_generation: %w", cmp.Or(err, errNoGeneration))
	}
	return nil
}

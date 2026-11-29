package settings

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/store"
)

// A Source names where a setting's value comes from.
type Source string

// The sources a settings row or a [Result] names. A row's source column
// holds only [SourceAdmin] or [SourceEnvSeed]: a key whose value is the
// registry default has no row.
const (
	// SourceAdmin is a value an administrator set.
	SourceAdmin Source = "admin"
	// SourceEnvSeed is a value the seed rule wrote from the environment.
	SourceEnvSeed Source = "env_seed"
	// SourceEnvironment is the serving environment's own value.
	SourceEnvironment Source = "environment"
	// SourceDefault is the registry default, no row being stored.
	SourceDefault Source = "default"
)

// selectRows reads every settings row, in key order so an evaluation's
// orphan list is stable.
const selectRows = `SELECT key, value, source, seed_value, actor, updated_at
	FROM settings ORDER BY key`

// A Row is one settings row as the store holds it.
type Row struct {
	Key   string
	Value string
	// Source is SourceEnvSeed for a value the environment seeded and
	// SourceAdmin for one an administrator set.
	Source Source
	// SeedValue is the environment seed the row's value came from or,
	// on an admin row, replaced. It is empty when the row records
	// none; an environment seed is never empty, since an empty
	// environment value counts as unset.
	SeedValue string
	Actor     string
	UpdatedAt time.Time
}

// A Change is what the seed rule does to one setting's row.
type Change int

const (
	// ChangeNone leaves the row, or its absence, as it is.
	ChangeNone Change = iota
	// ChangeSeed writes a row for a key the store held none for.
	ChangeSeed
	// ChangeReseed replaces an environment-seeded row's value.
	ChangeReseed
	// ChangeRemove deletes an environment-seeded row, returning the key to
	// the registry default.
	ChangeRemove
)

// String returns c's name as a settings audit row's kind records it.
func (c Change) String() string {
	switch c {
	case ChangeNone:
		return "unchanged"
	case ChangeSeed:
		return auditSeed
	case ChangeReseed:
		return auditReseed
	case ChangeRemove:
		return auditRemove
	default:
		return fmt.Sprintf("Change(%d)", int(c))
	}
}

// An Outcome is the seed rule's verdict on one registered setting.
type Outcome struct {
	Key string
	// Stored is the key's row before the seed, or nil when the store
	// holds none.
	Stored *Row
	// Env is the environment's value for Key, as set, and EnvSet
	// reports whether it is set at all. A later entry wins over an
	// earlier one, and an empty value is unset.
	Env    string
	EnvSet bool
	// Value is the value in force once the seed applies, in string
	// form, or empty when Err is set.
	Value  string
	Change Change
	// Err is why the seed rule refuses Key, or nil when it does not.
	Err error
	// Report states the outcome in a sentence.
	Report string
}

// An Evaluation is the seed rule's verdict on a whole store.
type Evaluation struct {
	// Outcomes holds one outcome per registered setting, in
	// declaration order.
	Outcomes []Outcome
	// Orphans holds the rows no registered setting claims. The seed
	// rule never writes them.
	Orphans []Row
	// Err joins every refusal, each key's and each correlated rule's,
	// or is nil when the seed applies as a whole.
	Err error
}

// Evaluate runs the seed rule for reg's settings against the rows h
// holds and the environment in environ, as [os.Environ] lists it. It
// reads through h's read pool and writes nothing. The returned error
// reports a failed read; a refusal is the Evaluation's Err.
func Evaluate(ctx context.Context, h *store.Handle, reg *config.Registry, environ []string) (Evaluation, error) {
	rows, err := readRows(ctx, h.Query)
	if err != nil {
		return Evaluation{}, err
	}
	return evaluate(reg, environ, rows), nil
}

// EvaluateFacts runs the seed rule for reg's settings against facts,
// rows a [Facts.Reader] already read, and the environment in environ.
// It opens no connection of its own. When facts marks the settings
// table absent, the rule runs against an empty row set, which is the
// table serve's first seed into it will meet: every environment value
// is bounded and compared now, so a value that start would refuse is
// refused here first.
func EvaluateFacts(reg *config.Registry, environ []string, facts Facts) Evaluation {
	if facts.Absent {
		return evaluate(reg, environ, nil)
	}
	return evaluate(reg, environ, facts.Rows)
}

// readRows reads every settings row through query, a read pool's
// query method.
func readRows(ctx context.Context, query func(ctx context.Context, query string, args ...any) (*sql.Rows, error)) ([]Row, error) {
	rs, err := query(ctx, selectRows)
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	defer func() { _ = rs.Close() }()
	rows, err := scanRows(rs)
	if err == nil {
		err = rs.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	return rows, nil
}

// rowScanner is the iteration both a read-pool query's [sql.Rows] and
// a write transaction's [store.Rows] offer.
type rowScanner interface {
	Next() bool
	Scan(dest ...any) error
}

// scanRows scans every settings row rs yields. The caller checks the
// iteration's own error.
func scanRows(rs rowScanner) ([]Row, error) {
	var rows []Row
	for rs.Next() {
		var (
			r      Row
			source string
			seed   sql.NullString
			at     int64
		)
		if err := rs.Scan(&r.Key, &r.Value, &source, &seed, &r.Actor, &at); err != nil {
			return nil, err
		}
		r.Source = Source(source)
		// A store below 0007 still spells the seeded source env-seed,
		// which the current settings CHECK refuses, so only an older
		// store's inspection can read it. Its rows read as the
		// migration will leave them.
		if r.Source == "env-seed" {
			r.Source = SourceEnvSeed
		}
		r.SeedValue = seed.String
		r.UpdatedAt = time.UnixMicro(at).UTC()
		rows = append(rows, r)
	}
	return rows, nil
}

// evaluate is the seed rule: each setting's outcome from its stored
// row and its environment value, then every correlated rule over the
// values in force after the whole seed, never over the stored rows or
// a partly applied set.
func evaluate(reg *config.Registry, environ []string, rows []Row) Evaluation {
	settings := reg.Settings()
	byKey := make(map[string]*Row, len(rows))
	var ev Evaluation
	for i := range rows {
		r := &rows[i]
		if _, ok := reg.Setting(r.Key); ok {
			byKey[r.Key] = r
			continue
		}
		ev.Orphans = append(ev.Orphans, *r)
	}

	var refusals []error
	inForce := make(map[string]string, len(settings))
	outcomeIdx := make(map[string]int, len(settings))
	for _, s := range settings {
		o := outcome(s, environ, byKey[s.Key])
		outcomeIdx[s.Key] = len(ev.Outcomes)
		ev.Outcomes = append(ev.Outcomes, o)
		if o.Err != nil {
			refusals = append(refusals, o.Err)
			continue
		}
		inForce[s.Key] = o.Value
	}

	for _, rule := range reg.CorrelatedRules() {
		values := make(map[string]string, len(rule.Keys))
		for _, key := range rule.Keys {
			v, ok := inForce[key]
			if !ok {
				// The key refused on its own, so it has no value in
				// force to compare; its own refusal is reported.
				break
			}
			values[key] = v
		}
		if len(values) < len(rule.Keys) {
			continue
		}
		if err := rule.Check(values); err != nil {
			// Every key the rule names carries the refusal on its own
			// outcome, so a reader of one key's row still sees the
			// pair the rule compared and why.
			wrapped := fmt.Errorf("correlated rule %q: %w", rule.Name, err)
			refusals = append(refusals, wrapped)
			for _, key := range rule.Keys {
				idx := outcomeIdx[key]
				ev.Outcomes[idx] = ev.Outcomes[idx].refuse(wrapped)
			}
		}
	}
	ev.Err = errors.Join(refusals...)
	return ev
}

// outcome decides s's verdict from its stored row, nil when the store
// holds none, and its environment value. Every comparison reads the
// row's value, the value in force, never its seed value. A bound
// applies to the value in force after the seed, so an out-of-bounds
// environment-seeded row that the environment re-seeds or removes is
// healed rather than refused.
func outcome(s config.Setting, environ []string, stored *Row) Outcome {
	o := Outcome{Key: s.Key, Stored: stored}
	o.Env, o.EnvSet = config.Lookup(environ, s.Key)

	var errs []error
	if o.EnvSet {
		if err := s.Validate(o.Env); err != nil {
			errs = append(errs, fmt.Errorf("environment seed refused: %w", err))
		}
	}
	if stored != nil {
		if _, err := parse(s.Kind, stored.Value); err != nil {
			refused := unparseable{text: cmp.Or(s.Validate(stored.Value), err).Error(), err: err}
			errs = append(errs, resetHint(storedRefusal(stored.Source, refused), s.Key, stored))
		}
		if stored.Source != SourceEnvSeed && stored.Source != SourceAdmin {
			errs = append(errs, unknownSource(s.Key, stored.Source))
		}
	}
	if len(errs) > 0 {
		return o.refuse(errors.Join(errs...))
	}

	switch {
	case stored == nil && !o.EnvSet:
		o.Value = s.Default
		o.Report = fmt.Sprintf("no stored value; the default %s is in force", strconv.Quote(s.Default))
	case stored == nil:
		o.Value, o.Change = o.Env, ChangeSeed
		o.Report = fmt.Sprintf("seeds %s from the environment", strconv.Quote(o.Env))
	case stored.Source == SourceEnvSeed && !o.EnvSet:
		o.Value, o.Change = s.Default, ChangeRemove
		o.Report = fmt.Sprintf("the environment no longer sets it; returns from %s to the default %s",
			strconv.Quote(stored.Value), strconv.Quote(s.Default))
	case stored.Source == SourceEnvSeed && equal(s.Kind, o.Env, stored.Value):
		o.Value = stored.Value
		o.Report = fmt.Sprintf("seeded value %s is in force and the environment agrees", strconv.Quote(stored.Value))
	case stored.Source == SourceEnvSeed:
		o.Value, o.Change = o.Env, ChangeReseed
		o.Report = fmt.Sprintf("re-seeds from %s to %s from the environment", strconv.Quote(stored.Value), strconv.Quote(o.Env))
	case o.EnvSet && !equal(s.Kind, o.Env, stored.Value):
		errs = append(errs, fmt.Errorf("%s: the environment seeds %s but an administrator set %s; unset %s, or set it to %s, or clear the administrator's value by running %s",
			s.Key, strconv.Quote(o.Env), strconv.Quote(stored.Value), s.Key, strconv.Quote(stored.Value), resetCommand(s.Key)))
	default:
		o.Value = stored.Value
		o.Report = fmt.Sprintf("the administrator's value %s is in force", strconv.Quote(stored.Value))
	}

	// A stored value stays in force when the seed leaves its row
	// unchanged, as it always leaves an administrator's, so its bounds
	// apply. The environment's value was validated above and the
	// default at registration.
	if stored != nil && o.Change == ChangeNone {
		if err := s.Validate(stored.Value); err != nil {
			errs = append(errs, resetHint(storedRefusal(stored.Source, err), s.Key, stored))
		}
	}
	if len(errs) > 0 {
		return o.refuse(errors.Join(errs...))
	}
	return o
}

// resetHint appends to err, a refusal of stored's value, the verb that
// clears it when stored is an administrator's row. An env_seed row
// takes no hint: a reset leaves it in place, and the environment heals
// it at the next seed.
func resetHint(err error, key string, stored *Row) error {
	if stored.Source != SourceAdmin {
		return err
	}
	return fmt.Errorf("%w; clear the administrator's value with: %s", err, resetCommand(key))
}

// resetCommand is the command line that clears key's administrator row.
func resetCommand(key string) string {
	return "dubplate-server settings reset " + key
}

// storedRefusal is the refusal of a stored row's value, the row's
// source naming whose value it was.
func storedRefusal(source Source, err error) error {
	return fmt.Errorf("stored %s value refused: %w", source, err)
}

func unknownSource(key string, source Source) error {
	return fmt.Errorf("%s: stored row has unknown source %q", key, source)
}

// unparseable is a stored value's refusal: the setting's own text for
// it, with the parse failure behind it for a caller to branch on.
type unparseable struct {
	text string
	err  error
}

func (u unparseable) Error() string { return u.text }
func (u unparseable) Unwrap() error { return u.err }

// refuse returns o refused for err.
func (o Outcome) refuse(err error) Outcome {
	o.Value, o.Change, o.Err = "", ChangeNone, err
	o.Report = "refused: " + err.Error()
	return o
}

// parse reads s under kind as [config.Kind.Parse] does, except
// that a float may be NaN or infinite: outcome parses stored rows that
// never passed a validator, and a stored non-finite row must parse so
// that a re-seed can heal it rather than refuse it.
func parse(kind config.Kind, s string) (any, error) {
	if kind == config.KindFloat {
		return strconv.ParseFloat(s, 64)
	}
	return kind.Parse(s)
}

// equal reports whether a and b parse to the same value under kind,
// so "60m" equals "1h". A value that does not parse equals nothing.
func equal(kind config.Kind, a, b string) bool {
	va, errA := parse(kind, a)
	vb, errB := parse(kind, b)
	return errA == nil && errB == nil && va == vb
}

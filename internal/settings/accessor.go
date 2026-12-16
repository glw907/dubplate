package settings

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/store"
)

// An Accessor serves typed reads of the settings a registry declares,
// from one store. It caches the store's settings rows and, on every
// read, compares the store's settings generation with the one it
// cached under, reloading when they differ, so a change any process
// commits is seen by the next read. It is safe for concurrent use.
//
// A setting read before a write enters [store.Handle.Update] is the
// value in force for that operation; read it outside the callback.
type Accessor struct {
	h   *store.Handle
	reg *config.Registry

	mu         sync.Mutex
	loaded     bool
	generation int64
	rows       map[string]Row
}

// NewAccessor returns an accessor over h for the settings registered
// on reg.
func NewAccessor(h *store.Handle, reg *config.Registry) *Accessor {
	return &Accessor{h: h, reg: reg}
}

// Int returns the value in force for s, a KindInt setting.
func (a *Accessor) Int(ctx context.Context, s config.Setting) (int, error) {
	return read[int](ctx, a, s, config.KindInt)
}

// Duration returns the value in force for s, a KindDuration setting.
func (a *Accessor) Duration(ctx context.Context, s config.Setting) (time.Duration, error) {
	return read[time.Duration](ctx, a, s, config.KindDuration)
}

// Float returns the value in force for s, a KindFloat setting.
func (a *Accessor) Float(ctx context.Context, s config.Setting) (float64, error) {
	return read[float64](ctx, a, s, config.KindFloat)
}

// String returns the value in force for s, a KindString setting.
func (a *Accessor) String(ctx context.Context, s config.Setting) (string, error) {
	return read[string](ctx, a, s, config.KindString)
}

// Bool returns the value in force for s, a KindBool setting.
func (a *Accessor) Bool(ctx context.Context, s config.Setting) (bool, error) {
	return read[bool](ctx, a, s, config.KindBool)
}

// read returns s's value in force parsed under kind, which parses to
// T, refusing a setting a's registry does not declare or declares
// under another kind. Every failure is a [*ReadError] naming s.
func read[T any](ctx context.Context, a *Accessor, s config.Setting, kind config.Kind) (T, error) {
	v, err := parsed[T](ctx, a, s, kind)
	if err != nil {
		return v, &ReadError{Key: s.Key, Err: err}
	}
	return v, nil
}

func parsed[T any](ctx context.Context, a *Accessor, s config.Setting, kind config.Kind) (T, error) {
	var zero T
	registered, ok := a.reg.Setting(s.Key)
	if !ok {
		return zero, errors.New("not a registered setting")
	}
	if registered.Kind != kind {
		return zero, fmt.Errorf("a %v setting read as %v", registered.Kind, kind)
	}
	v, err := a.value(ctx, registered)
	if err != nil {
		return zero, err
	}
	value, err := kind.Parse(v)
	if err != nil {
		return zero, err
	}
	typed, ok := value.(T)
	if !ok {
		return zero, fmt.Errorf("%v parses to %T, not %T", kind, value, zero)
	}
	return typed, nil
}

// value returns s's value in force: its stored row's value, or the
// registry default when the store holds none. A stored value that
// does not parse or falls outside s's bounds is an error, never a
// silent default. Only s's own row is validated, so another key's bad
// row does not fail this read.
func (a *Accessor) value(ctx context.Context, s config.Setting) (string, error) {
	// The generation is read before the rows, and the rows are cached
	// under it. Each read-pool call is its own snapshot, so a write
	// landing between the two reads leaves newer rows under an older
	// generation, which the next read reloads; the other order could
	// cache older rows under a newer generation and serve them until
	// some later write. The same order lets the reads run outside mu:
	// a racing swap can leave older rows cached, but generations only
	// rise, so the next read sees the mismatch and reloads.
	var generation int64
	if err := a.h.QueryRow(ctx, `SELECT generation FROM settings_generation WHERE singleton = 1`).Scan(&generation); err != nil {
		return "", fmt.Errorf("read settings_generation: %w", err)
	}

	a.mu.Lock()
	rows, fresh := a.rows, a.loaded && generation == a.generation
	a.mu.Unlock()

	if !fresh {
		loaded, err := readRows(ctx, a.h.Query)
		if err != nil {
			return "", err
		}
		rows = make(map[string]Row, len(loaded))
		for _, r := range loaded {
			rows[r.Key] = r
		}
		a.mu.Lock()
		a.rows, a.generation, a.loaded = rows, generation, true
		a.mu.Unlock()
	}

	r, ok := rows[s.Key]
	if !ok {
		return s.Default, nil
	}
	if err := s.Validate(r.Value); err != nil {
		return "", storedRefusal(r.Source, err)
	}
	return r.Value, nil
}

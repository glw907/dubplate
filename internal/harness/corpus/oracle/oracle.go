// Package oracle drives beets against a [cassette.Case]. The Go half
// here owns a run: the rendered config profile, the replay
// [stub.Server], and one Python process per call. The scripts beside
// it own everything that knows beets, so a future beets bump edits
// only this package. The scripts run under the uv-pinned venv in
// tools/venv, which the repository gate never requires.
package oracle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/glw907/dubplate/internal/harness"
	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// venvEnvVar names the environment variable that overrides the pinned
// venv's location (tools/venv/README.md).
const venvEnvVar = "DUBPLATE_ORACLE_VENV"

// Options configures one run.
type Options struct {
	Venv string // pinned uv venv whose python3 runs every script
	Dir  string // case directory the replay stub serves; required by every call that takes a case
}

// DefaultVenv returns the pinned venv's path: the value of
// DUBPLATE_ORACLE_VENV when it is set, or tools/venv/.venv under the
// repository root. It does not check that the venv exists.
func DefaultVenv() (string, error) {
	if v := os.Getenv(venvEnvVar); v != "" {
		return v, nil
	}
	root, err := harness.RepoRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "tools", "venv", ".venv"), nil
}

// Derive runs the oracle for one case: it renders the case's config
// profile with the stub's MusicBrainz host substituted, starts a
// replay [stub.Server] over the case's captured responses in
// opts.Dir, launches exactly one derive_oracle.py process with
// PYTHONHASHSEED=0 in its environment, and decodes and validates the
// record before returning it. The stub's unanswered requests are left
// in opts.Dir's miss file whether or not the run succeeds.
//
// Derive fails loudly, never silently, when the shim's echoed
// evaluation date disagrees with c.EvalDate, when the shim omits its
// config hash, its thresholds document, or its weights document, or
// when the rendered profile does not load exactly one metadata-source
// plugin.
func Derive(ctx context.Context, c *cassette.Case, opts Options) (*cassette.Outcome, error) {
	raw, err := deriveRaw(ctx, c, opts)
	var exp *cassette.Outcome
	if err == nil {
		exp, err = decodeOutcome(raw, c.EvalDate)
	}
	if err != nil {
		return nil, fmt.Errorf("oracle: derive %s: %w", c.ID, err)
	}
	return exp, nil
}

func decodeOutcome(raw []byte, evalDate string) (*cassette.Outcome, error) {
	var exp cassette.Outcome
	if err := json.Unmarshal(raw, &exp); err != nil {
		return nil, fmt.Errorf("decode shim output: %w", err)
	}
	if exp.EchoedDate != evalDate {
		return nil, fmt.Errorf("shim echoed date %q, case wants %q", exp.EchoedDate, evalDate)
	}
	if exp.ConfigHash == "" {
		return nil, errors.New("shim omitted its config hash")
	}
	if err := requireKeys(raw, "thresholds", "weights"); err != nil {
		return nil, err
	}
	return &exp, nil
}

// requireKeys proves raw's document carries each top-level key at all.
// [cassette.Outcome]'s Thresholds and Weights decode to their zero
// value whether the shim omitted the key or reported it empty, so
// presence is checked against the raw document rather than the
// decoded struct.
func requireKeys(raw []byte, keys ...string) error {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return fmt.Errorf("decode shim output: %w", err)
	}
	for _, k := range keys {
		if len(probe[k]) == 0 {
			return fmt.Errorf("shim omitted its %s", k)
		}
	}
	return nil
}

// deriveRaw runs one shim process for c and returns its stdout
// unparsed, which is what the determinism proof diffs: a Go-decoded
// record would hide Python-side key ordering or float formatting drift.
func deriveRaw(ctx context.Context, c *cassette.Case, opts Options) ([]byte, error) {
	s, err := openSession(c, opts.Dir)
	if err != nil {
		return nil, err
	}
	defer s.Close()

	input, err := writeJSON(s.scratch, "input.json", shimInput{CaseID: c.ID, EvalDate: c.EvalDate, Items: c.Input.Items})
	if err != nil {
		return nil, err
	}

	raw, err := runScript(ctx, opts, "derive_oracle.py", s.profile, input)
	// A shim failure is often caused by a request the case log never
	// covered, so the miss file is written either way; the shim's own
	// error takes priority over a failure to write it.
	if missErr := cassette.WriteMisses(opts.Dir, s.srv.Misses()); missErr != nil && err == nil {
		err = missErr
	}
	if err != nil {
		return nil, err
	}
	return raw, nil
}

// shimInput is the envelope derive_oracle.py reads: the case's
// synthetic items plus the evaluation date the shim pins its own
// process clock to.
type shimInput struct {
	CaseID   string                `json:"case_id"`
	EvalDate string                `json:"eval_date"`
	Items    []cassette.ItemFields `json:"items"`
}

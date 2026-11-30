package oracle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/glw907/dubplate/internal/harness"
	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
	"github.com/glw907/dubplate/internal/harness/corpus/stub"
)

// session is what a case-taking script runs under: a scratch
// directory, the case's profile rendered into it, and a replay stub
// over the case's captured responses.
type session struct {
	scratch string
	cleanup func() // removes scratch
	profile string // path of the rendered config.yaml
	srv     *stub.Server
}

// openSession starts a session for c, whose responses live in dir.
// The caller must Close it.
func openSession(c *cassette.Case, dir string) (*session, error) {
	if dir == "" {
		return nil, errors.New("no case directory: Options.Dir is required")
	}
	srv, err := stub.New(c, dir)
	if err != nil {
		return nil, fmt.Errorf("start stub: %w", err)
	}
	scratch, cleanup, err := newScratch()
	if err != nil {
		_ = srv.Close()
		return nil, err
	}
	s := &session{scratch: scratch, cleanup: cleanup, srv: srv}

	raw, err := readProfile(c.Profile)
	if err != nil {
		s.Close()
		return nil, err
	}
	profile, err := renderProfile(raw, scratch, filepath.Join(scratch, "library.db"), srv.Addr())
	if err != nil {
		s.Close()
		return nil, fmt.Errorf("profile %s: %w", c.Profile, err)
	}
	s.profile = filepath.Join(scratch, "config.yaml")
	if err := os.WriteFile(s.profile, profile, 0o644); err != nil {
		s.Close()
		return nil, fmt.Errorf("write rendered profile: %w", err)
	}
	return s, nil
}

// Close removes the scratch directory and stops the stub.
func (s *session) Close() {
	s.cleanup()
	_ = s.srv.Close()
}

// newScratch creates a fresh scratch directory. The caller must call
// cleanup, which removes it and everything under it.
func newScratch() (dir string, cleanup func(), err error) {
	dir, err = os.MkdirTemp("", "dubplate-oracle-*")
	if err != nil {
		return "", nil, fmt.Errorf("scratch dir: %w", err)
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil
}

// writeJSON encodes v into dir/name and returns the file's path.
func writeJSON(dir, name string, v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("encode %s: %w", name, err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", fmt.Errorf("write %s: %w", name, err)
	}
	return path, nil
}

// runScript launches the venv's python3 on the named script in this
// package with PYTHONHASHSEED=0, so set and dict iteration order is
// the same in every process, and returns its stdout verbatim.
func runScript(ctx context.Context, opts Options, script string, args ...string) ([]byte, error) {
	root, err := harness.RepoRoot()
	if err != nil {
		return nil, err
	}
	python := filepath.Join(opts.Venv, "bin", "python3")
	path := filepath.Join(root, "internal", "harness", "corpus", "oracle", script)

	cmd := exec.CommandContext(ctx, python, append([]string{path}, args...)...)
	cmd.Env = append(os.Environ(), "PYTHONHASHSEED=0")
	out, err := capture(cmd)
	if err != nil {
		return nil, fmt.Errorf("run %s: %w", script, err)
	}
	return out, nil
}

// capture runs cmd and returns its stdout, or an error carrying its
// stderr, which is where a Python traceback lands.
func capture(cmd *exec.Cmd) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%w: %s", err, stderr.String())
	}
	return stdout.Bytes(), nil
}

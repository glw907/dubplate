package oracle

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// pins names every component a derived record's meaning depends on,
// with the manifest field that pins it. unidecode's transliteration
// tables, jellyfish's edit distance, and lap's assignment solver sit in
// the distance path, and mediafile is the write and read-back layer the
// file-tags ledger depends on, so a silent bump in any of them changes
// a verdict with nothing in the corpus to show for it.
var pins = []struct {
	name string
	pin  func(*cassette.Manifest) string
}{
	{"beets", func(m *cassette.Manifest) string { return m.Beets }},
	{"unidecode", func(m *cassette.Manifest) string { return m.Unidecode }},
	{"jellyfish", func(m *cassette.Manifest) string { return m.Jellyfish }},
	{"lap", func(m *cassette.Manifest) string { return m.Lap }},
	{"numpy", func(m *cassette.Manifest) string { return m.Numpy }},
	{"mediafile", func(m *cassette.Manifest) string { return m.MediaFile }},
}

// versionProbe prints the installed version of every component named
// on its command line.
const versionProbe = `import json, sys, importlib.metadata as md
print(json.dumps({n: md.version(n) for n in sys.argv[1:]}))`

// reconcile compares the manifest's pinned component versions against
// the venv the shim would actually run under, and reports every
// component that disagrees by name. An unpinned manifest field counts
// as a disagreement: the corpus records what beets ran with, and a
// blank is not a version.
func reconcile(ctx context.Context, m *cassette.Manifest, opts Options) error {
	installed, err := venvVersions(ctx, opts.Venv)
	if err != nil {
		return err
	}

	var disagreements []string
	for _, p := range pins {
		pinned := p.pin(m)
		switch {
		case pinned == "":
			disagreements = append(disagreements, fmt.Sprintf("%s: manifest pins nothing, venv has %s", p.name, installed[p.name]))
		case pinned != installed[p.name]:
			disagreements = append(disagreements, fmt.Sprintf("%s: manifest pins %s, venv has %s", p.name, pinned, installed[p.name]))
		}
	}
	if len(disagreements) > 0 {
		return fmt.Errorf("oracle: reconcile: %s", strings.Join(disagreements, "; "))
	}
	return nil
}

// venvVersions asks the venv's own interpreter what it has installed,
// rather than parsing the requirements file, so an environment that
// drifted from the pins is caught instead of believed.
func venvVersions(ctx context.Context, venv string) (map[string]string, error) {
	args := []string{"-c", versionProbe}
	for _, p := range pins {
		args = append(args, p.name)
	}
	out, err := capture(exec.CommandContext(ctx, filepath.Join(venv, "bin", "python3"), args...))
	if err != nil {
		return nil, fmt.Errorf("oracle: reconcile: probe venv %s: %w", venv, err)
	}

	versions := map[string]string{}
	if err := json.Unmarshal(out, &versions); err != nil {
		return nil, fmt.Errorf("oracle: reconcile: parse venv versions: %w", err)
	}
	return versions, nil
}

// TestReconcileAcceptsAMatchingVenvWithAnExtraComponent proves a venv
// that agrees with every pin passes, even when it reports a component
// no pin names: only the pinned components are compared.
func TestReconcileAcceptsAMatchingVenvWithAnExtraComponent(t *testing.T) {
	t.Setenv("FAKEVENV_EXTRA_COMPONENT", "somelib")

	m := &cassette.Manifest{
		Beets:     "2.14.1",
		Unidecode: "1.4.0",
		Jellyfish: "1.2.1",
		Lap:       "0.5.13",
		Numpy:     "2.5.3",
		MediaFile: "0.17.0",
	}

	if err := reconcile(context.Background(), m, Options{Venv: fakeVenv(t)}); err != nil {
		t.Errorf("reconcile with a matching venv and one unpinned extra component: got error %v, want nil", err)
	}
}

// TestReconcileCatchesAMediaFileMismatchWithoutTheRealVenv runs in the
// untagged gate against testdata/fakevenv, whose python3 prints a fixed
// version map: a manifest whose mediafile pin disagrees with it is
// caught and named.
func TestReconcileCatchesAMediaFileMismatchWithoutTheRealVenv(t *testing.T) {
	m := &cassette.Manifest{
		Beets:     "2.14.1",
		Unidecode: "1.4.0",
		Jellyfish: "1.2.1",
		Lap:       "0.5.13",
		Numpy:     "2.5.3",
		MediaFile: "0.0.1", // fakevenv always reports 0.17.0
	}
	err := reconcile(context.Background(), m, Options{Venv: fakeVenv(t)})
	if err == nil {
		t.Fatal("reconcile with a wrong mediafile pin: got nil error, want one")
	}
	if !strings.Contains(err.Error(), "mediafile") {
		t.Errorf("error %q does not name mediafile", err)
	}
}

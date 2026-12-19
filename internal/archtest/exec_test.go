package archtest

import (
	"go/ast"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// execPackages are the packages, outside internal/harness and tools,
// that may import os/exec in a non-test file, each with the program it
// runs. Record 0060 admits a package only when a spec names its program
// and the Go libraries it weighed. An entry whose package no longer
// imports os/exec is itself a failure, so the list only shrinks.
var execPackages = map[string]string{
	"internal/backup": "rclone, by the rung 6 spec",
	"internal/copies": "ffmpeg, by the playback spec (record 0084)",
}

// execFreePrefixes are the repo-relative directories whose packages may
// import os/exec without a list entry.
var execFreePrefixes = []string{"internal/harness/", "tools/"}

// TestOutsideProgramsStayInTheirPackages fails a non-test file that
// imports os/exec outside internal/harness, tools, and the packages in
// execPackages, and a listed package that no longer imports it.
func TestOutsideProgramsStayInTheirPackages(t *testing.T) {
	problems, err := outsideProgramProblems(repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}

// TestOutsideProgramCheckFiresOnFixture proves outsideProgramProblems on
// a tree the test writes. The tree holds a package outside the list that
// imports os/exec, a test file that does so, a listed package that does
// not, and the free and listed packages that do. Only the first and the
// third are named.
func TestOutsideProgramCheckFiresOnFixture(t *testing.T) {
	root := t.TempDir()
	execImport := "package x\n\nimport _ \"os/exec\"\n"
	files := map[string]string{
		"internal/stray/run.go":          execImport,
		"internal/stray/run_test.go":     execImport,
		"internal/harness/oracle/run.go": execImport,
		"tools/photos/main.go":           execImport,
		"internal/backup/rclone.go":      execImport,
		"internal/copies/encode.go":      execImport,
		"internal/clean/clean.go":        "package clean\n",
		"web/node_modules/x/x.go":        execImport,
	}
	for name, src := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	problems, err := outsideProgramProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "internal/stray/run.go") {
		t.Fatalf("problems = %q, want one naming internal/stray/run.go", problems)
	}

	if err := os.Remove(filepath.Join(root, "internal/backup/rclone.go")); err != nil {
		t.Fatal(err)
	}
	problems, err = outsideProgramProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 2 || !strings.Contains(problems[0], "internal/backup") {
		t.Fatalf("problems = %q, want the stale internal/backup entry and the stray file", problems)
	}
}

// outsideProgramProblems reads the Go files under root and returns, in
// sorted order, one problem for each non-test file that imports os/exec
// outside execFreePrefixes and execPackages, and one for each
// execPackages entry with no such file. Dot directories and node_modules
// are skipped, with the testdata directories [parseTree] skips.
func outsideProgramProblems(root string) ([]string, error) {
	var problems []string
	importers := map[string]bool{}
	skipDir := func(dir string) bool {
		name := filepath.Base(dir)
		return dir != root && (strings.HasPrefix(name, ".") || name == "node_modules")
	}
	keep := func(file string) bool { return !strings.HasSuffix(file, "_test.go") }
	err := parseTree(root, skipDir, keep, func(fset *token.FileSet, f *ast.File) []error {
		if importedName(f, "os/exec") == "" {
			return nil
		}
		rel, err := filepath.Rel(root, fset.Position(f.Package).Filename)
		if err != nil {
			return []error{err}
		}
		rel = filepath.ToSlash(rel)
		pkg := path.Dir(rel)
		importers[pkg] = true
		_, listed := execPackages[pkg]
		free := slices.ContainsFunc(execFreePrefixes, func(prefix string) bool {
			return strings.HasPrefix(rel, prefix)
		})
		if !listed && !free {
			problems = append(problems, rel+" imports os/exec; only internal/harness, tools, "+
				"and a package record 0060 admits may run an outside program")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for pkg := range execPackages {
		if !importers[pkg] {
			problems = append(problems, pkg+" is in execPackages but imports no os/exec; remove the entry")
		}
	}
	slices.Sort(problems)
	return problems, nil
}

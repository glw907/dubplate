package archtest

import (
	"go/ast"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// harnessSubmission is the intake function that writes an admitted
// submission with no gate check, for a fixture library the harness enters.
const harnessSubmission = "HarnessSubmission"

// TestOnlyTheHarnessWritesUngatedSubmissions fails a non-test file outside
// internal/harness that refers to intake.HarnessSubmission. A server path
// that called it could admit an album for any member past the gate.
func TestOnlyTheHarnessWritesUngatedSubmissions(t *testing.T) {
	problems, err := ungatedSubmissionProblems(repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}

// TestUngatedSubmissionCheckFiresOnFixture proves ungatedSubmissionProblems
// on a tree the test writes. The tree holds the declaring file, a harness
// caller, a test caller, a server caller, an unqualified caller inside
// intake, and a dot import of intake. Only the last three are named.
func TestUngatedSubmissionCheckFiresOnFixture(t *testing.T) {
	root := t.TempDir()
	call := func(pkg string) string {
		return "package " + pkg + "\n\nimport \"github.com/glw907/dubplate/internal/intake\"\n\n" +
			"var _ = intake.HarnessSubmission\n"
	}
	files := map[string]string{
		"internal/intake/harness_submission.go": "package intake\n\nfunc HarnessSubmission() {}\n",
		"internal/harness/rec/rec.go":           call("rec"),
		"internal/serve/serve_test.go":          call("serve"),
		"internal/serve/serve.go":               call("serve"),
		"internal/intake/stray.go":              "package intake\n\nvar _ = HarnessSubmission\n",
		"cmd/tool/main.go":                      "package main\n\nimport . \"github.com/glw907/dubplate/internal/intake\"\n",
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

	problems, err := ungatedSubmissionProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"cmd/tool/main.go", "internal/intake/stray.go", "internal/serve/serve.go"}
	if len(problems) != len(want) {
		t.Fatalf("problems = %q, want one each for %q", problems, want)
	}
	for i, file := range want {
		if !strings.Contains(problems[i], file) {
			t.Errorf("problem %d = %q, want it to name %s", i, problems[i], file)
		}
	}
}

// ungatedSubmissionProblems reads the non-test Go files under root and
// returns, in sorted order, one problem for each reference to
// intake.HarnessSubmission outside internal/harness and the file that
// declares it, and one for each dot import of intake, which would hide
// such a reference. Dot directories and node_modules are skipped.
func ungatedSubmissionProblems(root string) ([]string, error) {
	var problems []string
	skipDir := func(dir string) bool {
		name := filepath.Base(dir)
		return dir != root && (strings.HasPrefix(name, ".") || name == "node_modules")
	}
	keep := func(file string) bool { return !strings.HasSuffix(file, "_test.go") }
	err := parseTree(root, skipDir, keep, func(fset *token.FileSet, f *ast.File) []error {
		rel, err := filepath.Rel(root, fset.Position(f.Package).Filename)
		if err != nil {
			return []error{err}
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "internal/harness/") {
			return nil
		}
		// importedName returns the import path for an unaliased import,
		// and the file then refers to the package by its name.
		name := importedName(f, module+"internal/intake")
		if name == module+"internal/intake" {
			name = "intake"
		}
		if name == "." {
			problems = append(problems, rel+" dot-imports internal/intake, which hides a reference to "+harnessSubmission)
			return nil
		}
		inIntake := path.Dir(rel) == "internal/intake"
		// decl is the declaring identifier, which is not a reference.
		// Inspect visits a FuncDecl before its name.
		var decl *ast.Ident
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if inIntake && n.Recv == nil && n.Name.Name == harnessSubmission {
					decl = n.Name
				}
			case *ast.SelectorExpr:
				if id, ok := n.X.(*ast.Ident); ok && name != "" && id.Name == name && n.Sel.Name == harnessSubmission {
					problems = append(problems, refProblem(fset, root, n.Pos()))
				}
			case *ast.Ident:
				if inIntake && n.Name == harnessSubmission && n != decl {
					problems = append(problems, refProblem(fset, root, n.Pos()))
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(problems)
	return problems, nil
}

// refProblem names the reference at pos relative to root.
func refProblem(fset *token.FileSet, root string, pos token.Pos) string {
	p := fset.Position(pos)
	rel, err := filepath.Rel(root, p.Filename)
	if err != nil {
		rel = p.Filename
	}
	return filepath.ToSlash(rel) + ":" + strconv.Itoa(p.Line) + " refers to intake." + harnessSubmission +
		", which admits a submission past the gate; only internal/harness may call it"
}

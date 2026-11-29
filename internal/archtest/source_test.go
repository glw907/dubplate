package archtest

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// parseTree parses each .go file under root that keep accepts and hands
// it to visit. The walk skips every testdata directory, since a fixture
// is not production code, and every directory a non-nil skipDir names.
// It returns the walk's errors joined with visit's.
func parseTree(root string, skipDir func(path string) bool, keep func(path string) bool,
	visit func(fset *token.FileSet, f *ast.File) []error) error {
	var errs []error
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" || (skipDir != nil && skipDir(path)) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || !keep(path) {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.AllErrors|parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		errs = append(errs, visit(fset, f)...)
		return nil
	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}
	return errors.Join(errs...)
}

// importedName returns the local identifier f uses for the package at
// path, or "" if f does not import it. A dot import returns ".", which
// no selector names, so a caller must refuse it rather than read the file
// as clean.
func importedName(f *ast.File, path string) string {
	for _, imp := range f.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil || importPath != path {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		return path
	}
	return ""
}

// dotImport reports f's dot import of pkg, which hides every selector
// the checks below look for.
func dotImport(fset *token.FileSet, f *ast.File, pkg string) error {
	return fmt.Errorf("%s: dot-imports %s, which hides the selectors this check reads", fset.Position(f.Package), pkg)
}

// clockReads names the functions on package time that read the clock.
var clockReads = []string{"Now", "Since", "Until"}

// checkNoClockReads fails, naming the file and position, on each
// reference under root to time.Now, time.Since, or time.Until, whether a
// call or a value (f := time.Now). A package that needs the time takes a
// func() time.Time (record 0014). The walk descends into every
// subdirectory, so a package added under root is read without a change
// here.
//
// The strict form (wide false) reads every file, tests included. The
// wide form is for a tree of ordinary packages: it skips the harness
// directory directly under root and every _test.go file, which may read
// the clock.
func checkNoClockReads(root string, wide bool) error {
	skipDir := func(path string) bool { return wide && path == filepath.Join(root, "harness") }
	keep := func(path string) bool { return !wide || !strings.HasSuffix(path, "_test.go") }
	return parseTree(root, skipDir, keep, func(fset *token.FileSet, f *ast.File) []error {
		timeName := importedName(f, "time")
		if timeName == "" {
			return nil
		}
		if timeName == "." {
			return []error{dotImport(fset, f, "time")}
		}
		var errs []error
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if ok && ident.Name == timeName && slices.Contains(clockReads, sel.Sel.Name) {
				errs = append(errs, fmt.Errorf("%s: refers to time.%s, a clock read this tree must take as a func() time.Time",
					fset.Position(sel.Pos()), sel.Sel.Name))
			}
			return true
		})
		return errs
	})
}

// TestEngineNeverReadsTheClock checks the strict form over internal/engine
// and internal/store, tests included.
func TestEngineNeverReadsTheClock(t *testing.T) {
	for _, dir := range []string{"engine", "store"} {
		if err := checkNoClockReads(filepath.Join(repo, "internal", dir), false); err != nil {
			t.Error(err)
		}
	}
}

// TestNothingReadsTheClock checks the wide form over internal: no non-test
// file outside the harness reads the clock, and cmd wires time.Now.
func TestNothingReadsTheClock(t *testing.T) {
	if err := checkNoClockReads(filepath.Join(repo, "internal"), true); err != nil {
		t.Error(err)
	}
}

// TestTimeNowCheckFiresOnItsOwnFixture proves checkNoClockReads fires on
// testdata/time-now-violation, which holds one time.Now call.
func TestTimeNowCheckFiresOnItsOwnFixture(t *testing.T) {
	err := checkNoClockReads(filepath.Join("testdata", "time-now-violation"), false)
	if err == nil {
		t.Fatal("expected checkNoClockReads to fire against its own violating fixture")
	}
	if !strings.Contains(err.Error(), "time.Now") {
		t.Errorf("error does not name the violation: %v", err)
	}
}

// TestClockCheckRefusesSinceUntilAndValues proves the check refuses every
// clock read, not only a call to time.Now: testdata/time-reads holds a
// time.Since call, a time.Until call, and time.Now taken as a value.
func TestClockCheckRefusesSinceUntilAndValues(t *testing.T) {
	err := checkNoClockReads(filepath.Join("testdata", "time-reads"), false)
	if err == nil {
		t.Fatal("expected checkNoClockReads to fire against the time-reads fixture")
	}
	for _, want := range []string{"time.Since", "time.Until", filepath.Join("time-reads", "value.go")} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not name %q: %v", want, err)
		}
	}
}

// TestClockCheckScopes proves the two forms differ where they should, on
// testdata/clock-scope: a package outside the engine (ops/bad.go), a test
// file (ops/clock_test.go), and a harness package (harness/ok.go), each
// reading the clock. The wide form names only the first; the strict form
// names all three.
func TestClockCheckScopes(t *testing.T) {
	root := filepath.Join("testdata", "clock-scope")
	bad, test, harness := filepath.Join("ops", "bad.go"), filepath.Join("ops", "clock_test.go"), filepath.Join("harness", "ok.go")

	wide := checkNoClockReads(root, true)
	if wide == nil || !strings.Contains(wide.Error(), bad) {
		t.Fatalf("wide form does not name %s: %v", bad, wide)
	}
	for _, skipped := range []string{test, harness} {
		if strings.Contains(wide.Error(), skipped) {
			t.Errorf("wide form names %s, which it must skip: %v", skipped, wide)
		}
	}

	strict := checkNoClockReads(root, false)
	if strict == nil {
		t.Fatal("strict form did not fire")
	}
	for _, want := range []string{bad, test, harness} {
		if !strings.Contains(strict.Error(), want) {
			t.Errorf("strict form does not name %s: %v", want, strict)
		}
	}
}

// TestTimeNowCheckDescendsIntoNestedPackages proves the walk descends into
// a subdirectory: the violation in
// testdata/time-now-nested/musicbrainz/events.go fires when the root is
// the tree above it.
func TestTimeNowCheckDescendsIntoNestedPackages(t *testing.T) {
	err := checkNoClockReads(filepath.Join("testdata", "time-now-nested"), false)
	if err == nil {
		t.Fatal("expected checkNoClockReads to descend into the nested fixture package and fire")
	}
	if !strings.Contains(err.Error(), "time.Now") {
		t.Errorf("error does not name the violation: %v", err)
	}
	if !strings.Contains(err.Error(), filepath.Join("musicbrainz", "events.go")) {
		t.Errorf("error does not name the nested file: %v", err)
	}
}

// prefixedSentinel matches error text that opens with a lowercase
// package-style prefix and a colon, the form record 0016 retires: a
// sentinel's text is a bare phrase, and the wrapping site adds context.
var prefixedSentinel = regexp.MustCompile(`^[a-z/]+: `)

// prefixedLiteral returns call's first argument when call is pkg.fn (pkg
// the file's local name for the package) and that argument is a string
// literal matching prefixedSentinel.
func prefixedLiteral(call *ast.CallExpr, pkg, fn string) (*ast.BasicLit, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != fn || len(call.Args) == 0 {
		return nil, false
	}
	if ident, ok := sel.X.(*ast.Ident); !ok || pkg == "" || ident.Name != pkg {
		return nil, false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return nil, false
	}
	text, err := strconv.Unquote(lit.Value)
	return lit, err == nil && prefixedSentinel.MatchString(text)
}

// checkBareSentinels fails on each prefixedSentinel match in a non-test
// .go file under root: the literal text of any errors.New call, and of a
// fmt.Errorf call that initializes a package-level var, the other way a
// sentinel is built.
func checkBareSentinels(root string) error {
	keep := func(path string) bool { return !strings.HasSuffix(path, "_test.go") }
	return parseTree(root, nil, keep, func(fset *token.FileSet, f *ast.File) []error {
		var errs []error
		refuse := func(lit *ast.BasicLit, fn string) {
			errs = append(errs, fmt.Errorf("%s: %s(%s) opens with a package prefix; record 0016 wants a bare phrase",
				fset.Position(lit.Pos()), fn, lit.Value))
		}
		errorsName, fmtName := importedName(f, "errors"), importedName(f, "fmt")
		if errorsName == "." {
			errs = append(errs, dotImport(fset, f, "errors"))
		}
		if fmtName == "." {
			errs = append(errs, dotImport(fset, f, "fmt"))
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if lit, bad := prefixedLiteral(call, errorsName, "New"); bad {
					refuse(lit, "errors.New")
				}
			}
			return true
		})
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, value := range vs.Values {
					if call, ok := value.(*ast.CallExpr); ok {
						if lit, bad := prefixedLiteral(call, fmtName, "Errorf"); bad {
							refuse(lit, "fmt.Errorf")
						}
					}
				}
			}
		}
		return errs
	})
}

// TestDotImportsFailClosed proves both checks refuse a dot import of a
// package they read by selector: testdata/dot-import/clock.go
// dot-imports time and calls Now, sentinel.go dot-imports errors and
// calls New with a prefixed text, and formatted.go does the same with fmt
// and Errorf.
func TestDotImportsFailClosed(t *testing.T) {
	root := filepath.Join("testdata", "dot-import")
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"clock", checkNoClockReads(root, false), "clock.go:1:1: dot-imports time"},
		{"sentinel", checkBareSentinels(root), "sentinel.go:1:1: dot-imports errors"},
		{"formatted", checkBareSentinels(root), "formatted.go:1:1: dot-imports fmt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err == nil || !strings.Contains(tt.err.Error(), tt.want) {
				t.Errorf("error does not name %q: %v", tt.want, tt.err)
			}
		})
	}
}

// TestSentinelTextIsBare checks the real tree: no sentinel built in a
// non-test file under cmd or internal opens its text with a package
// prefix (record 0016).
func TestSentinelTextIsBare(t *testing.T) {
	for _, dir := range []string{"cmd", "internal"} {
		if err := checkBareSentinels(filepath.Join(repo, dir)); err != nil {
			t.Error(err)
		}
	}
}

// TestSentinelCheckFiresOnItsOwnFixture proves checkBareSentinels fires on
// testdata/sentinel-prefix: bad.go carries a prefixed errors.New under a
// renamed import, formatted.go a package-level fmt.Errorf sentinel with a
// prefix, good.go only bare text and a prefixed fmt.Errorf wrap inside a
// function, and bad_test.go a prefixed errors.New the walk must skip.
func TestSentinelCheckFiresOnItsOwnFixture(t *testing.T) {
	err := checkBareSentinels(filepath.Join("testdata", "sentinel-prefix"))
	if err == nil {
		t.Fatal("expected checkBareSentinels to fire against its own violating fixture")
	}
	for _, want := range []string{`errors.New("store: no record")`, `fmt.Errorf("client: body exceeds %d MiB")`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not name %s: %v", want, err)
		}
	}
	for _, skipped := range []string{"good.go", "bad_test.go"} {
		if strings.Contains(err.Error(), skipped) {
			t.Errorf("error names %s, which the check must pass: %v", skipped, err)
		}
	}
}

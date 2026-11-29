package conform

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// forbiddenImportPrefix is the harness import path no package outside
// internal/harness may carry: the first architectural invariant
// (internal/harness reads the corpus, drives beets, and grades; the
// engine and every other package are the product, and tier 0's decoder
// lives there rather than here exactly because of this rule).
const forbiddenImportPrefix = "github.com/glw907/dubplate/internal/harness"

// checkNoHarnessImports walks every .go file under root, except the
// harness directory directly beneath it, and fails (naming the file and
// the import) if any file imports a path under forbiddenImportPrefix.
// Parsing runs in go/parser's ImportsOnly mode: cheap, and it needs
// nothing beyond the import block to be syntactically valid. A testdata
// subtree is skipped entirely: a fixture's own .go file (an arch-check
// counter-example, say) is not production code and must never make this
// walk false-positive.
func checkNoHarnessImports(root string) error {
	var errs []error
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" || path == filepath.Join(root, "harness") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		for _, imp := range f.Imports {
			importPath, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			if importPath == forbiddenImportPrefix || strings.HasPrefix(importPath, forbiddenImportPrefix+"/") {
				errs = append(errs, fmt.Errorf("%s: imports %s, which nothing outside internal/harness may import", path, importPath))
			}
		}
		return nil
	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}
	return errors.Join(errs...)
}

// clockReads names the functions on package time that read the clock.
var clockReads = []string{"Now", "Since", "Until"}

// checkNoClockReads walks every .go file under root and fails (naming
// the file and position) if any file refers to time.Now, time.Since,
// or time.Until, whether it calls the function or takes it as a value
// (f := time.Now): the evaluation date is an explicit parameter on the
// album-distance call (contract 9), and every other clock arrives as a
// func() time.Time, never a read. A testdata subtree is skipped
// entirely, for the same reason checkNoHarnessImports skips one. The
// walk descends into every subdirectory under root, not only root
// itself, which is what lets root widen from internal/engine/matcher
// to internal/engine without missing a package the widening added
// (R21).
//
// The strict form (wide false) reads every file, tests included. The
// wide form is for a tree of ordinary packages: it skips the harness
// directory directly under root and every _test.go file, which may
// read the clock.
func checkNoClockReads(root string, wide bool) error {
	var errs []error
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" || (wide && path == filepath.Join(root, "harness")) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || (wide && strings.HasSuffix(path, "_test.go")) {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.AllErrors)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		timeName := importedName(f, "time")
		if timeName == "" {
			return nil
		}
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
		return nil
	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}
	return errors.Join(errs...)
}

// importedName returns the local identifier f uses for the package at
// path, or "" if f does not import it.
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

// TestEngineNeverImportsHarness is the first architectural invariant,
// checked against the real tree: no package under internal, other than
// internal/harness itself, imports anything under internal/harness.
func TestEngineNeverImportsHarness(t *testing.T) {
	root := filepath.Join(repoRoot(t), "internal")
	if err := checkNoHarnessImports(root); err != nil {
		t.Error(err)
	}
}

// TestEngineNeverReadsTheClock checks the real tree in the strict
// form: no file under internal/engine, matcher or musicbrainz alike,
// or under internal/store, tests included, reads the clock (R21:
// widened from internal/engine/matcher now that musicbrainz sits
// beside it under the same no-clock-read invariant).
func TestEngineNeverReadsTheClock(t *testing.T) {
	for _, dir := range []string{"engine", "store"} {
		if err := checkNoClockReads(filepath.Join(repoRoot(t), "internal", dir), false); err != nil {
			t.Error(err)
		}
	}
}

// TestNothingReadsTheClock checks the real tree in the wide form: no
// non-test file under internal, the harness aside, reads the clock. A
// package that needs the time takes a func() time.Time, and cmd wires
// time.Now.
func TestNothingReadsTheClock(t *testing.T) {
	root := filepath.Join(repoRoot(t), "internal")
	if err := checkNoClockReads(root, true); err != nil {
		t.Error(err)
	}
}

// TestHarnessImportCheckFiresOnItsOwnFixture proves
// checkNoHarnessImports fires, against a hand-authored fixture tree
// (testdata/arch/harness-import-violation) carrying a file that imports
// internal/harness/cassette, a nested backup package that imports the
// harness from outside it, and a nested harness package that must be
// skipped because it stands for internal/harness itself.
func TestHarnessImportCheckFiresOnItsOwnFixture(t *testing.T) {
	root := filepath.Join("testdata", "arch", "harness-import-violation")
	err := checkNoHarnessImports(root)
	if err == nil {
		t.Fatal("expected checkNoHarnessImports to fire against its own violating fixture")
	}
	if !strings.Contains(err.Error(), "internal/harness/cassette") {
		t.Errorf("error does not name the violating import: %v", err)
	}
	if !strings.Contains(err.Error(), filepath.Join("backup", "bad.go")) {
		t.Errorf("error does not name the nested package outside the harness: %v", err)
	}
	if strings.Contains(err.Error(), filepath.Join("harness", "skipped.go")) {
		t.Errorf("error names the harness package, which the walk must skip: %v", err)
	}
}

// TestTimeNowCheckFiresOnItsOwnFixture proves checkNoClockReads fires,
// against a hand-authored fixture tree
// (testdata/arch/time-now-violation) carrying one file that calls
// time.Now.
func TestTimeNowCheckFiresOnItsOwnFixture(t *testing.T) {
	root := filepath.Join("testdata", "arch", "time-now-violation")
	err := checkNoClockReads(root, false)
	if err == nil {
		t.Fatal("expected checkNoClockReads to fire against its own violating fixture")
	}
	if !strings.Contains(err.Error(), "time.Now") {
		t.Errorf("error does not name the violation: %v", err)
	}
}

// TestClockCheckRefusesSinceUntilAndValues proves the check refuses
// every clock read, not only a call to time.Now: the fixture
// (testdata/arch/time-reads) holds a time.Since call, a time.Until
// call, and time.Now taken as a value.
func TestClockCheckRefusesSinceUntilAndValues(t *testing.T) {
	err := checkNoClockReads(filepath.Join("testdata", "arch", "time-reads"), false)
	if err == nil {
		t.Fatal("expected checkNoClockReads to fire against the time-reads fixture")
	}
	for _, want := range []string{"time.Since", "time.Until", filepath.Join("time-reads", "value.go")} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not name %q: %v", want, err)
		}
	}
}

// TestClockCheckScopes proves the two forms differ where they should,
// against testdata/arch/clock-scope: a package outside the engine
// (ops/bad.go), a test file (ops/clock_test.go), and a harness package
// (harness/ok.go), each reading the clock. The wide form names only
// the first; the strict form names all three.
func TestClockCheckScopes(t *testing.T) {
	root := filepath.Join("testdata", "arch", "clock-scope")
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

// TestTimeNowCheckDescendsIntoNestedPackages proves the walk descends
// into a subdirectory rather than only scanning the root (R21): the
// violation in testdata/arch/time-now-nested/musicbrainz/events.go
// fires when the root is the tree above it, and the walk narrowed back
// to the root alone must miss it.
func TestTimeNowCheckDescendsIntoNestedPackages(t *testing.T) {
	root := filepath.Join("testdata", "arch", "time-now-nested")
	err := checkNoClockReads(root, false)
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

// serverUnlinkable lists the import-path prefixes the production server
// binary must never link: the harness, the contract checker, the OpenAPI
// library the checker wraps, and tusd's file locker with its lock library,
// whose flock is Unix-only (AC 33's server clause).
var serverUnlinkable = []string{
	"github.com/glw907/dubplate/internal/harness",
	"github.com/glw907/dubplate/internal/opensubsonic/conformance",
	"github.com/getkin",
	"github.com/tus/tusd/v2/pkg/filelocker",
	"github.com/tus/lockfile",
}

// serverLinkViolations returns the paths in a `go list -deps` listing that
// lie under a prefix in serverUnlinkable. Each line is cut at its first
// space, which drops a test-variant annotation.
func serverLinkViolations(listing string) []string {
	var bad []string
	for line := range strings.Lines(listing) {
		path, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		for _, prefix := range serverUnlinkable {
			if path == prefix || strings.HasPrefix(path, prefix+"/") {
				bad = append(bad, path)
				break
			}
		}
	}
	return bad
}

// TestServerNeverLinksTheHarnessOrChecker checks the real build: the
// dependency closure of cmd/dubplate-server names no harness package, no
// contract checker, and no kin-openapi path.
func TestServerNeverLinksTheHarnessOrChecker(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "./cmd/dubplate-server")
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "github.com/glw907/dubplate/cmd/dubplate-server") {
		t.Fatalf("listing never names the server package; the check proves nothing:\n%s", out)
	}
	if bad := serverLinkViolations(string(out)); len(bad) > 0 {
		t.Errorf("cmd/dubplate-server links packages it must not:\n%s", strings.Join(bad, "\n"))
	}
}

// TestServerLinkCheckFiresOnItsOwnListing proves serverLinkViolations
// names a harness path and a kin-openapi path in a canned listing, and
// passes a clean one.
func TestServerLinkCheckFiresOnItsOwnListing(t *testing.T) {
	const prefix = "github.com/glw907/dubplate/"
	tests := []struct {
		name    string
		listing string
		want    []string
	}{
		{
			"harness and kin-openapi",
			"net/http\n" + prefix + "internal/harness/subsonic/grade\ngithub.com/getkin/kin-openapi/openapi3\n",
			[]string{prefix + "internal/harness/subsonic/grade", "github.com/getkin/kin-openapi/openapi3"},
		},
		{"the checker", prefix + "internal/opensubsonic/conformance\n", []string{prefix + "internal/opensubsonic/conformance"}},
		{"tusd's file locker and its lock library", "github.com/tus/tusd/v2/pkg/filelocker\ngithub.com/tus/lockfile\n", []string{"github.com/tus/tusd/v2/pkg/filelocker", "github.com/tus/lockfile"}},
		{"tusd's memory locker is allowed", "github.com/tus/tusd/v2/pkg/memorylocker\n", nil},
		{"the harness root", prefix + "internal/harness\n", []string{prefix + "internal/harness"}},
		{"a test-variant line", prefix + "internal/harness/conform [" + prefix + "internal/harness/conform.test]\n", []string{prefix + "internal/harness/conform"}},
		{"the protocol layer is allowed", prefix + "internal/opensubsonic\n", nil},
		{"a sibling with the harness name as a prefix", prefix + "internal/harnessx\n", nil},
		{"clean", "net/http\n" + prefix + "internal/config\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := serverLinkViolations(tt.listing); !slices.Equal(got, tt.want) {
				t.Errorf("serverLinkViolations = %v, want %v", got, tt.want)
			}
		})
	}
}

// prefixedSentinel matches error text that opens with a lowercase
// package-style prefix and a colon, the form record 0016 retires: a
// sentinel's text is a bare phrase, and the wrapping site adds context.
var prefixedSentinel = regexp.MustCompile(`^[a-z/]+: `)

// prefixedLiteral returns call's first argument when call is pkg.fn
// (pkg the file's local name for the package) and that argument is a
// string literal matching prefixedSentinel.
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

// checkBareSentinels walks every non-test .go file under root, skipping
// testdata, and fails naming each prefixedSentinel match: the literal
// text of any errors.New call, and of a fmt.Errorf call that
// initializes a package-level var, the other way a sentinel is built.
func checkBareSentinels(root string) error {
	var errs []error
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.AllErrors)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		refuse := func(lit *ast.BasicLit, fn string) {
			errs = append(errs, fmt.Errorf("%s: %s(%s) opens with a package prefix; record 0016 wants a bare phrase",
				fset.Position(lit.Pos()), fn, lit.Value))
		}
		errorsName, fmtName := importedName(f, "errors"), importedName(f, "fmt")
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
		return nil
	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}
	return errors.Join(errs...)
}

// TestSentinelTextIsBare checks the real tree: no errors.New call in a
// non-test file under cmd or internal opens its text with a package
// prefix (record 0016).
func TestSentinelTextIsBare(t *testing.T) {
	for _, dir := range []string{"cmd", "internal"} {
		if err := checkBareSentinels(filepath.Join(repoRoot(t), dir)); err != nil {
			t.Error(err)
		}
	}
}

// TestSentinelCheckFiresOnItsOwnFixture proves checkBareSentinels fires
// against testdata/arch/sentinel-prefix: bad.go carries a prefixed
// errors.New under a renamed import, formatted.go a package-level
// fmt.Errorf sentinel with a prefix, good.go only bare text and a
// prefixed fmt.Errorf wrap inside a function, and bad_test.go a prefixed
// errors.New the walk must skip.
func TestSentinelCheckFiresOnItsOwnFixture(t *testing.T) {
	err := checkBareSentinels(filepath.Join("testdata", "arch", "sentinel-prefix"))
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

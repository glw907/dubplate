package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const (
	configImport   = "github.com/glw907/dubplate/internal/config"
	settingsImport = "github.com/glw907/dubplate/internal/settings"
)

// configExempt are the packages under internal/ that the configuration
// check skips, each with its reason. A package not listed here is read
// the moment it imports internal/config or internal/settings.
var configExempt = map[string]string{
	"config":   "defines the configuration the rule protects",
	"settings": "defines the setting accessors the rule protects",
	"ops/admin": "the settings write path: it names configuration identifiers " +
		"to validate and apply a change, so it is exempt as a package",
}

// readerNames are the settings names a file outside config.go and
// doctor.go may use: the reader type its config.go hands it and the
// error a failed read returns. Any other name, the accessor above all,
// reads configuration.
var readerNames = []string{"Reader", "ReadError"}

// configPackage is one package under internal/ that imports
// configuration, with the problems found in its non-test files.
type configPackage struct {
	path     string
	problems []string
}

// TestConfigurationStaysInConfigFiles holds configuration to config.go
// and doctor.go in every package under internal/ that imports it, one
// subtest per package. The packages come from the tree, so a new one is
// read the day it first imports configuration. Another file may import
// internal/settings only to name [settings.Reader] or
// [settings.ReadError], and may not import internal/config at all.
func TestConfigurationStaysInConfigFiles(t *testing.T) {
	packages, err := configPackages(filepath.Join(repo, "internal"))
	if err != nil {
		t.Fatal(err)
	}
	if len(packages) == 0 {
		t.Fatal("found no package under internal/ that imports configuration")
	}
	for _, pkg := range packages {
		t.Run(pkg.path, func(t *testing.T) {
			for _, problem := range pkg.problems {
				t.Error(problem)
			}
		})
	}
}

// TestConfigHomeCheckFiresOnFixture proves configPackages fires on a
// tree the test writes: a package whose service.go imports
// internal/config, and a package with no config.go whose jobs.go imports
// internal/settings for settings.Accessor. A package that keeps to its
// config.go and the Reader name, and an exempt package, are never named.
func TestConfigHomeCheckFiresOnFixture(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"alpha/config.go": "package alpha\n\nimport _ \"" + configImport + "\"\n",
		"alpha/service.go": "package alpha\n\nimport \"" + configImport + "\"\n\n" +
			"var _ = config.Key\n",
		"beta/jobs.go": "package beta\n\nimport \"" + settingsImport + "\"\n\n" +
			"var _ settings.Accessor\n",
		"gamma/config.go": "package gamma\n\nimport _ \"" + configImport + "\"\n",
		"gamma/run.go": "package gamma\n\nimport \"" + settingsImport + "\"\n\n" +
			"var _ settings.Reader\n",
		"ops/admin/admin.go": "package admin\n\nimport \"" + settingsImport + "\"\n\n" +
			"var _ settings.Accessor\n",
	}
	for name, src := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	packages, err := configPackages(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	problems := map[string][]string{}
	for _, pkg := range packages {
		got = append(got, pkg.path)
		problems[pkg.path] = pkg.problems
	}
	if want := []string{"alpha", "beta", "gamma"}; !slices.Equal(got, want) {
		t.Fatalf("packages = %v, want %v (ops/admin is exempt)", got, want)
	}
	if len(problems["gamma"]) != 0 {
		t.Errorf("gamma keeps to config.go and the Reader name, but has problems: %v", problems["gamma"])
	}
	for pkg, file := range map[string]string{"alpha": "service.go", "beta": "jobs.go"} {
		if len(problems[pkg]) != 1 || !strings.Contains(problems[pkg][0], file) {
			t.Errorf("%s problems = %q, want one naming %s", pkg, problems[pkg], file)
		}
	}
}

// configPackages walks every directory under internal and returns, in
// path order, each package outside configExempt that imports
// internal/config or internal/settings in a non-test file. A package's
// problems name each non-test file that breaks the rule.
func configPackages(internal string) ([]configPackage, error) {
	byDir := map[string]*configPackage{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(internal, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(internal, filepath.Dir(path))
		if err != nil {
			return err
		}
		pkgPath := filepath.ToSlash(rel)
		if _, exempt := configExempt[pkgPath]; exempt {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		configFile := name == "config.go" || name == "doctor.go"
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return fmt.Errorf("%s: import path %s: %w", path, spec.Path.Value, err)
			}
			if imported != configImport && imported != settingsImport {
				continue
			}
			pkg := byDir[pkgPath]
			if pkg == nil {
				pkg = &configPackage{path: pkgPath}
				byDir[pkgPath] = pkg
			}
			switch {
			case configFile:
			case imported == configImport:
				pkg.problems = append(pkg.problems, pkgPath+"/"+name+
					" imports "+imported+"; only config.go and doctor.go read configuration")
			default:
				for _, used := range settingsNames(file, spec) {
					if !slices.Contains(readerNames, used) {
						pkg.problems = append(pkg.problems, pkgPath+"/"+name+
							" uses settings."+used+"; only config.go and doctor.go read configuration")
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	packages := make([]configPackage, 0, len(byDir))
	for _, pkg := range byDir {
		packages = append(packages, *pkg)
	}
	sort.Slice(packages, func(i, j int) bool { return packages[i].path < packages[j].path })
	return packages, nil
}

// settingsNames returns each name file selects from the package spec
// imports, under the name the import binds. A dot or blank import binds
// no selector, so it reports "." or "_" itself, which no allowed name
// matches.
func settingsNames(file *ast.File, spec *ast.ImportSpec) []string {
	local := "settings"
	if spec.Name != nil {
		local = spec.Name.Name
	}
	if local == "." || local == "_" {
		return []string{local}
	}
	var names []string
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == local {
				names = append(names, sel.Sel.Name)
			}
		}
		return true
	})
	return names
}

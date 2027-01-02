package archtest

import (
	"slices"
	"strings"
	"testing"
)

const module = "github.com/glw907/dubplate/"

// A layer is one rule over a dependency closure: the packages a `go list`
// pattern names, and the paths that closure may not reach. An entry in
// within or forbidden that ends in $ names one package. Any other entry
// names a package and every package under it.
type layer struct {
	name string
	// pattern is a `go list` pattern relative to the repository root.
	pattern string
	// withTests widens the closure to the pattern's test files.
	withTests bool
	// within, when set, is the only part of the module the closure may
	// reach.
	within []string
	// forbidden lists the paths the closure may not reach, inside the
	// module or outside it.
	forbidden []string
}

// layers is the module's layering. The server links none of the harness,
// the OpenAPI library its checkers wrap, or tusd's Unix-only file locker
// and its lock library. The OpenSubsonic protocol layer reaches nothing
// in the module outside itself, tests included, so it can be published as
// its own module. The web app sits below the admin gate in internal/auth,
// which wraps its handlers from cmd/dubplate-server. The operation
// vocabulary and its HTTP projection sit below auth and settings. The
// settings reader sits below every package that reads its settings
// through it. The picture store sits below the gate and the shell that
// mount its route, and above intake and the engine, whose facts it reads.
// The catalog, which owns the library's rows, sits below intake, the
// picture store, and every package that serves or configures a request;
// its genre list's operations live in internal/catalog/genreops, below
// the music API and the server shell.
// The music API reads no session, intake, operation, or web app code: it
// authenticates by its own parameters and reads the library through its
// owners. The app password store sits below the music API that signs in
// through it, so it reaches no operation, session, or settings code; its
// operations live in internal/apppass/apppassops. The tokens leaf reaches nothing but the atomic writer, so no token can
// travel into the store or a setting through an import. The
// five packages that own a member's state sit below the music API and
// the operations that call them (record 0089). The decision queue sits
// below intake and the operations that write it, and below the music API
// and the server shell (record 0096).
var layers = []layer{
	{
		name:    "server",
		pattern: "./cmd/dubplate-server",
		forbidden: []string{
			module + "internal/harness",
			"github.com/getkin",
			"github.com/tus/tusd/v2/pkg/filelocker",
			"github.com/tus/lockfile",
		},
	},
	{
		name:      "opensubsonic",
		pattern:   "./internal/opensubsonic/...",
		withTests: true,
		within:    []string{module + "internal/opensubsonic"},
	},
	{
		name:    "webapp",
		pattern: "./internal/webapp",
		forbidden: internal(
			"auth$", "ops$", "settings$", "store$", "engine",
		),
	},
	{name: "fsys", pattern: "./internal/fsys", within: []string{module + "internal/fsys$"}},
	{name: "doctor", pattern: "./internal/doctor", within: []string{module + "internal/doctor$"}},
	{name: "tokens", pattern: "./internal/tokens", within: []string{module + "internal/tokens$", module + "internal/atomicfile$"}},
	{name: "auth", pattern: "./internal/auth", forbidden: internal("serve$")},
	{name: "member", pattern: "./internal/member", forbidden: internal("auth$", "serve$")},
	{
		name:    "settings",
		pattern: "./internal/settings",
		forbidden: internal(
			"auth$", "serve$", "member$", "notify$", "ops", "intake",
		),
	},
	{name: "ops", pattern: "./internal/ops", forbidden: internal("auth$", "settings$")},
	{name: "opshttp", pattern: "./internal/ops/opshttp", forbidden: internal("auth$", "settings$")},
	{name: "intake", pattern: "./internal/intake", forbidden: internal("auth$", "pictures")},
	{
		name:    "catalog",
		pattern: "./internal/catalog",
		forbidden: internal(
			"intake", "pictures", "auth$", "serve$", "ops", "settings$",
		),
	},
	{
		name:      "catalog/genreops",
		pattern:   "./internal/catalog/genreops",
		forbidden: internal("subsonic", "serve", "auth", "webapp"),
	},
	{
		name:    "pictures",
		pattern: "./internal/pictures",
		forbidden: internal(
			"auth$", "serve$", "webapp", "ops/opshttp",
		),
	},
	{
		name:      "apppass",
		pattern:   "./internal/apppass",
		forbidden: internal("ops", "auth$", "serve$", "webapp", "intake", "settings$"),
	},
	{
		name:      "subsonic",
		pattern:   "./internal/subsonic",
		forbidden: internal("intake", "ops", "webapp", "auth"),
	},
	{name: "stars", pattern: "./internal/stars", forbidden: memberStateForbidden},
	{name: "plays", pattern: "./internal/plays", forbidden: memberStateForbidden},
	{name: "playlist", pattern: "./internal/playlist", forbidden: memberStateForbidden},
	{name: "playqueue", pattern: "./internal/playqueue", forbidden: memberStateForbidden},
	{name: "notes", pattern: "./internal/notes", forbidden: memberStateForbidden},
	{
		name:      "queue",
		pattern:   "./internal/queue",
		forbidden: internal("intake", "ops", "subsonic", "serve", "auth", "webapp"),
	},
	{
		name:      "queue/queueops",
		pattern:   "./internal/queue/queueops",
		forbidden: internal("subsonic", "serve", "auth", "webapp"),
	},
	{name: "engine/autotag", pattern: "./internal/engine/autotag", forbidden: internal("pictures")},
	{name: "engine/matcher", pattern: "./internal/engine/matcher", forbidden: internal("pictures")},
	{name: "engine/musicbrainz", pattern: "./internal/engine/musicbrainz", forbidden: internal("pictures")},
	{name: "engine/tagio", pattern: "./internal/engine/tagio", forbidden: internal("pictures")},
}

// internal prefixes each entry with the module's internal path.
func internal(entries ...string) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = module + "internal/" + e
	}
	return out
}

// listed returns the import paths in a `go list -deps` listing. Each line
// is cut at its first space, which drops a test variant's bracketed
// annotation, and a test main's .test suffix is dropped.
func listed(listing string) []string {
	var paths []string
	for line := range strings.Lines(listing) {
		path, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		if path == "" {
			continue
		}
		paths = append(paths, strings.TrimSuffix(path, ".test"))
	}
	return paths
}

// covers reports whether entry names path, as [layer] defines an entry.
func covers(entry, path string) bool {
	if pkg, exact := strings.CutSuffix(entry, "$"); exact {
		return path == pkg
	}
	return path == entry || strings.HasPrefix(path, entry+"/")
}

// violations returns each path in paths that l forbids, once each, in
// listing order.
func (l layer) violations(paths []string) []string {
	var bad []string
	for _, p := range paths {
		outside := len(l.within) > 0 && strings.HasPrefix(p, module) &&
			!slices.ContainsFunc(l.within, func(w string) bool { return covers(w, p) })
		if (outside || slices.ContainsFunc(l.forbidden, func(f string) bool { return covers(f, p) })) &&
			!slices.Contains(bad, p) {
			bad = append(bad, p)
		}
	}
	return bad
}

// root returns the import path of the package l's pattern is rooted at.
func (l layer) root() string {
	return module + strings.TrimSuffix(strings.TrimPrefix(l.pattern, "./"), "/...")
}

// TestLayering checks each row of [layers] against the dependency closure
// `go list -deps` reports. Go's test cache cannot see that subprocess's
// reads, so `make test` runs this test again with -count=1.
func TestLayering(t *testing.T) {
	for _, l := range layers {
		t.Run(l.name, func(t *testing.T) {
			t.Parallel()
			args := []string{"-deps"}
			if l.withTests {
				args = append(args, "-test")
			}
			out, err := goList(t.Context(), repo, append(args, l.pattern)...)
			if err != nil {
				t.Fatal(err)
			}
			paths := listed(out)
			if !slices.Contains(paths, l.root()) {
				t.Fatalf("go list -deps %s never names %s; the row proves nothing:\n%s", l.pattern, l.root(), out)
			}
			if bad := l.violations(paths); len(bad) > 0 {
				t.Errorf("%s depends on paths its layer forbids:\n%s", l.pattern, strings.Join(bad, "\n"))
			}
		})
	}
}

// TestLayerCheckFiresOnItsOwnListing proves [listed] and
// [layer.violations] name what a rule forbids in a canned listing, and
// pass what it allows.
func TestLayerCheckFiresOnItsOwnListing(t *testing.T) {
	server := layer{forbidden: []string{module + "internal/harness", "github.com/getkin"}}
	protocol := layer{within: []string{module + "internal/opensubsonic"}}
	leaf := layer{within: []string{module + "internal/fsys$"}}
	pair := layer{within: []string{module + "internal/tokens$", module + "internal/atomicfile$"}}
	exact := layer{forbidden: internal("auth$", "engine")}
	tests := []struct {
		name    string
		layer   layer
		listing []string
		want    []string
	}{
		{
			name:    "a forbidden tree and a third-party prefix",
			layer:   server,
			listing: []string{"net/http", module + "internal/harness/subsonic/grade", "github.com/getkin/kin-openapi/openapi3"},
			want:    []string{module + "internal/harness/subsonic/grade", "github.com/getkin/kin-openapi/openapi3"},
		},
		{
			name:    "the forbidden tree's root",
			layer:   server,
			listing: []string{module + "internal/harness"},
			want:    []string{module + "internal/harness"},
		},
		{
			name:    "a sibling with the forbidden name as a prefix",
			layer:   server,
			listing: []string{module + "internal/harnessx"},
		},
		{
			name:    "a test variant line",
			layer:   server,
			listing: []string{module + "internal/harness/corpus/conform [" + module + "internal/harness/corpus/conform.test]"},
			want:    []string{module + "internal/harness/corpus/conform"},
		},
		{
			name:  "the layer and its test variants stay within",
			layer: protocol,
			listing: []string{
				"net/http",
				module + "internal/opensubsonic",
				module + "internal/opensubsonic [" + module + "internal/opensubsonic.test]",
				module + "internal/opensubsonic.test",
			},
		},
		{
			name:    "third party is outside the module",
			layer:   protocol,
			listing: []string{"golang.org/x/text/unicode/norm"},
		},
		{
			name:    "a module path outside within",
			layer:   protocol,
			listing: []string{"net/http", module + "internal/atomicfile"},
			want:    []string{module + "internal/atomicfile"},
		},
		{
			name:    "a sibling with within's name as a prefix",
			layer:   protocol,
			listing: []string{module + "internal/opensubsonicx"},
			want:    []string{module + "internal/opensubsonicx"},
		},
		{
			name:    "a violation in a test variant line, named once",
			layer:   protocol,
			listing: []string{module + "internal/config [" + module + "internal/opensubsonic.test]", module + "internal/config"},
			want:    []string{module + "internal/config"},
		},
		{
			name:    "a leaf with two packages within reaches both",
			layer:   pair,
			listing: []string{module + "internal/tokens", module + "internal/atomicfile", "net/http"},
		},
		{
			name:    "a leaf with two packages within reaches nothing else",
			layer:   pair,
			listing: []string{module + "internal/tokens", module + "internal/store", module + "internal/atomicfile/sub"},
			want:    []string{module + "internal/store", module + "internal/atomicfile/sub"},
		},
		{
			name:    "a leaf reaches no package under it",
			layer:   leaf,
			listing: []string{module + "internal/fsys", module + "internal/fsys/sub"},
			want:    []string{module + "internal/fsys/sub"},
		},
		{
			name:    "an exact entry passes the package's children",
			layer:   exact,
			listing: []string{module + "internal/auth", module + "internal/auth/sub", module + "internal/engine/tag"},
			want:    []string{module + "internal/auth", module + "internal/engine/tag"},
		},
		{
			name:  "empty",
			layer: server,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			listing := strings.Join(tt.listing, "\n")
			if got := tt.layer.violations(listed(listing)); !slices.Equal(got, tt.want) {
				t.Errorf("violations = %v, want %v", got, tt.want)
			}
		})
	}
}

// memberStateForbidden is what a member-state package may not reach:
// the music API, the server shell, sessions, operations, the web app,
// and intake.
var memberStateForbidden = internal("subsonic", "serve", "auth", "ops", "webapp", "intake")

// memberStateLayers names the rows of [layers] for the five packages
// that own a member's state.
var memberStateLayers = []string{"stars", "plays", "playlist", "playqueue", "notes"}

// TestMemberStateLayers proves each member-state row exists and forbids
// every package that serves or authorizes a request, and intake, in a
// canned listing, so a row cannot pass by forbidding nothing.
//
// Mutation: a layer row that forbids nothing.
func TestMemberStateLayers(t *testing.T) {
	listing := internal("subsonic", "serve", "auth", "ops/opshttp", "webapp", "intake/gate")
	for _, name := range memberStateLayers {
		t.Run(name, func(t *testing.T) {
			i := slices.IndexFunc(layers, func(l layer) bool { return l.name == name })
			if i < 0 {
				t.Fatalf("layers has no row named %s", name)
			}
			if got := layers[i].violations(listing); !slices.Equal(got, listing) {
				t.Errorf("violations = %v, want every one of %v", got, listing)
			}
		})
	}
}

// TestDecisionQueueLayers proves the queue row exists and forbids all
// six packages it is written to forbid, in a canned listing, so it
// cannot pass by forbidding nothing.
//
// Mutation: a queue row that forbids nothing.
func TestDecisionQueueLayers(t *testing.T) {
	listing := internal("intake", "ops", "subsonic", "serve", "auth", "webapp")
	i := slices.IndexFunc(layers, func(l layer) bool { return l.pattern == "./internal/queue" })
	if i < 0 {
		t.Fatal("layers has no row for ./internal/queue")
	}
	if got := layers[i].violations(listing); !slices.Equal(got, listing) {
		t.Errorf("violations = %v, want every one of %v", got, listing)
	}
}

package config

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// panicMessage runs fn and returns the recovered panic's message,
// failing the test if fn does not panic.
func panicMessage(t *testing.T, fn func()) string {
	t.Helper()
	var msg string
	func() {
		defer func() {
			if r := recover(); r != nil {
				msg = fmt.Sprint(r)
			}
		}()
		fn()
	}()
	if msg == "" {
		t.Fatal("want panic, got none")
	}
	return msg
}

func TestRegistry_AccessorsReturnCopy(t *testing.T) {
	r := NewRegistry()
	r.AddIntegrationClass(IntegrationClass{Name: "test", Flag: testKey("DUBPLATE_TEST_FLAG", NotSensitive)})
	r.AddThreshold(Threshold{Key: "DUBPLATE_TEST_THRESH", Kind: KindInt, Description: testDescription, Sensitivity: NotSensitive, Default: "1"})
	r.AddIdentitySource(IdentitySource{Name: "test", Selector: "DUBPLATE_TEST_SELECTOR"})

	t.Run("WallRows", func(t *testing.T) {
		got := r.WallRows()
		got[0].Key = "mutated"
		if r.ownedWall[0].Key == "mutated" {
			t.Fatal("WallRows() leaked the backing array")
		}
	})
	t.Run("ReservedClasses", func(t *testing.T) {
		got := r.ReservedClasses()
		got[0].Name = "mutated"
		if r.reservedClasses[0].Name == "mutated" {
			t.Fatal("ReservedClasses() leaked the backing array")
		}
	})
	t.Run("IntegrationClasses", func(t *testing.T) {
		got := r.IntegrationClasses()
		got[0].Name = "mutated"
		if r.integrationClasses[0].Name == "mutated" {
			t.Fatal("IntegrationClasses() leaked the backing array")
		}
	})
	t.Run("Thresholds", func(t *testing.T) {
		got := r.Thresholds()
		got[0].Key = "mutated"
		if r.thresholds[0].Key == "mutated" {
			t.Fatal("Thresholds() leaked the backing array")
		}
	})
	t.Run("IdentitySources", func(t *testing.T) {
		got := r.IdentitySources()
		got[0].Name = "mutated"
		if r.identitySources[0].Name == "mutated" {
			t.Fatal("IdentitySources() leaked the backing array")
		}
	})
	t.Run("Superseded", func(t *testing.T) {
		// The superseded names have no accessor: Load is the only way
		// a caller meets one, and it refuses with the seeded reason.
		_, err := Load(append(baseEnviron(), "DUBPLATE_LIBRARY_DIR=/srv/music/old"), r)
		const want = "DUBPLATE_LIBRARY_DIR: renamed to DUBPLATE_LIBRARY_ROOT"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("Load with a superseded name = %v, want a refusal containing %q", err, want)
		}
	})
}

// TestCollisionGate_WithinFamily fires O5 class 1 (a key declared twice
// within one family) once per family, so mutation 1 (drop the
// duplicate check from one family's entry point) can be counted
// per-family rather than as a single pass or fail.
func TestCollisionGate_WithinFamily(t *testing.T) {
	tests := []struct {
		name string
		fn   func(r *Registry)
	}{
		{
			name: "owned wall",
			fn: func(r *Registry) {
				r.AddWallRow(KeyDecl{Key: "DUBPLATE_TEST_DUP", Description: testDescription, Sensitivity: NotSensitive})
				r.AddWallRow(KeyDecl{Key: "DUBPLATE_TEST_DUP", Description: testDescription, Sensitivity: NotSensitive})
			},
		},
		{
			name: "reserved classes",
			fn: func(r *Registry) {
				r.AddReservedClass(ReservedClass{Name: "test a", Keys: []string{"DUBPLATE_TEST_DUP"}})
				r.AddReservedClass(ReservedClass{Name: "test b", Keys: []string{"DUBPLATE_TEST_DUP"}})
			},
		},
		{
			name: "reserved classes, single class repeats its own key",
			fn: func(r *Registry) {
				r.AddReservedClass(ReservedClass{Name: "test", Keys: []string{"DUBPLATE_TEST_DUP", "DUBPLATE_TEST_DUP"}})
			},
		},
		{
			name: "integration classes",
			fn: func(r *Registry) {
				r.AddIntegrationClass(IntegrationClass{Name: "test a", Flag: testKey("DUBPLATE_TEST_FLAG_A", NotSensitive), Required: []KeyDecl{testKey("DUBPLATE_TEST_DUP", NotSensitive)}})
				r.AddIntegrationClass(IntegrationClass{Name: "test b", Flag: testKey("DUBPLATE_TEST_FLAG_B", NotSensitive), Required: []KeyDecl{testKey("DUBPLATE_TEST_DUP", NotSensitive)}})
			},
		},
		{
			name: "integration classes, single class repeats a Required key",
			fn: func(r *Registry) {
				r.AddIntegrationClass(IntegrationClass{Name: "test", Flag: testKey("DUBPLATE_TEST_FLAG", NotSensitive), Required: []KeyDecl{testKey("DUBPLATE_TEST_DUP", NotSensitive), testKey("DUBPLATE_TEST_DUP", NotSensitive)}})
			},
		},
		{
			name: "thresholds",
			fn: func(r *Registry) {
				r.AddThreshold(Threshold{Key: "DUBPLATE_TEST_DUP", Kind: KindInt, Description: testDescription, Sensitivity: NotSensitive, Default: "1"})
				r.AddThreshold(Threshold{Key: "DUBPLATE_TEST_DUP", Kind: KindInt, Description: testDescription, Sensitivity: NotSensitive, Default: "2"})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := panicMessage(t, func() { tt.fn(NewRegistry()) })
			if !strings.Contains(msg, "DUBPLATE_TEST_DUP") {
				t.Errorf("panic message %q does not name the offending key", msg)
			}
		})
	}
}

// TestCollisionGate_CrossFamily fires O5 class 2: a key declared in
// one family and also in another. It must fail independently of
// TestCollisionGate_WithinFamily, proving the two checks are separate
// (mutation 2).
func TestCollisionGate_CrossFamily(t *testing.T) {
	r := NewRegistry()
	r.AddReservedClass(ReservedClass{Name: "test", Keys: []string{"DUBPLATE_TEST_CROSS"}})

	msg := panicMessage(t, func() {
		r.AddIntegrationClass(IntegrationClass{Name: "test", Flag: testKey("DUBPLATE_TEST_FLAG", NotSensitive), Required: []KeyDecl{testKey("DUBPLATE_TEST_CROSS", NotSensitive)}})
	})
	if !strings.Contains(msg, "DUBPLATE_TEST_CROSS") {
		t.Errorf("panic message %q does not name the offending key", msg)
	}
	if !strings.Contains(msg, familyReserved) || !strings.Contains(msg, familyIntegration) {
		t.Errorf("panic message %q does not name both families", msg)
	}
}

// TestCollisionGate_RequiredCrossFamily proves an integration class's
// Required key claims across families exactly as its Flag does: a
// Required key that repeats a reserved-class key panics naming both
// families, rather than registering silently.
func TestCollisionGate_RequiredCrossFamily(t *testing.T) {
	r := NewRegistry()
	r.AddReservedClass(ReservedClass{Name: "test", Keys: []string{"DUBPLATE_TEST_REQUIRED_CROSS"}})

	msg := panicMessage(t, func() {
		r.AddIntegrationClass(IntegrationClass{Name: "test", Flag: testKey("DUBPLATE_TEST_FLAG", NotSensitive), Required: []KeyDecl{testKey("DUBPLATE_TEST_REQUIRED_CROSS", NotSensitive)}})
	})
	if !strings.Contains(msg, "DUBPLATE_TEST_REQUIRED_CROSS") {
		t.Errorf("panic message %q does not name the offending key", msg)
	}
	if !strings.Contains(msg, familyReserved) || !strings.Contains(msg, familyIntegration) {
		t.Errorf("panic message %q does not name both families", msg)
	}
}

// TestCollisionGate_MissingPrefix fires O5 class 3: a declared key
// without the DUBPLATE_ prefix (Resolution R16). The threshold case
// proves the prefix rule holds for the one family whose entry point
// can also skip the claim itself (AddThreshold's R5 pairing skip),
// requirePrefix (registry.go) running unconditionally ahead of that
// skip.
func TestCollisionGate_MissingPrefix(t *testing.T) {
	tests := []struct {
		name string
		fn   func(r *Registry)
	}{
		{
			name: "reserved classes",
			fn: func(r *Registry) {
				r.AddReservedClass(ReservedClass{Name: "test", Keys: []string{"BAD_NO_PREFIX"}})
			},
		},
		{
			name: "thresholds",
			fn: func(r *Registry) {
				r.AddThreshold(Threshold{Key: "BAD_NO_PREFIX", Description: testDescription, Sensitivity: NotSensitive, Kind: KindInt, Default: "1"})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := panicMessage(t, func() { tt.fn(NewRegistry()) })
			if !strings.Contains(msg, "BAD_NO_PREFIX") {
				t.Errorf("panic message %q does not name the offending key", msg)
			}
			if !strings.Contains(msg, "without the DUBPLATE_ prefix") {
				t.Errorf("panic message %q does not name the missing prefix", msg)
			}
		})
	}
}

// TestCollisionGate_KindDefaultMismatch pins that AddThreshold refuses
// a threshold whose Default does not parse under its Kind, or whose
// Kind names no parser. A float default declared with no Kind carries
// the zero Kind, which names no parser, so it panics rather than
// reading as an integer.
func TestCollisionGate_KindDefaultMismatch(t *testing.T) {
	tests := []struct {
		name string
		th   Threshold
		want string
	}{
		{
			name: "float default with no explicit Kind",
			th:   Threshold{Key: "DUBPLATE_STRONG_REC_THRESH", Description: testDescription, Sensitivity: NotSensitive, Default: "0.04"},
			want: "DUBPLATE_STRONG_REC_THRESH: unnamed threshold kind Kind(0)",
		},
		{
			name: "float default under KindInt",
			th:   Threshold{Key: "DUBPLATE_STRONG_REC_THRESH", Kind: KindInt, Description: testDescription, Sensitivity: NotSensitive, Default: "0.04"},
			want: `DUBPLATE_STRONG_REC_THRESH: invalid default "0.04"`,
		},
		{
			name: "Kind names no parser",
			th:   Threshold{Key: "DUBPLATE_TEST_UNNAMED_KIND", Description: testDescription, Sensitivity: NotSensitive, Kind: Kind(99), Default: "1"},
			want: "DUBPLATE_TEST_UNNAMED_KIND: unnamed threshold kind Kind(99)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := panicMessage(t, func() { NewRegistry().AddThreshold(tt.th) })
			if !strings.Contains(msg, tt.want) {
				t.Errorf("panic message %q, want it to contain %q", msg, tt.want)
			}
		})
	}
}

// TestCollisionGate_KindStringEmptyDefault fires the KindString half of
// O5 class 4: an empty Default is KindString's one invalid value,
// because wall.get's empty-equals-unset convention would otherwise make
// an empty-string default indistinguishable from no default at all. No
// real declaration exists yet, so this is a scratch fixture.
func TestCollisionGate_KindStringEmptyDefault(t *testing.T) {
	msg := panicMessage(t, func() {
		NewRegistry().AddThreshold(Threshold{Key: "DUBPLATE_TEST_STRING", Description: testDescription, Sensitivity: NotSensitive, Kind: KindString, Default: ""})
	})
	if !strings.Contains(msg, "DUBPLATE_TEST_STRING") {
		t.Errorf("panic message %q does not name the offending key", msg)
	}
}

// TestCollisionGate_WallRowWithoutPrefix fires O5 class 6: a wall row
// whose name is not a DUBPLATE_-prefixed key.
func TestCollisionGate_WallRowWithoutPrefix(t *testing.T) {
	r := NewRegistry()
	msg := panicMessage(t, func() {
		r.AddWallRow(KeyDecl{Key: "not a prefixed key", Description: testDescription, Sensitivity: NotSensitive})
	})
	if !strings.Contains(msg, "not a prefixed key") || !strings.Contains(msg, "without the DUBPLATE_ prefix") {
		t.Errorf("panic message %q, want it to name the offending row and the missing prefix", msg)
	}
	if _, ok := r.claims["not a prefixed key"]; ok {
		t.Error("a refused wall row was claimed as a key")
	}
}

// TestCollisionGate_IntegrationFlag fires O5 class 5: an integration
// class with an empty Flag, or whose Flag also appears in its own
// Required set.
func TestCollisionGate_IntegrationFlag(t *testing.T) {
	tests := []struct {
		name  string
		class IntegrationClass
		want  string
	}{
		{
			name:  "empty flag",
			class: IntegrationClass{Name: "test"},
			want:  "test",
		},
		{
			name:  "flag in required",
			class: IntegrationClass{Name: "test", Flag: testKey("DUBPLATE_TEST_FLAG", NotSensitive), Required: []KeyDecl{testKey("DUBPLATE_TEST_FLAG", NotSensitive)}},
			want:  "integration class's Flag DUBPLATE_TEST_FLAG also appears in its own key set",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := panicMessage(t, func() { NewRegistry().AddIntegrationClass(tt.class) })
			if !strings.Contains(msg, tt.want) {
				t.Errorf("panic message %q does not name %q", msg, tt.want)
			}
		})
	}
}

// TestNewRegistry_Independent proves the property Task 4's retirement
// of the sync.OnceFunc rests on: a registry built from NewRegistry is
// independent of every other, and registering the same declaration
// into two separately-constructed registries panics in neither.
func TestNewRegistry_Independent(t *testing.T) {
	r1 := NewRegistry()
	r2 := NewRegistry()

	before := len(r2.WallRows())
	r1.AddWallRow(KeyDecl{Key: "DUBPLATE_TEST_ONLY_R1", Description: testDescription, Sensitivity: NotSensitive})
	if got := len(r2.WallRows()); got != before {
		t.Fatalf("registering into r1 changed r2's WallRows() length: %d, want %d", got, before)
	}

	r3 := NewRegistry()
	r4 := NewRegistry()
	shared := KeyDecl{Key: "DUBPLATE_TEST_SHARED", Description: testDescription, Sensitivity: NotSensitive}
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				t.Fatalf("registering the shared declaration into r3 panicked: %v", rec)
			}
		}()
		r3.AddWallRow(shared)
	}()
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				t.Fatalf("registering the shared declaration into r4 panicked: %v", rec)
			}
		}()
		r4.AddWallRow(shared)
	}()
}

// TestCollisionGate_IdentitySource fires the registration gate for the
// identity-source family: every check that makes a mis-declared source
// a loud programmer error at registration rather than a wrong answer
// at load.
func TestCollisionGate_IdentitySource(t *testing.T) {
	tests := []struct {
		name string
		fn   func(r *Registry)
		want string
	}{
		{
			name: "duplicate source name",
			fn: func(r *Registry) {
				r.AddIdentitySource(IdentitySource{Name: "dup", Selector: "DUBPLATE_TEST_SELECTOR"})
				r.AddIdentitySource(IdentitySource{Name: "dup", Selector: "DUBPLATE_TEST_SELECTOR"})
			},
			want: "dup: identity source already declared",
		},
		{
			name: "a second selector",
			fn: func(r *Registry) {
				r.AddIdentitySource(IdentitySource{Name: "first", Selector: "DUBPLATE_TEST_SELECTOR"})
				r.AddIdentitySource(IdentitySource{Name: "second", Selector: "DUBPLATE_TEST_OTHER_SELECTOR"})
			},
			want: "DUBPLATE_TEST_OTHER_SELECTOR",
		},
		{
			name: "empty name",
			fn: func(r *Registry) {
				r.AddIdentitySource(IdentitySource{Selector: "DUBPLATE_TEST_SELECTOR"})
			},
			want: "identity source declared with an empty Name",
		},
		{
			name: "selector without the prefix",
			fn: func(r *Registry) {
				r.AddIdentitySource(IdentitySource{Name: "test", Selector: "BAD_NO_PREFIX"})
			},
			want: "BAD_NO_PREFIX: declared in " + familyIdentitySource + " without the DUBPLATE_ prefix",
		},
		{
			name: "key without the prefix",
			fn: func(r *Registry) {
				r.AddIdentitySource(IdentitySource{Name: "test", Selector: "DUBPLATE_TEST_SELECTOR", Required: []KeyDecl{testKey("BAD_NO_PREFIX", NotSensitive)}})
			},
			want: "BAD_NO_PREFIX: declared in " + familyIdentitySource + " without the DUBPLATE_ prefix",
		},
		{
			name: "the selector in the source's own key set",
			fn: func(r *Registry) {
				r.AddIdentitySource(IdentitySource{Name: "test", Selector: "DUBPLATE_TEST_SELECTOR", Optional: []KeyDecl{testKey("DUBPLATE_TEST_SELECTOR", NotSensitive)}})
			},
			want: "identity source's Selector DUBPLATE_TEST_SELECTOR also appears in its own key set",
		},
		{
			name: "a key repeated across Required and Optional",
			fn: func(r *Registry) {
				r.AddIdentitySource(IdentitySource{
					Name:     "test",
					Selector: "DUBPLATE_TEST_SELECTOR",
					Required: []KeyDecl{testKey("DUBPLATE_TEST_DUP", NotSensitive)},
					Optional: []KeyDecl{testKey("DUBPLATE_TEST_DUP", NotSensitive)},
				})
			},
			want: "DUBPLATE_TEST_DUP",
		},
		{
			name: "a key another family already claimed",
			fn: func(r *Registry) {
				r.AddReservedClass(ReservedClass{Name: "test", Keys: []string{"DUBPLATE_TEST_CROSS"}})
				r.AddIdentitySource(IdentitySource{Name: "test", Selector: "DUBPLATE_TEST_SELECTOR", Required: []KeyDecl{testKey("DUBPLATE_TEST_CROSS", NotSensitive)}})
			},
			want: "DUBPLATE_TEST_CROSS: already declared in " + familyReserved + ", cannot also declare in " + familyIdentitySource,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := panicMessage(t, func() { tt.fn(NewRegistry()) })
			if !strings.Contains(msg, tt.want) {
				t.Errorf("panic message %q, want it to contain %q", msg, tt.want)
			}
		})
	}
}

// TestIdentitySource_SharedKeyAcrossSources proves the one overlap the
// family allows on purpose: two sources may require the same key,
// because two ways of establishing identity can legitimately need one
// value (a deployment's public URL, say). Registry.claim permits a
// repeat claim from the same family, and this is the case that relies
// on it.
func TestIdentitySource_SharedKeyAcrossSources(t *testing.T) {
	r := NewRegistry()
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("two sources sharing one required key panicked: %v", rec)
		}
	}()
	r.AddIdentitySource(IdentitySource{Name: "first", Selector: "DUBPLATE_TEST_SELECTOR", Required: []KeyDecl{testKey("DUBPLATE_TEST_SHARED_KEY", NotSensitive)}})
	r.AddIdentitySource(IdentitySource{Name: "second", Selector: "DUBPLATE_TEST_SELECTOR", Required: []KeyDecl{testKey("DUBPLATE_TEST_SHARED_KEY", NotSensitive)}})
}

// TestRegistry_EnvKeys proves EnvKeys yields the wall rows, the identity
// source keys, the integration keys, and the thresholds, in that order
// and each in declaration order, yields a key two sources share once,
// leaves out a store-homed setting, and stops when the caller does.
func TestRegistry_EnvKeys(t *testing.T) {
	r := NewRegistry()
	r.AddWallRow(testKey("DUBPLATE_TEST_ROW", Sensitive))
	r.AddThreshold(Threshold{Key: "DUBPLATE_TEST_THRESH", Kind: KindInt, Default: "1", Description: testDescription, Sensitivity: NotSensitive})
	r.AddIntegrationClass(IntegrationClass{Name: "test", Flag: testKey("DUBPLATE_TEST_FLAG", NotSensitive), Required: []KeyDecl{testKey("DUBPLATE_TEST_REMOTE", Sensitive)}})
	r.AddIdentitySource(IdentitySource{Name: "first", Selector: "DUBPLATE_TEST_ROW", Required: []KeyDecl{testKey("DUBPLATE_TEST_SHARED", Sensitive)}, Optional: []KeyDecl{testKey("DUBPLATE_TEST_OPTIONAL", NotSensitive)}})
	r.AddIdentitySource(IdentitySource{Name: "second", Selector: "DUBPLATE_TEST_ROW", Required: []KeyDecl{testKey("DUBPLATE_TEST_SHARED", Sensitive)}})
	r.AddSetting(testSetting("DUBPLATE_TEST_SETTING"))

	var got []string
	for k := range r.EnvKeys() {
		got = append(got, k.Key+" "+k.Sensitivity.String())
	}
	want := []string{
		"DUBPLATE_LIBRARY_ROOT sensitive",
		"DUBPLATE_STATE_DIR sensitive",
		"DUBPLATE_SITE_NAME not sensitive",
		"DUBPLATE_ADMIN_EMAIL sensitive",
		"DUBPLATE_TEST_ROW sensitive",
		"DUBPLATE_TEST_SHARED sensitive",
		"DUBPLATE_TEST_OPTIONAL not sensitive",
		"DUBPLATE_TEST_FLAG not sensitive",
		"DUBPLATE_TEST_REMOTE sensitive",
		"DUBPLATE_TEST_THRESH not sensitive",
	}
	if !slices.Equal(got, want) {
		t.Errorf("EnvKeys() = %q, want %q", got, want)
	}

	var first []string
	for k := range r.EnvKeys() {
		first = append(first, k.Key)
		break
	}
	if !slices.Equal(first, []string{"DUBPLATE_LIBRARY_ROOT"}) {
		t.Errorf("EnvKeys() after break = %q, want only the first key", first)
	}
}

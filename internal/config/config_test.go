package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

// baseEnviron returns a minimal environ with every owned-now key set
// to a valid value, so a test can override or add exactly the entries
// its case needs.
func baseEnviron() []string {
	return []string{
		"DUBPLATE_LIBRARY_ROOT=/srv/music/library",
		"DUBPLATE_STATE_DIR=/var/lib/dubplate",
		"DUBPLATE_SITE_NAME=Test Family",
		"DUBPLATE_ADMIN_EMAIL=admin@example.org",
	}
}

func TestLoad_ContractTable(t *testing.T) {
	tests := []struct {
		name       string
		environ    []string
		wantErr    bool
		errContain []string // every substring must appear in the joined error
		check      func(t *testing.T, cfg *Config)
	}{
		{
			name:    "all present",
			environ: baseEnviron(),
			wantErr: false,
			check: func(t *testing.T, cfg *Config) {
				if cfg.LibraryRoot != "/srv/music/library" {
					t.Errorf("LibraryRoot = %q, want /srv/music/library", cfg.LibraryRoot)
				}
				if cfg.StateDir != "/var/lib/dubplate" {
					t.Errorf("StateDir = %q, want /var/lib/dubplate", cfg.StateDir)
				}
				if cfg.SiteName != "Test Family" {
					t.Errorf("SiteName = %q, want Test Family", cfg.SiteName)
				}
				if cfg.adminAddress != "admin@example.org" {
					t.Errorf("AdminAddress = %q, want admin@example.org", cfg.adminAddress)
				}
			},
		},
		{
			name: "one missing",
			environ: []string{
				"DUBPLATE_LIBRARY_ROOT=/srv/music/library",
				"DUBPLATE_STATE_DIR=/var/lib/dubplate",
				"DUBPLATE_SITE_NAME=Test Family",
			},
			wantErr:    true,
			errContain: []string{"DUBPLATE_ADMIN_EMAIL"},
		},
		{
			name: "several missing",
			environ: []string{
				"DUBPLATE_SITE_NAME=Test Family",
			},
			wantErr: true,
			errContain: []string{
				"DUBPLATE_LIBRARY_ROOT",
				"DUBPLATE_STATE_DIR",
				"DUBPLATE_ADMIN_EMAIL",
			},
		},
		{
			name: "bad email",
			environ: append(dropKey(baseEnviron(), "DUBPLATE_ADMIN_EMAIL"),
				"DUBPLATE_ADMIN_EMAIL=not-an-address"),
			wantErr:    true,
			errContain: []string{"DUBPLATE_ADMIN_EMAIL"},
		},
		{
			name: "email normalized",
			environ: append(dropKey(baseEnviron(), "DUBPLATE_ADMIN_EMAIL"),
				"DUBPLATE_ADMIN_EMAIL=Geoff <GEOFF@X.ORG>"),
			wantErr: false,
			check: func(t *testing.T, cfg *Config) {
				if cfg.adminAddress != "geoff@x.org" {
					t.Errorf("AdminAddress = %q, want geoff@x.org", cfg.adminAddress)
				}
			},
		},
		{
			name:       "reserved key early",
			environ:    append(baseEnviron(), "DUBPLATE_INBOX_DIR=x"),
			wantErr:    true,
			errContain: []string{"pipeline"},
		},
		{
			name:       "deleted, dubplate_navidrome_url",
			environ:    append(baseEnviron(), "DUBPLATE_NAVIDROME_URL=x"),
			wantErr:    true,
			errContain: []string{"DUBPLATE_NAVIDROME_URL: unknown configuration key"},
		},
		{
			name:       "deleted, dubplate_navidrome_admin_user",
			environ:    append(baseEnviron(), "DUBPLATE_NAVIDROME_ADMIN_USER=x"),
			wantErr:    true,
			errContain: []string{"DUBPLATE_NAVIDROME_ADMIN_USER: unknown configuration key"},
		},
		{
			name:       "deleted, dubplate_navidrome_admin_password",
			environ:    append(baseEnviron(), "DUBPLATE_NAVIDROME_ADMIN_PASSWORD=x"),
			wantErr:    true,
			errContain: []string{"DUBPLATE_NAVIDROME_ADMIN_PASSWORD: unknown configuration key"},
		},
		{
			name:       "deleted, dubplate_ping_navidrome_url",
			environ:    append(baseEnviron(), "DUBPLATE_PING_NAVIDROME_URL=x"),
			wantErr:    true,
			errContain: []string{"DUBPLATE_PING_NAVIDROME_URL: unknown configuration key"},
		},
		{
			name:       "retired, dubplate_public_navidrome_url",
			environ:    append(baseEnviron(), "DUBPLATE_PUBLIC_NAVIDROME_URL=x"),
			wantErr:    true,
			errContain: []string{"DUBPLATE_PUBLIC_NAVIDROME_URL: retired: dubplate integrates with no external streamer"},
		},
		{
			name:       "retired, dubplate_navidrome_db",
			environ:    append(baseEnviron(), "DUBPLATE_NAVIDROME_DB=x"),
			wantErr:    true,
			errContain: []string{"DUBPLATE_NAVIDROME_DB: retired: dubplate integrates with no external streamer"},
		},
		{
			name:       "retired, dubplate_access_team_domain",
			environ:    append(baseEnviron(), "DUBPLATE_ACCESS_TEAM_DOMAIN=x"),
			wantErr:    true,
			errContain: []string{"DUBPLATE_ACCESS_TEAM_DOMAIN: retired: dubplate delegates sign-in to no external service"},
		},
		{
			name:       "retired, dubplate_access_aud",
			environ:    append(baseEnviron(), "DUBPLATE_ACCESS_AUD=x"),
			wantErr:    true,
			errContain: []string{"DUBPLATE_ACCESS_AUD: retired: dubplate delegates sign-in to no external service"},
		},
		{
			// A key left over from the backup command fails the load with
			// its message verbatim, one row per name.
			name:    "retired, backup enabled",
			environ: append(baseEnviron(), "DUBPLATE_BACKUP_ENABLED=x"),
			wantErr: true,
			errContain: []string{"DUBPLATE_BACKUP_ENABLED: retired: dubplate no longer makes backups; " +
				"\"Backup\" in docs/server-runbook.md says how to make them"},
		},
		{
			name:    "retired, backup remote",
			environ: append(baseEnviron(), "DUBPLATE_BACKUP_REMOTE=x"),
			wantErr: true,
			errContain: []string{"DUBPLATE_BACKUP_REMOTE: retired: dubplate no longer makes backups; " +
				"\"Backup\" in docs/server-runbook.md says how to make them"},
		},
		{
			name:    "retired, backup guard fraction",
			environ: append(baseEnviron(), "DUBPLATE_BACKUP_GUARD_FRACTION=x"),
			wantErr: true,
			errContain: []string{"DUBPLATE_BACKUP_GUARD_FRACTION: retired: dubplate no longer makes backups; " +
				"\"Backup\" in docs/server-runbook.md says how to make them"},
		},
		{
			name:    "retired, backup snapshot keep",
			environ: append(baseEnviron(), "DUBPLATE_BACKUP_SNAPSHOT_KEEP=x"),
			wantErr: true,
			errContain: []string{"DUBPLATE_BACKUP_SNAPSHOT_KEEP: retired: dubplate no longer makes backups; " +
				"\"Backup\" in docs/server-runbook.md says how to make them"},
		},
		{
			name:    "retired, backup archive retention",
			environ: append(baseEnviron(), "DUBPLATE_BACKUP_ARCHIVE_RETENTION=x"),
			wantErr: true,
			errContain: []string{"DUBPLATE_BACKUP_ARCHIVE_RETENTION: retired: dubplate no longer makes backups; " +
				"\"Backup\" in docs/server-runbook.md says how to make them"},
		},
		{
			name:    "retired, backup ping url",
			environ: append(baseEnviron(), "DUBPLATE_PING_BACKUP_URL=x"),
			wantErr: true,
			errContain: []string{"DUBPLATE_PING_BACKUP_URL: retired: dubplate no longer makes backups; " +
				"\"Backup\" in docs/server-runbook.md says how to make them"},
		},
		{
			name:    "retired, r2 account id",
			environ: append(baseEnviron(), "DUBPLATE_R2_ACCOUNT_ID=x"),
			wantErr: true,
			errContain: []string{"DUBPLATE_R2_ACCOUNT_ID: retired: dubplate no longer makes backups; " +
				"\"Backup\" in docs/server-runbook.md says how to make them"},
		},
		{
			name:    "retired, r2 bucket",
			environ: append(baseEnviron(), "DUBPLATE_R2_BUCKET=x"),
			wantErr: true,
			errContain: []string{"DUBPLATE_R2_BUCKET: retired: dubplate no longer makes backups; " +
				"\"Backup\" in docs/server-runbook.md says how to make them"},
		},
		{
			name:    "retired, r2 remote",
			environ: append(baseEnviron(), "DUBPLATE_R2_REMOTE=x"),
			wantErr: true,
			errContain: []string{"DUBPLATE_R2_REMOTE: retired: dubplate no longer makes backups; " +
				"\"Backup\" in docs/server-runbook.md says how to make them"},
		},
		{
			name:    "retired, r2 access key id",
			environ: append(baseEnviron(), "DUBPLATE_R2_ACCESS_KEY_ID=x"),
			wantErr: true,
			errContain: []string{"DUBPLATE_R2_ACCESS_KEY_ID: retired: dubplate no longer makes backups; " +
				"\"Backup\" in docs/server-runbook.md says how to make them"},
		},
		{
			name:    "retired, r2 secret access key",
			environ: append(baseEnviron(), "DUBPLATE_R2_SECRET_ACCESS_KEY=x"),
			wantErr: true,
			errContain: []string{"DUBPLATE_R2_SECRET_ACCESS_KEY: retired: dubplate no longer makes backups; " +
				"\"Backup\" in docs/server-runbook.md says how to make them"},
		},
		{
			name:    "retired, backup staging",
			environ: append(baseEnviron(), "DUBPLATE_BACKUP_STAGING=x"),
			wantErr: true,
			errContain: []string{"DUBPLATE_BACKUP_STAGING: retired: dubplate no longer makes backups; " +
				"\"Backup\" in docs/server-runbook.md says how to make them"},
		},
		{
			name:       "superseded rename, library",
			environ:    append(baseEnviron(), "DUBPLATE_LIBRARY_DIR=x"),
			wantErr:    true,
			errContain: []string{"DUBPLATE_LIBRARY_ROOT"},
		},
		{
			name:       "superseded rename, site name",
			environ:    append(baseEnviron(), "DUBPLATE_SERVE_SITE_NAME=x"),
			wantErr:    true,
			errContain: []string{"DUBPLATE_SITE_NAME"},
		},
		{
			name:       "unknown key",
			environ:    append(baseEnviron(), "DUBPLATE_FROBNICATE=1"),
			wantErr:    true,
			errContain: []string{"DUBPLATE_FROBNICATE", "unknown"},
		},
		{
			name:    "non-namespace noise ignored",
			environ: append(baseEnviron(), "PATH=/usr/bin", "HOME=/home/geoff"),
			wantErr: false,
		},
		{
			name: "empty value treated as missing",
			environ: append(dropKey(baseEnviron(), "DUBPLATE_STATE_DIR"),
				"DUBPLATE_STATE_DIR="),
			wantErr:    true,
			errContain: []string{"DUBPLATE_STATE_DIR"},
		},
		{
			name: "duplicate key, last wins",
			environ: append(dropKey(baseEnviron(), "DUBPLATE_STATE_DIR"),
				"DUBPLATE_STATE_DIR=/first", "DUBPLATE_STATE_DIR=/second"),
			wantErr: false,
			check: func(t *testing.T, cfg *Config) {
				if cfg.StateDir != "/second" {
					t.Errorf("StateDir = %q, want /second (last wins)", cfg.StateDir)
				}
			},
		},
		{
			name: "equals sign in value",
			environ: append(dropKey(baseEnviron(), "DUBPLATE_SITE_NAME"),
				"DUBPLATE_SITE_NAME=A=B"),
			wantErr: false,
			check: func(t *testing.T, cfg *Config) {
				if cfg.SiteName != "A=B" {
					t.Errorf("SiteName = %q, want A=B", cfg.SiteName)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(tt.environ, NewRegistry())

			if tt.wantErr {
				if err == nil {
					t.Fatalf("Load() error = nil, want error containing %v", tt.errContain)
				}
				for _, sub := range tt.errContain {
					if !strings.Contains(err.Error(), sub) {
						t.Errorf("Load() error = %q, want it to contain %q", err.Error(), sub)
					}
				}
				return
			}

			if err != nil {
				t.Fatalf("Load() error = %v, want nil", err)
			}
			if tt.check != nil {
				tt.check(t, cfg)
			}
		})
	}
}

// dropKey returns a copy of environ with any entry named name removed,
// so a test case can replace an owned key's value without producing a
// duplicate.
func dropKey(environ []string, name string) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		n, _, _ := strings.Cut(kv, "=")
		if n == name {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// classificationRegistry returns a registry carrying one fixture
// declaration in every family the wall classifies a DUBPLATE_* name
// against. Every name is this test's own; no production key appears.
func classificationRegistry() *Registry {
	reg := NewRegistry()
	reg.AddWallRow(KeyDecl{Key: "DUBPLATE_CLASSIFY_OWNED", Description: testDescription, Sensitivity: NotSensitive})
	reg.addReservedClass(ReservedClass{
		Name: "classification fixture",
		Keys: []string{"DUBPLATE_CLASSIFY_RESERVED"},
	})
	reg.AddSuperseded("DUBPLATE_CLASSIFY_SUPERSEDED", "renamed to DUBPLATE_CLASSIFY_OWNED")
	reg.AddIntegrationClass(IntegrationClass{
		Name:     "classification integration",
		Flag:     testKey("DUBPLATE_CLASSIFY_ENABLED", NotSensitive),
		Required: []KeyDecl{testKey("DUBPLATE_CLASSIFY_REQUIRED", NotSensitive)},
	})
	reg.AddThreshold(Threshold{
		Key:         "DUBPLATE_CLASSIFY_THRESHOLD",
		Kind:        KindInt,
		Default:     "1",
		Form:        "an integer",
		Description: testDescription,
		Sensitivity: NotSensitive,
	})
	reg.AddIdentitySource(IdentitySource{
		Name:     "classification source",
		Selector: "DUBPLATE_CLASSIFY_SELECTOR",
		Required: []KeyDecl{testKey("DUBPLATE_CLASSIFY_SOURCE_KEY", NotSensitive)},
	})
	reg.AddSetting(Setting{
		Key:         "DUBPLATE_CLASSIFY_SETTING",
		Kind:        KindInt,
		Default:     "14",
		Form:        "an integer",
		Apply:       ApplyNextOperation,
		Floor:       "3",
		Ceiling:     "1000",
		Description: testDescription,
		Sensitivity: NotSensitive,
	})
	return reg
}

// classificationEnviron satisfies every row classificationRegistry
// requires: the base wall, its own owned-now row, and the selector
// with the declared source's required key. Load requires every
// owned-now row a registry carries and the selector of any declared
// source, so a test that wants Load to succeed against this registry
// has to satisfy both.
func classificationEnviron() []string {
	return append(baseEnviron(),
		"DUBPLATE_CLASSIFY_OWNED=/srv/classify",
		"DUBPLATE_CLASSIFY_SELECTOR=classification source",
		"DUBPLATE_CLASSIFY_SOURCE_KEY=classify-value",
	)
}

// TestClassificationFamilies proves familyOf, which rejectNamespace
// switches on, answers each family's names with that family, the
// identity selector included, and answers a name declared nowhere as
// not found.
//
// This package tests the mechanics alone. Only the composed production
// registry in cmd/dubplate-server sees every package's declarations, so
// classifying a real environment template is tested there.
func TestClassificationFamilies(t *testing.T) {
	const (
		owned       = "owned wall"
		reserved    = "reserved classes"
		superseded  = "superseded names"
		integration = "integration classes"
		threshold   = "thresholds"
		setting     = "settings"
		source      = "identity sources"
		unknown     = ""
	)

	tests := []struct {
		name string
		key  string
		want string
	}{
		{name: "owned-now row", key: "DUBPLATE_CLASSIFY_OWNED", want: owned},
		{name: "reserved class key", key: "DUBPLATE_CLASSIFY_RESERVED", want: reserved},
		{name: "superseded name", key: "DUBPLATE_CLASSIFY_SUPERSEDED", want: superseded},
		{name: "integration flag", key: "DUBPLATE_CLASSIFY_ENABLED", want: integration},
		{name: "integration required key", key: "DUBPLATE_CLASSIFY_REQUIRED", want: integration},
		{name: "registered threshold", key: "DUBPLATE_CLASSIFY_THRESHOLD", want: threshold},
		{name: "store-homed setting", key: "DUBPLATE_CLASSIFY_SETTING", want: setting},
		{name: "identity source selector", key: "DUBPLATE_CLASSIFY_SELECTOR", want: source},
		{name: "identity source required key", key: "DUBPLATE_CLASSIFY_SOURCE_KEY", want: source},
		{name: "declared nowhere", key: "DUBPLATE_CLASSIFY_ABSENT", want: unknown},
	}

	reg := classificationRegistry()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := reg.familyOf(tt.key)
			if got != tt.want || ok != (tt.want != unknown) {
				t.Errorf("familyOf(%s) = %q, %t; want %q, %t", tt.key, got, ok, tt.want, tt.want != unknown)
			}
		})
	}
}

// TestLoad_RegisteredThresholdIsNotUnknown proves the fifth
// classification branch: a threshold another package declares is a
// declared name, so setting it loads cleanly rather than erroring
// as an unknown key. Without the branch a binary would refuse the very
// tunable it registered. The negative half is the same registry with
// the threshold's name changed by one character.
func TestLoad_RegisteredThresholdIsNotUnknown(t *testing.T) {
	reg := classificationRegistry()

	if _, err := Load(append(classificationEnviron(), "DUBPLATE_CLASSIFY_THRESHOLD=7"), reg); err != nil {
		t.Errorf("Load() error = %v, want nil for a registered threshold", err)
	}

	_, err := Load(append(classificationEnviron(), "DUBPLATE_CLASSIFY_THRESHOLDX=7"), reg)
	if err == nil {
		t.Fatal("Load() error = nil for an undeclared key, want an unknown-key error")
	}
	if !strings.Contains(err.Error(), "unknown configuration key") {
		t.Errorf("Load() error = %v, want it to name the key as unknown", err)
	}
}

// TestLoad_StoreHomedSettingIsDeclaredNeverParsed proves Load's
// classification of a store-homed key: whatever its env value, Load
// accepts it as declared and does not parse it, because the value is
// only a seed and the seed evaluation is where it is parsed and
// bounded. The last row is the negative half: the same registry with
// the setting's name changed by one character.
func TestLoad_StoreHomedSettingIsDeclaredNeverParsed(t *testing.T) {
	tests := []struct {
		name    string
		entry   string // appended to classificationEnviron; empty adds nothing
		wantErr string // empty: Load succeeds
	}{
		{name: "unset", entry: ""},
		{name: "set but empty", entry: "DUBPLATE_CLASSIFY_SETTING="},
		{name: "set, parsing, in bounds", entry: "DUBPLATE_CLASSIFY_SETTING=14"},
		{name: "set, parsing, below the floor", entry: "DUBPLATE_CLASSIFY_SETTING=1"},
		{name: "set, not parsing", entry: "DUBPLATE_CLASSIFY_SETTING=fourteen"},
		{name: "an undeclared near-miss", entry: "DUBPLATE_CLASSIFY_SETTINGX=14", wantErr: "DUBPLATE_CLASSIFY_SETTINGX: unknown configuration key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			environ := classificationEnviron()
			if tt.entry != "" {
				environ = append(environ, tt.entry)
			}
			_, err := Load(environ, classificationRegistry())
			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("Load() error = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Load() error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// fixtureIntegrationClass is a fixture integration class this test
// declares for itself. It drives Load's generic required-when-enabled
// resolution.
var fixtureIntegrationClass = IntegrationClass{
	Name: "fixture",
	Flag: testKey("DUBPLATE_FIXTURE_ENABLED", NotSensitive),
	Required: []KeyDecl{
		testKey("DUBPLATE_FIXTURE_REQUIRED_A", NotSensitive),
		testKey("DUBPLATE_FIXTURE_REQUIRED_B", NotSensitive),
	},
}

// fixtureNoRequiredClass is an integration declaring no Required key
// at all. Its enabled state must be reachable independently of whether
// Load resolved any key.
var fixtureNoRequiredClass = IntegrationClass{
	Name: "fixture-no-required",
	Flag: testKey("DUBPLATE_FIXTURE_NO_REQUIRED_ENABLED", NotSensitive),
}

// fixtureRegistry returns a registry seeded with this package's own
// declarations plus the two fixture integration classes above.
func fixtureRegistry() *Registry {
	reg := NewRegistry()
	reg.AddIntegrationClass(fixtureIntegrationClass)
	reg.AddIntegrationClass(fixtureNoRequiredClass)
	return reg
}

// TestLoadIntegrationRequiredWhenEnabled proves Load's generic
// required-when-enabled resolution, reachable by class name: a
// required key set with the flag unset is a load error naming the
// flag, every required key is reported at once when the flag is set
// and resolves, and an optional key is accepted and never required.
func TestLoadIntegrationRequiredWhenEnabled(t *testing.T) {
	requiredKeys := []string{
		"DUBPLATE_FIXTURE_REQUIRED_A=a-value",
		"DUBPLATE_FIXTURE_REQUIRED_B=b-value",
	}

	tests := []struct {
		name        string
		extra       []string
		wantErr     []string // substrings every one of which must appear
		wantEnabled bool
	}{
		{
			name:  "flag unset, no fixture keys: loads, not enabled",
			extra: nil,
		},
		{
			name:    "a required key set with the flag unset names the flag",
			extra:   []string{"DUBPLATE_FIXTURE_REQUIRED_A=a-value"},
			wantErr: []string{"DUBPLATE_FIXTURE_REQUIRED_A", "DUBPLATE_FIXTURE_ENABLED"},
		},
		{
			name:    "flag set with no required keys reports every missing row at once",
			extra:   []string{"DUBPLATE_FIXTURE_ENABLED=true"},
			wantErr: []string{"DUBPLATE_FIXTURE_REQUIRED_A", "DUBPLATE_FIXTURE_REQUIRED_B"},
		},
		{
			name:        "flag set with every required key resolves, reachable by class name",
			extra:       append([]string{"DUBPLATE_FIXTURE_ENABLED=true"}, requiredKeys...),
			wantEnabled: true,
		},
		{
			name:    "an unparseable flag produces exactly one error",
			extra:   []string{"DUBPLATE_FIXTURE_ENABLED=maybe"},
			wantErr: []string{"DUBPLATE_FIXTURE_ENABLED"},
		},
		{
			name:  "an explicit false loads clean, not enabled",
			extra: []string{"DUBPLATE_FIXTURE_ENABLED=false"},
		},
		{
			name:    "an explicit false with a required key still names the flag",
			extra:   []string{"DUBPLATE_FIXTURE_ENABLED=false", "DUBPLATE_FIXTURE_REQUIRED_A=a-value"},
			wantErr: []string{"DUBPLATE_FIXTURE_REQUIRED_A", "DUBPLATE_FIXTURE_ENABLED"},
		},
	}

	reg := fixtureRegistry()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(append(slices.Clone(baseEnviron()), tt.extra...), reg)
			if len(tt.wantErr) == 0 {
				if err != nil {
					t.Fatalf("Load: %v", err)
				}
				if got := cfg.IntegrationEnabled(fixtureIntegrationClass.Name); got != tt.wantEnabled {
					t.Fatalf("IntegrationEnabled = %v, want %v", got, tt.wantEnabled)
				}
				if tt.wantEnabled && cfg.IntegrationValue(fixtureIntegrationClass.Name, "DUBPLATE_FIXTURE_REQUIRED_A") != "a-value" {
					t.Errorf("IntegrationValue = %q, want %q", cfg.IntegrationValue(fixtureIntegrationClass.Name, "DUBPLATE_FIXTURE_REQUIRED_A"), "a-value")
				}
				return
			}
			if err == nil {
				t.Fatal("Load returned nil; want an error")
			}
			for _, want := range tt.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error does not name %s: %v", want, err)
				}
			}
			if tt.name == "an unparseable flag produces exactly one error" {
				if n := strings.Count(err.Error(), "DUBPLATE_FIXTURE_ENABLED"); n != 1 {
					t.Errorf("error names DUBPLATE_FIXTURE_ENABLED %d times, want exactly 1: %v", n, err)
				}
			}
		})
	}
}

// TestLoadIntegrationEnabledIndependentOfResolvedKeys proves a class
// with an empty Required set still reports enabled when its flag is
// set, and reports not enabled when its flag is unset. A class with no
// required key must still be told apart from a disabled one.
func TestLoadIntegrationEnabledIndependentOfResolvedKeys(t *testing.T) {
	tests := []struct {
		name        string
		extra       []string
		wantEnabled bool
	}{
		{
			name: "flag unset: not enabled",
		},
		{
			name:        "flag set on an empty-Required class still reports enabled",
			extra:       []string{"DUBPLATE_FIXTURE_NO_REQUIRED_ENABLED=true"},
			wantEnabled: true,
		},
	}

	reg := fixtureRegistry()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(append(slices.Clone(baseEnviron()), tt.extra...), reg)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got := cfg.IntegrationEnabled(fixtureNoRequiredClass.Name); got != tt.wantEnabled {
				t.Errorf("IntegrationEnabled = %v, want %v", got, tt.wantEnabled)
			}
		})
	}
}

// The fixture identity source below is this package's own: every name
// is a DUBPLATE_TEST_SCRATCH_* scratch name, on
// TestDoctorCmd_LineCountFollowsRegistry's precedent, so the config
// core's own tests carry no production key.
const (
	scratchSelector   = "DUBPLATE_TEST_SCRATCH_SOURCE"
	scratchRequiredA  = "DUBPLATE_TEST_SCRATCH_A_REQUIRED"
	scratchOptionalA  = "DUBPLATE_TEST_SCRATCH_A_OPTIONAL"
	scratchRequiredB  = "DUBPLATE_TEST_SCRATCH_B_REQUIRED"
	scratchSourceA    = "scratch-a"
	scratchSourceB    = "scratch-b"
	scratchRefuseWord = "refuse"
)

// scratchWindow is a threshold the fixture hook reads back out of the
// environment snapshot. It stands in for a production source that
// checks a threshold against its own keys: a threshold resolves at its point of use and Load never reads one, so a hook
// handed the resolved source values alone could not see it.
var scratchWindow = Threshold{
	Key:         "DUBPLATE_TEST_SCRATCH_WINDOW",
	Kind:        KindDuration,
	Default:     "1h",
	Form:        "a duration",
	Description: testDescription,
	Sensitivity: NotSensitive,
}

// scratchValidate is the fixture source's validation hook: it refuses
// one literal value of its required key, and it refuses a window
// shorter than an hour, which it can only learn from the environment
// snapshot.
func scratchValidate(values map[string]string, environ []string) error {
	var errs []error
	if values[scratchRequiredA] == scratchRefuseWord {
		errs = append(errs, fmt.Errorf("%s: value refused by the source", scratchRequiredA))
	}
	window, err := scratchWindow.Duration(environ)
	if err != nil {
		errs = append(errs, err)
	} else if window < time.Hour {
		errs = append(errs, fmt.Errorf("%s: below the one-hour floor", scratchWindow.Key))
	}
	return errors.Join(errs...)
}

// scratchSourceRegistry returns a registry declaring two fixture
// identity sources on one selector, plus the threshold the first
// source's hook reads.
func scratchSourceRegistry() *Registry {
	reg := NewRegistry()
	reg.AddThreshold(scratchWindow)
	reg.AddIdentitySource(IdentitySource{
		Name:     scratchSourceA,
		Selector: scratchSelector,
		Required: []KeyDecl{testKey(scratchRequiredA, NotSensitive)},
		Optional: []KeyDecl{testKey(scratchOptionalA, NotSensitive)},
		Validate: scratchValidate,
	})
	reg.AddIdentitySource(IdentitySource{
		Name:     scratchSourceB,
		Selector: scratchSelector,
		Required: []KeyDecl{testKey(scratchRequiredB, NotSensitive)},
	})
	return reg
}

// TestLoad_RequiresEveryRegisteredOwnedNowRow proves a wall row another
// package registers is required by the registration itself. The rows
// here are this test's own, beside the four NewRegistry seeds.
func TestLoad_RequiresEveryRegisteredOwnedNowRow(t *testing.T) {
	const scratchOwned = "DUBPLATE_TEST_SCRATCH_OWNED"

	registry := func() *Registry {
		reg := NewRegistry()
		reg.AddWallRow(KeyDecl{Key: scratchOwned, Description: testDescription, Sensitivity: NotSensitive})
		return reg
	}

	tests := []struct {
		name     string
		extra    []string
		wantErr  []string
		wantOnce string
	}{
		{
			name:     "a registered owned-now row unset is required, named once",
			wantErr:  []string{scratchOwned, "required setting unset"},
			wantOnce: scratchOwned,
		},
		{
			name:  "a registered owned-now row set loads clean",
			extra: []string{scratchOwned + "=/srv/scratch"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(append(slices.Clone(baseEnviron()), tt.extra...), registry())

			if len(tt.wantErr) == 0 {
				if err != nil {
					t.Fatalf("Load() error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Load() error = nil, want one naming %v", tt.wantErr)
			}
			for _, want := range tt.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Load() error = %q, want it to contain %q", err.Error(), want)
				}
			}
			if n := strings.Count(err.Error(), tt.wantOnce); n != 1 {
				t.Errorf("Load() error names %s %d times, want exactly 1: %v", tt.wantOnce, n, err)
			}
		})
	}
}

// TestConfig_WallValue proves Load keeps every owned row's value
// under its name, a row another package registered included, which no named
// Config field holds. Fixture: a registry carrying one scratch row, set
// to a value that differs from every base row.
func TestConfig_WallValue(t *testing.T) {
	const scratchOwned = "DUBPLATE_TEST_SCRATCH_OWNED"
	reg := NewRegistry()
	reg.AddWallRow(KeyDecl{Key: scratchOwned, Description: testDescription, Sensitivity: NotSensitive})

	cfg, err := Load(append(baseEnviron(), scratchOwned+"=/srv/scratch"), reg)
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	tests := []struct {
		name string
		row  string
		want string
	}{
		{name: "a rung-registered row", row: scratchOwned, want: "/srv/scratch"},
		{name: "a rung 1 row", row: "DUBPLATE_LIBRARY_ROOT", want: "/srv/music/library"},
		{name: "a name the registry does not own", row: "DUBPLATE_NOT_A_ROW", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cfg.WallValue(tt.row); got != tt.want {
				t.Errorf("WallValue(%q) = %q, want %q", tt.row, got, tt.want)
			}
		})
	}
}

// TestLoad_IdentitySource proves the per-source declaration family
// end to end against fixture sources: the selector is unrequired with
// none declared and required with one, a value naming no declared
// source is refused by name, the selected source's required keys are
// required and its optional keys are read, an unselected source's keys
// are declared rather than unknown, and the validation hook's errors
// join the rest.
func TestLoad_IdentitySource(t *testing.T) {
	selected := []string{scratchSelector + "=" + scratchSourceA, scratchRequiredA + "=a-value"}

	tests := []struct {
		name       string
		registry   func() *Registry
		drop       string // one base row to unset, for a row proving the hook's errors join
		extra      []string
		wantErr    []string
		wantNotErr []string
		check      func(t *testing.T, cfg *Config)
	}{
		{
			name:     "no source declared: the selector is not required",
			registry: NewRegistry,
			check: func(t *testing.T, cfg *Config) {
				if cfg.IdentitySource != "" {
					t.Errorf("IdentitySource = %q, want empty with no source declared", cfg.IdentitySource)
				}
			},
		},
		{
			name:     "one source declared: the selector is required",
			registry: scratchSourceRegistry,
			wantErr:  []string{scratchSelector, "required setting unset"},
		},
		{
			name:     "a selector naming no declared source lists the declared names",
			registry: scratchSourceRegistry,
			extra:    []string{scratchSelector + "=nope"},
			wantErr:  []string{`unknown identity source "nope"`, "scratch-a, scratch-b"},
		},
		{
			name:     "the selected source's required key is required",
			registry: scratchSourceRegistry,
			extra:    []string{scratchSelector + "=" + scratchSourceA},
			wantErr:  []string{scratchRequiredA, "required setting unset"},
		},
		{
			name:     "an optional key unset loads clean",
			registry: scratchSourceRegistry,
			extra:    selected,
			check: func(t *testing.T, cfg *Config) {
				if cfg.IdentitySource != scratchSourceA {
					t.Errorf("IdentitySource = %q, want %q", cfg.IdentitySource, scratchSourceA)
				}
				if got := cfg.IdentitySourceValue(scratchRequiredA); got != "a-value" {
					t.Errorf("IdentitySourceValue(%s) = %q, want %q", scratchRequiredA, got, "a-value")
				}
				if got := cfg.IdentitySourceValue(scratchOptionalA); got != "" {
					t.Errorf("IdentitySourceValue(%s) = %q, want empty when unset", scratchOptionalA, got)
				}
			},
		},
		{
			name:     "an optional key set is readable from Config",
			registry: scratchSourceRegistry,
			extra:    append(slices.Clone(selected), scratchOptionalA+"=opt-value"),
			check: func(t *testing.T, cfg *Config) {
				if got := cfg.IdentitySourceValue(scratchOptionalA); got != "opt-value" {
					t.Errorf("IdentitySourceValue(%s) = %q, want %q", scratchOptionalA, got, "opt-value")
				}
			},
		},
		{
			name:     "an unselected source's key is declared, never required and never unknown",
			registry: scratchSourceRegistry,
			extra:    append(slices.Clone(selected), scratchRequiredB+"=b-value"),
			check: func(t *testing.T, cfg *Config) {
				if got := cfg.IdentitySourceValue(scratchRequiredB); got != "" {
					t.Errorf("IdentitySourceValue(%s) = %q, want empty: the source is not selected", scratchRequiredB, got)
				}
			},
		},
		{
			name:       "a source key set with the selector unset is declared, not unknown",
			registry:   scratchSourceRegistry,
			extra:      []string{scratchRequiredA + "=a-value"},
			wantErr:    []string{scratchSelector},
			wantNotErr: []string{"unknown configuration key"},
		},
		{
			name:     "the hook refuses a resolved value, joined with every other failure",
			registry: scratchSourceRegistry,
			drop:     "DUBPLATE_SITE_NAME",
			extra:    []string{scratchSelector + "=" + scratchSourceA, scratchRequiredA + "=" + scratchRefuseWord},
			wantErr:  []string{"value refused by the source", "DUBPLATE_SITE_NAME"},
		},
		{
			name:     "the hook refuses a registered threshold's value it reads from the snapshot",
			registry: scratchSourceRegistry,
			drop:     "DUBPLATE_SITE_NAME",
			extra: []string{scratchSelector + "=" + scratchSourceA, scratchRequiredA + "=a-value",
				scratchWindow.Key + "=1m"},
			wantErr: []string{scratchWindow.Key + ": below the one-hour floor", "DUBPLATE_SITE_NAME"},
		},
		{
			name:     "an unselected source's hook never runs",
			registry: scratchSourceRegistry,
			extra: []string{scratchSelector + "=" + scratchSourceB, scratchRequiredB + "=b-value",
				scratchWindow.Key + "=1m"},
			check: func(t *testing.T, cfg *Config) {
				if cfg.IdentitySource != scratchSourceB {
					t.Errorf("IdentitySource = %q, want %q", cfg.IdentitySource, scratchSourceB)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := baseEnviron()
			if tt.drop != "" {
				base = dropKey(base, tt.drop)
			}
			cfg, err := Load(append(base, tt.extra...), tt.registry())

			if len(tt.wantErr) == 0 {
				if err != nil {
					t.Fatalf("Load() error = %v, want nil", err)
				}
				if tt.check != nil {
					tt.check(t, cfg)
				}
				return
			}
			if err == nil {
				t.Fatalf("Load() error = nil, want one naming %v", tt.wantErr)
			}
			for _, want := range tt.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Load() error = %q, want it to contain %q", err.Error(), want)
				}
			}
			for _, unwanted := range tt.wantNotErr {
				if strings.Contains(err.Error(), unwanted) {
					t.Errorf("Load() error = %q, want it not to contain %q", err.Error(), unwanted)
				}
			}
		})
	}
}

// TestLoad_SiteNameGrammar covers DUBPLATE_SITE_NAME's grammar: the
// value enters every served document and the page title, so it must be
// valid UTF-8 with no control character, no bidirectional override or
// isolate, and at most siteNameMaxBytes bytes. A refusal names the key
// and never echoes the value.
func TestLoad_SiteNameGrammar(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr string
	}{
		{name: "plain", value: "The Hendersons"},
		{name: "non-ASCII letters", value: "Café Ñandú 音楽"},
		{name: "exactly the byte limit", value: strings.Repeat("a", siteNameMaxBytes)},
		{name: "one byte over", value: strings.Repeat("a", siteNameMaxBytes+1), wantErr: "over 100 bytes"},
		{name: "invalid UTF-8", value: "Group \xff", wantErr: "not valid UTF-8"},
		{name: "a C0 control", value: "Group\x07", wantErr: "a control character"},
		{name: "a tab", value: "Group\tName", wantErr: "a control character"},
		{name: "DEL", value: "Group\x7f", wantErr: "a control character"},
		{name: "a C1 control", value: "Group\u0085", wantErr: "a control character"},
		{name: "a right-to-left override", value: "Group\u202e", wantErr: "a bidirectional override"},
		{name: "a first-strong isolate", value: "Group\u2068", wantErr: "a bidirectional override"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			environ := append(dropKey(baseEnviron(), "DUBPLATE_SITE_NAME"), "DUBPLATE_SITE_NAME="+tt.value)
			cfg, err := Load(environ, NewRegistry())
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Load: %v", err)
				}
				if cfg.SiteName != tt.value {
					t.Errorf("SiteName = %q, want %q", cfg.SiteName, tt.value)
				}
				return
			}
			if err == nil {
				t.Fatalf("Load: got nil error, want one containing %q", tt.wantErr)
			}
			msg := err.Error()
			if !strings.Contains(msg, "DUBPLATE_SITE_NAME") || !strings.Contains(msg, tt.wantErr) {
				t.Errorf("Load error = %q, want it to name DUBPLATE_SITE_NAME and contain %q", msg, tt.wantErr)
			}
			if strings.Contains(msg, tt.value) {
				t.Errorf("Load error = %q echoes the refused value", msg)
			}
		})
	}
}

// TestLoad_UnparseableFlagIsNotSetWithout proves a class key set beside
// a flag that is present but unparseable is not reported as set without
// the flag: the flag is set, and its own invalid-value error is the one
// report the operator needs.
func TestLoad_UnparseableFlagIsNotSetWithout(t *testing.T) {
	environ := append(slices.Clone(baseEnviron()),
		"DUBPLATE_FIXTURE_ENABLED=maybe",
		"DUBPLATE_FIXTURE_REQUIRED_A=a-value",
	)
	_, err := Load(environ, fixtureRegistry())
	if err == nil {
		t.Fatal("Load returned nil; want the flag's invalid-value error")
	}
	const want = `DUBPLATE_FIXTURE_ENABLED: invalid value "maybe", want a boolean`
	if err.Error() != want {
		t.Errorf("Load error = %q, want exactly %q", err, want)
	}
}

// TestLoad_RefusalOrderIsSorted proves the namespace errors in Load's
// joined refusal are listed in sorted key order on every run, whatever
// order the environment and Go's map iteration present them in. Twenty
// runs over five keys would all agree by chance with probability far
// below one in a million under randomized map order.
func TestLoad_RefusalOrderIsSorted(t *testing.T) {
	environ := append(slices.Clone(baseEnviron()),
		"DUBPLATE_ZULU=1",
		"DUBPLATE_FIXTURE_REQUIRED_B=b",
		"DUBPLATE_ALPHA=1",
		"DUBPLATE_MIKE=1",
		"DUBPLATE_BRAVO=1",
	)
	const want = "DUBPLATE_ALPHA: unknown configuration key\n" +
		"DUBPLATE_BRAVO: unknown configuration key\n" +
		"DUBPLATE_FIXTURE_REQUIRED_B: set without DUBPLATE_FIXTURE_ENABLED, the fixture integration's enable flag\n" +
		"DUBPLATE_MIKE: unknown configuration key\n" +
		"DUBPLATE_ZULU: unknown configuration key"
	reg := fixtureRegistry()
	for run := range 20 {
		_, err := Load(environ, reg)
		if err == nil {
			t.Fatalf("run %d: Load returned nil; want the joined refusal", run)
		}
		if err.Error() != want {
			t.Fatalf("run %d: Load error =\n%s\nwant\n%s", run, err, want)
		}
	}
}

func TestLookup(t *testing.T) {
	tests := []struct {
		name      string
		environ   []string
		wantValue string
		wantSet   bool
	}{
		{"set once", []string{"DUBPLATE_X=one"}, "one", true},
		{"a later entry wins", []string{"DUBPLATE_X=one", "OTHER=y", "DUBPLATE_X=two"}, "two", true},
		{"an empty value is unset", []string{"DUBPLATE_X="}, "", false},
		{"a later empty entry unsets an earlier value", []string{"DUBPLATE_X=one", "DUBPLATE_X="}, "", false},
		{"a value keeps its own equals sign", []string{"DUBPLATE_X=a=b"}, "a=b", true},
		{"absent", []string{"DUBPLATE_XY=one", "OTHER=y"}, "", false},
		{"an entry with no equals sign is skipped", []string{"DUBPLATE_X"}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, set := Lookup(tt.environ, "DUBPLATE_X")
			if got != tt.wantValue || set != tt.wantSet {
				t.Errorf("Lookup() = (%q, %t), want (%q, %t)", got, set, tt.wantValue, tt.wantSet)
			}
		})
	}
}

func TestKeyError(t *testing.T) {
	missing := &KeyError{Key: "DUBPLATE_X", Reason: "required setting unset", Err: ErrMissing}
	if got, want := missing.Error(), "DUBPLATE_X: required setting unset"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if !errors.Is(missing, ErrMissing) {
		t.Error("errors.Is(missing, ErrMissing) = false, want true")
	}

	invalid := &KeyError{Key: "DUBPLATE_Y", Reason: "carries a colon: here"}
	if got, want := invalid.Error(), "DUBPLATE_Y: carries a colon: here"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if errors.Is(invalid, ErrMissing) {
		t.Error("errors.Is(invalid, ErrMissing) = true, want false")
	}

	wrapped := errors.Join(errors.New("other"), fmt.Errorf("context: %w", invalid))
	got, ok := errors.AsType[*KeyError](wrapped)
	if !ok {
		t.Fatal("errors.AsType[*KeyError]() ok = false, want true")
	}
	if got.Key != "DUBPLATE_Y" || got.Reason != "carries a colon: here" {
		t.Errorf("AsType = {Key: %q, Reason: %q}, want {Key: %q, Reason: %q}", got.Key, got.Reason, "DUBPLATE_Y", "carries a colon: here")
	}
}

// TestLoad_LeavesAreKeyErrors proves Load's refusals carry their key
// and reason as fields, so a reader such as doctor never parses the
// rendered text.
func TestLoad_LeavesAreKeyErrors(t *testing.T) {
	environ := []string{
		"DUBPLATE_STATE_DIR=/var/lib/dubplate",
		"DUBPLATE_SITE_NAME=Test Family",
		"DUBPLATE_ADMIN_EMAIL=not an address",
		"DUBPLATE_NOPE=1",
	}
	_, err := Load(environ, NewRegistry())
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		t.Fatalf("Load() error = %v, want a joined refusal", err)
	}
	want := map[string]string{
		"DUBPLATE_LIBRARY_ROOT": "required setting unset",
		"DUBPLATE_ADMIN_EMAIL":  `invalid email address "not an address"`,
		"DUBPLATE_NOPE":         "unknown configuration key",
	}
	got := make(map[string]string)
	for _, leaf := range joined.Unwrap() {
		keyed, ok := errors.AsType[*KeyError](leaf)
		if !ok {
			t.Errorf("leaf %q is not a *KeyError", leaf)
			continue
		}
		got[keyed.Key] = keyed.Reason
	}
	if !maps.Equal(got, want) {
		t.Errorf("Load() keyed leaves = %v, want %v", got, want)
	}
}

func TestThreshold_Int_ErrorIsKeyError(t *testing.T) {
	th := Threshold{Key: "DUBPLATE_TEST_N", Kind: KindInt, Default: "3", Form: "an integer"}
	_, err := th.Int([]string{"DUBPLATE_TEST_N=x"})
	keyed, ok := errors.AsType[*KeyError](err)
	if !ok {
		t.Fatalf("Int() error = %v, want a *KeyError", err)
	}
	if keyed.Key != "DUBPLATE_TEST_N" || keyed.Reason != `invalid value "x", want an integer` {
		t.Errorf("Int() error = {Key: %q, Reason: %q}, want {Key: %q, Reason: %q}",
			keyed.Key, keyed.Reason, "DUBPLATE_TEST_N", `invalid value "x", want an integer`)
	}
}

// TestLoad_AdminAddress pins what Load makes of DUBPLATE_ADMIN_EMAIL.
// The roster keys members by the login-address normal form, so an
// admin address the roster would refuse must be refused here as well:
// a zero-width space or an over-long address once loaded cleanly and
// named an admin no one could sign in as.
func TestLoad_AdminAddress(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
		ok    bool
	}{
		{name: "plain", value: "admin@example.org", want: "admin@example.org", ok: true},
		{name: "case folded", value: "Admin@Example.ORG", want: "admin@example.org", ok: true},
		{name: "display name dropped", value: "Geoff <Geoff@X.org>", want: "geoff@x.org", ok: true},
		{name: "quoted display name", value: `"Q, R" <Q@x.org>`, want: "q@x.org", ok: true},
		{name: "surrounding space", value: " spaced@x.org ", want: "spaced@x.org", ok: true},
		{name: "no at sign", value: "not an address"},
		{name: "two addresses", value: "a@b.org, c@d.org"},
		{name: "zero-width space", value: "ad\u200bmin@example.org"},
		{name: "longer than 254 bytes", value: strings.Repeat("a", 64) + "@" + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 63) + ".org"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			environ := append(slices.DeleteFunc(baseEnviron(), func(e string) bool {
				return strings.HasPrefix(e, "DUBPLATE_ADMIN_EMAIL=")
			}), "DUBPLATE_ADMIN_EMAIL="+tt.value)
			cfg, err := Load(environ, NewRegistry())
			if tt.ok {
				if err != nil || cfg.adminAddress != tt.want {
					t.Errorf("Load AdminAddress = %q, %v, want %q", cfg.adminAddress, err, tt.want)
				}
				return
			}
			var keyed *KeyError
			if !errors.As(err, &keyed) || keyed.Key != "DUBPLATE_ADMIN_EMAIL" {
				t.Fatalf("Load(%q) error = %v, want a KeyError on DUBPLATE_ADMIN_EMAIL", tt.value, err)
			}
			if keyed.Err == nil || !strings.Contains(keyed.Err.Error(), "invalid address") {
				t.Errorf("Load(%q) KeyError.Err = %v, want the normalizer's invalid address", tt.value, keyed.Err)
			}
		})
	}
}

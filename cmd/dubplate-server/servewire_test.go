package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/ops/jobs"
	"github.com/glw907/dubplate/internal/serve"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/unidecode"
)

// TestServeWiresTheProbe: serve builds one client paced at one request a
// second under the project's User-Agent, quiet tunables, and the
// installed table's transliterator; with no table, serve still builds,
// and every probe is told why it cannot run.
//
// Mutation: newProbeWiring leaves Quiet false.
func TestServeWiresTheProbe(t *testing.T) {
	installed := t.TempDir()
	wheel, err := unidecode.WheelCachePath()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := unidecode.Install(context.Background(), installed, unidecode.InstallOptions{WheelFile: wheel}); err != nil {
		t.Fatalf("install the table: %v", err)
	}

	tests := []struct {
		name     string
		stateDir string
		table    bool
	}{
		{name: "table installed", stateDir: installed, table: true},
		{name: "no table", stateDir: t.TempDir()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, err := newProbeWiring(tt.stateDir)
			if err != nil {
				t.Fatalf("newProbeWiring: %v", err)
			}
			if got, want := w.clientConfig.UserAgent, "dubplate/dev ( https://github.com/glw907/dubplate )"; got != want {
				t.Errorf("User-Agent = %q, want %q", got, want)
			}
			if w.clientConfig.Interval != time.Second || w.clientConfig.Now == nil || w.clientConfig.BaseURL != "" {
				t.Errorf("client config = %+v, want a one-second interval on a clock, at MusicBrainz itself", w.clientConfig)
			}
			if !w.tunables.Quiet {
				t.Error("tunables are not quiet, so no match is ever applied")
			}
			first, second := w.probe(), w.probe()
			if w.client == nil || first.Client != w.client || second.Client != w.client {
				t.Error("the probe does not carry the one client serve built")
			}
			if first.Deadline != 180*time.Second {
				t.Errorf("deadline = %v, want 180s", first.Deadline)
			}

			if !tt.table {
				if w.tunables.Transliterate != nil {
					t.Error("a transliterator with no table")
				}
				if !errors.Is(first.Unavailable, fs.ErrNotExist) ||
					!strings.Contains(first.Unavailable.Error(), "dubplate-server unidecode install") {
					t.Errorf("Unavailable = %v, want the missing table and the install verb", first.Unavailable)
				}
				return
			}
			if first.Unavailable != nil {
				t.Errorf("Unavailable = %v, want nil", first.Unavailable)
			}
			if got, ok := w.tunables.Transliterate('é'); !ok || got != "e" {
				t.Errorf("Transliterate('é') = %q, %v; want \"e\", true", got, ok)
			}
			if err := w.tunables.Validate(); err != nil {
				t.Errorf("the tunables fail Validate: %v", err)
			}
		})
	}
}

// TestServeJoinsTheAuthSweeps: Close returns only after the nonce and
// sign-out sweeps' goroutines have exited. Both are mid-interval when
// Close runs, since their interval is an hour, so a Close that does not
// join one returns with its goroutine still waiting on its ticker. The
// expired sign-out record laid down first is gone by then, which only
// the sweep at start explains.
//
// Mutation: Close neither cancels nor waits for a sweep.
func TestServeJoinsTheAuthSweeps(t *testing.T) {
	environ := rosterAPIEnviron(t)
	cfg, err := config.Load(environ, productionRegistry())
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	listen, err := serve.ParseConfig(environ)
	if err != nil {
		t.Fatalf("serve.ParseConfig: %v", err)
	}
	folder := filepath.Join(cfg.StateDir, "auth", "signout")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatalf("fixture state: %v", err)
	}
	expired := filepath.Join(folder, "expired")
	if err := os.WriteFile(expired, []byte("dubplate-signout-1 1\n"), 0o600); err != nil {
		t.Fatalf("fixture state: %v", err)
	}
	srv, err := newServeShell(t.Context(), environ, productionRegistry(), listen.Prefix, listen.BindAddrs, cfg, discardTestLogger())
	if err != nil {
		t.Fatalf("newServeShell: %v", err)
	}
	sweeps := []struct {
		name string
		done <-chan struct{}
	}{
		{"nonce", srv.nonceSweepDone},
		{"sign-out", srv.signOutSweepDone},
	}
	for _, s := range sweeps {
		select {
		case <-s.done:
			t.Fatalf("the %s sweep exited before Close", s.name)
		default:
		}
	}

	if err := srv.Close(); err != nil {
		t.Fatalf("close the serve build: %v", err)
	}

	for _, s := range sweeps {
		select {
		case <-s.done:
		default:
			t.Errorf("Close returned while the %s sweep still ran", s.name)
		}
	}
	if _, err := os.Stat(expired); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat the expired record = %v, want it swept at start", err)
	}
}

// TestLocalSnapshotKeep is the keep decision's table: one subtest per
// state, over a store.Report built by hand and the real store registry. The first row's fixture
// leaves the keep key unset in the environment, since that is the
// state in which the outcome's post-seed value (the default, 3) and
// the stored row's value (1) differ; a row that set the key would pass
// by reading either.
func TestLocalSnapshotKeep(t *testing.T) {
	reg := config.NewRegistry()
	jobs.Register(reg)
	store.Register(reg)
	key := store.LocalSnapshotKeepSetting.Key
	retention := "DUBPLATE_JOB_RETENTION"

	facts := func(rows ...settings.Row) settings.Facts { return settings.Facts{Rows: rows} }
	row := func(key, value string, source settings.Source) settings.Row {
		return settings.Row{Key: key, Value: value, Source: source, SeedValue: value}
	}
	current := store.Report{State: store.StateCurrent, Facts: &store.Facts{}}
	older := store.Report{State: store.StateOlder, Facts: &store.Facts{}}

	tests := []struct {
		name    string
		report  store.Report
		facts   settings.Facts
		environ []string
		want    int
		wantErr []string
	}{
		{
			name:   "env_seed row of 1, key unset in the environment",
			report: older,
			facts:  facts(row(key, "1", "env_seed")),
			want:   1,
		},
		{
			name:    "in-bounds row, the environment names another in-bounds value",
			report:  older,
			facts:   facts(row(key, "5", "env_seed")),
			environ: []string{key + "=7"},
			want:    5,
		},
		{
			name:    "admin row outside its bounds",
			report:  older,
			facts:   facts(row(key, "500", "admin")),
			wantErr: []string{key, "above the ceiling 100"},
		},
		{
			name:    "env_seed row outside its bounds, the environment re-seeds it in bounds",
			report:  older,
			facts:   facts(row(key, "500", "env_seed")),
			environ: []string{key + "=4"},
			want:    4,
		},
		{
			name:   "env_seed row outside its bounds, the environment no longer sets it",
			report: older,
			facts:  facts(row(key, "500", "env_seed")),
			want:   3,
		},
		{
			name:   "no keep row",
			report: older,
			facts:  facts(row(retention, "48h", "env_seed")),
			want:   3,
		},
		{
			name:   "no facts: absent",
			report: store.Report{State: store.StateAbsent},
			want:   3,
		},
		{
			name:   "no facts: busy",
			report: store.Report{State: store.StateBusy},
			want:   3,
		},
		{
			name:   "no facts: restore in progress",
			report: store.Report{State: store.StateRestoreInProgress},
			want:   3,
		},
		{
			name:   "no facts: refused",
			report: store.Report{State: store.StateRefused},
			want:   3,
		},
		{
			name:   "no settings table",
			report: older,
			facts:  settings.Facts{Absent: true},
			want:   3,
		},
		{
			name:    "older store, another setting's stored row refuses",
			report:  older,
			facts:   facts(row(retention, "1h", "admin")),
			wantErr: []string{retention, "below the floor 24h"},
		},
		{
			name:   "current store, another setting's stored row refuses: the seed decides",
			report: current,
			facts:  facts(row(retention, "1h", "admin")),
			want:   3,
		},
		{
			name:    "older store, the environment's keep value does not parse",
			report:  older,
			facts:   facts(row(retention, "48h", "env_seed")),
			environ: []string{key + "=many"},
			wantErr: []string{key, "invalid value"},
		},
		{
			name:    "current store, the environment's keep value does not parse: the seed decides",
			report:  current,
			facts:   facts(row(retention, "48h", "env_seed")),
			environ: []string{key + "=many"},
			want:    3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := localSnapshotKeep(tt.report, tt.facts, tt.environ, reg)
			if len(tt.wantErr) > 0 {
				if err == nil {
					t.Fatalf("localSnapshotKeep() = %d, nil, want an error naming %q", got, tt.wantErr)
				}
				for _, want := range tt.wantErr {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("error = %q, want it to contain %q", err, want)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("localSnapshotKeep() error = %v, want nil", err)
			}
			if got != tt.want {
				t.Errorf("localSnapshotKeep() = %d, want %d", got, tt.want)
			}
		})
	}
}

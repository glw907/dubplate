//go:build rendered

package main

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// renderedEngineRows is every row each engine must report: the controls'
// looks, and the theme menu's behavior and writes. The header/theme and
// head/theme-color rows share one sign-in, counted on the first.
var renderedEngineRows = []renderedRow{
	{id: "component/interaction/raised/label"},
	{id: "component/interaction/raised/label-night"},
	{id: "component/interaction/flat/label"},
	{id: "component/interaction/flat/label-night"},
	{id: "component/interaction/link/label"},
	{id: "component/interaction/link/label-night"},
	{id: "component/interaction/choice/label"},
	{id: "component/interaction/choice/label-night"},
	{id: "component/interaction/tab/label"},
	{id: "component/interaction/tab/label-night"},
	{id: "component/interaction/select/label"},
	{id: "component/interaction/select/label-night"},
	{id: "component/interaction/field/label"},
	{id: "component/interaction/field/label-night"},
	{id: "component/reduced-motion/resize"},
	{id: "header/theme/light", consumptions: 1},
	{id: "header/theme/dark"},
	{id: "header/theme/device"},
	{id: "head/theme-color/device-after-dark"},
	{id: "site-header/theme-menu", consumptions: 1},
}

// TestRenderedEngines runs renderedEngineRows in Firefox and in WebKit,
// each against its own fixture server. The Makefile's test-engines target
// runs it, never the gate. With DUBPLATE_RENDERED_WS set, a Playwright
// server at that address runs the browsers instead of this machine. The
// fixture serves TLS because WebKit drops Secure cookies over plain http,
// even on loopback.
func TestRenderedEngines(t *testing.T) {
	for _, engine := range []string{"firefox", "webkit"} {
		t.Run(engine, func(t *testing.T) {
			run := startRenderedRun(t, "https", "DUBPLATE_RENDERED_PART=engines")
			checkRateBudget(t, run.environ, renderedEngineRows)
			run.env = append(run.env, "DUBPLATE_RENDERED_ENGINE="+engine)
			missing := slices.Concat(run.env, []string{"PLAYWRIGHT_BROWSERS_PATH=" + t.TempDir()})
			if server := os.Getenv("DUBPLATE_RENDERED_WS"); server != "" {
				run.env = append(run.env, "DUBPLATE_RENDERED_WS="+server)
			}

			stdout, stderr := run.script(t)
			version := engineVersion(stderr)
			if !strings.HasPrefix(version, engine+" ") {
				t.Errorf("the script drove %q, want %s", version, engine)
			}
			reported, _ := parseRows(stdout)
			t.Logf("%s: %d rows reported", version, len(reported))
			judgeRows(t, stdout, renderedEngineRows)

			// An engine that isn't installed must fail the leg, never skip it.
			t.Run("refusal/missing-engine", func(t *testing.T) {
				_, stderr, err := runRenderedScript(t.Context(), run.webDir, missing)
				if exitErr, ok := errors.AsType[*exec.ExitError](err); !ok || exitErr.ExitCode() == 0 {
					t.Fatalf("with no %s installed the script exited %v, want a nonzero exit", engine, err)
				}
				hint := "npx --prefix web playwright install " + engine
				if !strings.Contains(string(stderr), hint) {
					t.Fatalf("with no %s installed the script's stderr does not name %q:\n%s", engine, hint, stderr)
				}
			})
		})
	}
}

// engineVersion returns the engine and version the script's stderr names,
// or the empty string when it names none.
func engineVersion(stderr []byte) string {
	for line := range strings.Lines(string(stderr)) {
		if version, ok := strings.CutPrefix(line, "engine: "); ok {
			return strings.TrimSpace(version)
		}
	}
	return ""
}

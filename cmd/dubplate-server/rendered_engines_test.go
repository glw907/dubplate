//go:build rendered

package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// renderedEngineRows is every row each engine must report: the controls'
// looks, the header's places and focus rings, its menus' behavior, and the
// theme menu's writes. The header/theme, head/theme-color, header/places,
// and header/focus rows share one sign-in, counted on the first.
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
	{id: "header/places/label"},
	{id: "header/places/label-night"},
	{id: "header/focus/label"},
	{id: "header/focus/label-night"},
	{id: "site-header/theme-menu", consumptions: 1},
	{id: "site-header/name-menu", consumptions: 2},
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
			local := slices.Clone(run.env)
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

			t.Run("refusal/missing-engine", func(t *testing.T) {
				checkMissingBrowserRefused(t, run.webDir, local, "npx --prefix web playwright install "+engine)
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

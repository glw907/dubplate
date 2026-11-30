// Command close-evidence prints a pass close task's evidence block, measured
// from the tree instead of reconstructed by an agent.
//
// Usage:
//
//	go run ./tools/close-evidence -range <a>..<b> [-pkgs <patterns>] [-repo <dir>]
//
// The range is any revision range git accepts, usually the pass's first commit
// parent through its merge. The patterns are the package patterns to time,
// comma separated, defaulting to the whole module.
//
// The block reports four facts: the wall time of one uncached `go test` over
// the named packages, the test files the range changed, which of the watched
// surfaces the range touched, and how many of its commits are refactors.
// Paste the block into the close task's evidence section as printed.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

func main() {
	cfg := config{}
	flag.StringVar(&cfg.revRange, "range", "", "git revision range, for example 4787e91..HEAD")
	flag.StringVar(&cfg.pkgs, "pkgs", "./...", "comma separated go package patterns to time")
	flag.StringVar(&cfg.repo, "repo", ".", "repository directory")
	flag.Parse()

	if err := run(context.Background(), cfg, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type config struct {
	revRange string
	pkgs     string
	repo     string
}

// refactorSubject matches the commit subjects counted as refactors. The close
// block quotes it beside the match count and lists the subjects, so a miscount
// is visible.
var refactorSubject = regexp.MustCompile(`(?i)\b(refactor|simplif)`)

// watched lists the paths whose change the close block reports.
var watched = []string{"internal/serve", "go.mod"}

func run(ctx context.Context, cfg config, out io.Writer) error {
	ev, err := collect(ctx, cfg)
	if err != nil {
		return err
	}
	_, err = io.WriteString(out, ev.render())
	return err
}

// evidence is every fact the close block reports.
type evidence struct {
	revRange     string
	patterns     []string
	tests        testRun
	changedTests string
	// changed holds the paths the range changed under each watched path,
	// in the order of watched.
	changed   [][]string
	subjects  []string
	refactors []string
}

func collect(ctx context.Context, cfg config) (evidence, error) {
	ev := evidence{revRange: cfg.revRange, patterns: splitPatterns(cfg.pkgs)}
	if cfg.revRange == "" {
		return ev, errors.New("range is required")
	}
	if len(ev.patterns) == 0 {
		return ev, errors.New("pkgs names no package")
	}
	var err error
	if ev.tests, err = timeTests(ctx, cfg.repo, ev.patterns); err != nil {
		return ev, err
	}
	if ev.changedTests, err = git(ctx, cfg.repo, "diff", "--stat", cfg.revRange, "--", "*_test.go"); err != nil {
		return ev, err
	}
	for _, path := range watched {
		paths, err := changedPaths(ctx, cfg.repo, cfg.revRange, path)
		if err != nil {
			return ev, err
		}
		ev.changed = append(ev.changed, paths)
	}
	if ev.subjects, err = commitSubjects(ctx, cfg.repo, cfg.revRange); err != nil {
		return ev, err
	}
	ev.refactors = refactorSubjects(ev.subjects)
	return ev, nil
}

func (ev evidence) render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Close evidence: %s\n\n", ev.revRange)
	b.WriteString("Produced by tools/close-evidence.\n\n")

	b.WriteString("### Test wall time\n\n")
	result := "FAIL"
	if ev.tests.passed {
		result = "pass"
	}
	fmt.Fprintf(&b, "`go test -count=1 %s`: %s, %s\n\n", strings.Join(ev.patterns, " "), ev.tests.wall.Round(time.Millisecond), result)
	if len(ev.tests.packages) == 0 {
		b.WriteString("No package reported an elapsed time.\n\n")
	} else {
		b.WriteString("| package | elapsed |\n| --- | --- |\n")
		for _, p := range ev.tests.packages {
			fmt.Fprintf(&b, "| %s | %s |\n", p.name, p.elapsed)
		}
		b.WriteString("\n")
	}

	b.WriteString("### Test files changed\n\n")
	b.WriteString(block(ev.changedTests, "No test file changed in the range."))

	b.WriteString("### Surfaces touched\n\n")
	for i, path := range watched {
		fmt.Fprintf(&b, "- %s: %s\n", path, touched(ev.changed[i]))
	}
	b.WriteString("\n")

	b.WriteString("### Refactor commits\n\n")
	fmt.Fprintf(&b, "%d of %d commit subjects match `%s`.\n", len(ev.refactors), len(ev.subjects), refactorSubject)
	for _, s := range ev.refactors {
		fmt.Fprintf(&b, "- %s\n", s)
	}
	return b.String()
}

// testRun is one `go test` invocation over the named patterns.
type testRun struct {
	wall     time.Duration
	passed   bool
	packages []packageTime
}

type packageTime struct {
	name    string
	elapsed time.Duration
}

// timeTests runs the packages once with caching off, so the wall time measures
// work rather than a cache hit. A failing suite is reported, not an error: the
// close block should say the suite was red rather than print nothing.
func timeTests(ctx context.Context, repo string, patterns []string) (testRun, error) {
	args := append([]string{"test", "-count=1"}, patterns...)
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = repo
	start := time.Now()
	output, err := cmd.CombinedOutput()
	tr := testRun{
		wall:     time.Since(start),
		passed:   true,
		packages: parsePackageTimes(string(output)),
	}
	if err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			return testRun{}, fmt.Errorf("run go test: %w", err)
		}
		tr.passed = false
	}
	return tr, nil
}

// parsePackageTimes reads the per-package elapsed times off `go test`'s summary
// lines. A cached or test-free package reports no duration and is skipped.
func parsePackageTimes(output string) []packageTime {
	var times []packageTime
	for line := range strings.SplitSeq(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] != "ok" {
			continue
		}
		elapsed, err := time.ParseDuration(fields[2])
		if err != nil {
			continue
		}
		times = append(times, packageTime{name: fields[1], elapsed: elapsed})
	}
	return times
}

func commitSubjects(ctx context.Context, repo, revRange string) ([]string, error) {
	return gitLines(ctx, repo, "log", "--format=%h %s", revRange)
}

// refactorSubjects returns the subjects refactorSubject matches.
func refactorSubjects(subjects []string) []string {
	var matched []string
	for _, s := range subjects {
		if refactorSubject.MatchString(s) {
			matched = append(matched, s)
		}
	}
	return matched
}

func changedPaths(ctx context.Context, repo, revRange, path string) ([]string, error) {
	return gitLines(ctx, repo, "diff", "--name-only", revRange, "--", path)
}

func touched(paths []string) string {
	if len(paths) == 0 {
		return "unchanged"
	}
	return fmt.Sprintf("changed (%d files): %s", len(paths), strings.Join(paths, ", "))
}

func git(ctx context.Context, repo string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}

// gitLines runs git and returns the non-empty lines of its output.
func gitLines(ctx context.Context, repo string, args ...string) ([]string, error) {
	out, err := git(ctx, repo, args...)
	if err != nil {
		return nil, err
	}
	return lines(out), nil
}

func lines(s string) []string {
	var got []string
	for line := range strings.SplitSeq(strings.TrimRight(s, "\n"), "\n") {
		if line != "" {
			got = append(got, line)
		}
	}
	return got
}

// block renders command output as a fenced section, or the empty note when the
// command printed nothing.
func block(out, empty string) string {
	if strings.TrimSpace(out) == "" {
		return empty + "\n\n"
	}
	return "```\n" + strings.TrimRight(out, "\n") + "\n```\n\n"
}

func splitPatterns(s string) []string {
	var patterns []string
	for p := range strings.SplitSeq(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			patterns = append(patterns, p)
		}
	}
	return patterns
}

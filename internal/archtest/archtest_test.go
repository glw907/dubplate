package archtest

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// repo is the repository root, resolved once in [TestMain].
var repo string

func TestMain(m *testing.M) {
	dir, err := goList(context.Background(), ".", "-m", "-f", "{{.Dir}}")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	repo = strings.TrimSpace(dir)
	os.Exit(m.Run())
}

// goList runs `go list` with args in dir and returns its standard output.
// A failed run returns an error carrying the command's standard error.
func goList(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "go", append([]string{"list"}, args...)...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go list %s: %w\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return string(out), nil
}

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// TestGradeDubplateUnledgered records dubplate in process into the seed
// and music-folders sessions and grades each copy against Navidrome, the
// assignment's primary oracle, under the committed ledger. Fixture state:
// populated, the committed manifest for the seed and the two committed
// collections for music-folders, each recorded as the session was.
//
// Each session's unledgered findings are pinned to an exact count, so a
// regression raises it and a fix must lower the pin; the grade is clean
// when both pins reach zero. Every other grade error fails the test.
func TestGradeDubplateUnledgered(t *testing.T) {
	data := subsonicData + "/data"
	twoCollections := []string{
		"--collection", "first=" + data + "/fixture/collection-a.json",
		"--collection", "second=" + data + "/fixture/collection-b.json",
	}
	for _, tc := range []struct {
		session     string
		collections []string
		unledgered  int
	}{
		{"seed", nil, 397},
		{"music-folders", twoCollections, 1228},
	} {
		t.Run(tc.session, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), tc.session)
			args := []string{"subsonic", "record-dubplate",
				"--spec", data + "/sessions/" + tc.session + ".spec.json",
				"--session", data + "/sessions/" + tc.session,
				"--out", out}
			cmd := newRootCmd()
			cmd.SetArgs(append(args, tc.collections...))
			if err := cmd.Execute(); err != nil {
				t.Fatalf("record-dubplate: %v", err)
			}

			report := filepath.Join(t.TempDir(), "report.txt")
			var status bytes.Buffer
			cmd = newRootCmd()
			cmd.SetErr(&status)
			cmd.SetArgs(append([]string{"subsonic", "grade", "--session", out,
				"--pair", "dubplate,navidrome", "--out", report}, tc.collections...))
			err := cmd.Execute()
			want := "unledgered findings: " + strconv.Itoa(tc.unledgered)
			switch {
			case tc.unledgered == 0 && err == nil:
				return
			case errors.Is(err, errUnledgered) && err.Error() == want:
				return
			}
			b, _ := os.ReadFile(report)
			t.Errorf("grade %s: %v, want %s\n%s\n%s", tc.session, err, want, status.String(), firstLines(b, 80))
		})
	}
}

// firstLines returns at most n lines of b, so a failing grade shows its
// summary and first findings without its whole report.
func firstLines(b []byte, n int) []byte {
	i := 0
	for ; n > 0 && i < len(b); n-- {
		j := bytes.IndexByte(b[i:], '\n')
		if j < 0 {
			return b
		}
		i += j + 1
	}
	return b[:i]
}

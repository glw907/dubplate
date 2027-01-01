package backup

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// waitErr runs script under sh and returns what Wait reported.
func waitErr(t *testing.T, script string) error {
	t.Helper()
	err := exec.Command("sh", "-c", script).Run()
	if err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			t.Fatalf("sh -c %q: %v", script, err)
		}
	}
	return err
}

// TestClassify pins the transfer's outcome precedence: once the
// context is done, any error is a cancel whatever the exit status,
// exit 130 included; an exit 0 is a success whatever the context; a
// signal death nobody sent through the cancel names the signal; any
// other nonzero exit names the status.
func TestClassify(t *testing.T) {
	done, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name         string
		ctx          context.Context
		script       string
		wantCanceled bool
		wantCode     string
	}{
		{name: "exit 0", ctx: context.Background(), script: "exit 0"},
		{name: "exit 0 after cancel", ctx: done, script: "exit 0"},
		{name: "exit 130 after cancel", ctx: done, script: "exit 130", wantCanceled: true},
		{name: "exit 7 after cancel", ctx: done, script: "exit 7", wantCanceled: true},
		{name: "killed after cancel", ctx: done, script: "kill -KILL $$", wantCanceled: true},
		{name: "exit 7", ctx: context.Background(), script: "exit 7", wantCode: "rclone_exit_7"},
		{name: "exit 130", ctx: context.Background(), script: "exit 130", wantCode: "rclone_exit_130"},
		{name: "killed", ctx: context.Background(), script: "kill -KILL $$", wantCode: "rclone_signal_kill"},
		{name: "terminated", ctx: context.Background(), script: "kill -TERM $$", wantCode: "rclone_signal_term"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := classify(tt.ctx, "sync", waitErr(t, tt.script), "last words")
			if got := errors.Is(err, context.Canceled); got != tt.wantCanceled {
				t.Errorf("classify() = %v, canceled %v, want %v", err, got, tt.wantCanceled)
			}
			if code := codeOf(err); code != tt.wantCode {
				t.Errorf("classify() = %v, code %q, want %q", err, code, tt.wantCode)
			}
			if tt.wantCode != "" && err.Error() != "last words" {
				t.Errorf("failure message = %q, want rclone's last stderr line", err)
			}
		})
	}
}

// TestClassify_NoStderr pins the message of a failure rclone wrote no
// stderr for: the subcommand and the exit status.
func TestClassify_NoStderr(t *testing.T) {
	err := classify(context.Background(), "copyto", waitErr(t, "exit 3"), "")
	if got, want := err.Error(), "rclone copyto: exit status 3"; got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}

// TestLastLine pins the stderr tail: the last non-blank line across
// writes that split lines anywhere, an unterminated last line
// included, cut to 512 bytes.
func TestLastLine(t *testing.T) {
	long := strings.Repeat("x", 600)
	tests := []struct {
		name   string
		writes []string
		want   string
	}{
		{name: "none", want: ""},
		{name: "one line", writes: []string{"a\n"}, want: "a"},
		{name: "last of several", writes: []string{"a\nb\n", "c\n"}, want: "c"},
		{name: "split across writes", writes: []string{"first\nsec", "ond\n"}, want: "second"},
		{name: "unterminated", writes: []string{"a\nb"}, want: "b"},
		{name: "trailing blank lines", writes: []string{"a\n\n  \n"}, want: "a"},
		{name: "long line cut", writes: []string{long + "\n"}, want: long[:512]},
		{name: "long line across writes", writes: []string{long[:300], long[300:], "\n"}, want: long[:512]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var l lastLine
			for _, w := range tt.writes {
				if n, err := l.Write([]byte(w)); n != len(w) || err != nil {
					t.Fatalf("Write(%q) = %d, %v", w, n, err)
				}
			}
			if got := l.String(); got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestRunPicturesScrubsTheEnvironment proves a run over the pictures
// leaf hands rclone no RCLONE_* variable but the RCLONE_CONFIG ones,
// which name the remote, and carries the pinned flags, while an
// ordinary run keeps the whole environment.
func TestRunPicturesScrubsTheEnvironment(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "rclone")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$DUBPLATE_ARGS_OUT\"\nprintenv > \"$DUBPLATE_ENV_OUT\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	argsOut := filepath.Join(dir, "args")
	envOut := filepath.Join(dir, "env")
	t.Setenv("DUBPLATE_ARGS_OUT", argsOut)
	t.Setenv("DUBPLATE_ENV_OUT", envOut)
	t.Setenv("RCLONE_INCLUDE", "**")
	t.Setenv("RCLONE_FILTER", "+ **")
	t.Setenv("RCLONE_LOCAL_LINKS", "true")
	t.Setenv("RCLONE_CONFIG_LOCAL_COPY_LINKS", "true")
	t.Setenv("RCLONE_CONFIG_LOCAL_NAS_TYPE", "sftp")
	t.Setenv("RCLONE_CONFIG_LOCAL_NAS_HOST", "nas.example")
	t.Setenv("RCLONE_CONFIG_LOCAL_TIME_TYPE", "ctime")
	t.Setenv("RCLONE_CONFIG_LOCAL_GLOBAL.MAX_DELETE", "-1")
	t.Setenv("RCLONE_CONFIG_VAULT_OVERRIDE.LINKS", "true")
	t.Setenv("RCLONE_CONFIG_VAULT_TYPE", "crypt")
	t.Setenv("RCLONE_CONFIG", "/etc/rclone.conf")
	tr := transport{bin: bin}

	if err := tr.runPictures(ctxFor(t), "sync", "/leaf", "remote:pictures"); err != nil {
		t.Fatalf("runPictures(): %v", err)
	}
	env := readFile(t, envOut)
	for _, gone := range []string{"RCLONE_INCLUDE=", "RCLONE_FILTER=", "RCLONE_LOCAL_LINKS=", "RCLONE_CONFIG_LOCAL_COPY_LINKS=",
		"RCLONE_CONFIG_LOCAL_TIME_TYPE=", "RCLONE_CONFIG_LOCAL_GLOBAL.MAX_DELETE=", "RCLONE_CONFIG_VAULT_OVERRIDE.LINKS="} {
		if strings.Contains(env, gone) {
			t.Errorf("a pictures run's environment holds %s", gone)
		}
	}
	for _, kept := range []string{"RCLONE_CONFIG_VAULT_TYPE=crypt", "RCLONE_CONFIG_LOCAL_NAS_TYPE=sftp", "RCLONE_CONFIG_LOCAL_NAS_HOST=nas.example", "RCLONE_CONFIG=/etc/rclone.conf", "DUBPLATE_ENV_OUT="} {
		if !strings.Contains(env, kept) {
			t.Errorf("a pictures run's environment lacks %s", kept)
		}
	}
	args := strings.Split(strings.TrimSpace(readFile(t, argsOut)), "\n")
	want := []string{"sync", "/leaf", "remote:pictures",
		"--include", "/{{[0-9a-f]{2}}}/{{[0-9a-f]{64}}}.jpg",
		"--copy-links=false", "--links=false", "--local-links=false", "--metadata=false"}
	if !slices.Equal(args, want) {
		t.Errorf("a pictures run's args %q, want %q", args, want)
	}

	if err := tr.run(ctxFor(t), nil, "sync", "/library", "remote:library"); err != nil {
		t.Fatalf("run(): %v", err)
	}
	if env := readFile(t, envOut); !strings.Contains(env, "RCLONE_INCLUDE=**") {
		t.Errorf("an ordinary run lost RCLONE_INCLUDE from its environment")
	}
}

func ctxFor(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

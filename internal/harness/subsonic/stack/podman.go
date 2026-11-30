package stack

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	labelKey     = "dubplate-harness-run"
	cleanupWait  = 30 * time.Second
	logTailLines = "20"
)

// run starts o's container from sp and returns the loopback base URL
// podman published its port on.
func (s *Stack) run(ctx context.Context, cfg Config, sp spec, o Oracle, runID string) (string, error) {
	args := []string{
		"run", "-d",
		"--name", o.container,
		"--label", labelKey + "=" + runID,
		"-p", "127.0.0.1::" + strconv.Itoa(sp.port),
	}
	for _, col := range cfg.Collections {
		args = append(args, "-v", col.Dir+":"+cfg.mount(col)+":ro,z")
	}
	for _, t := range sp.tmpfs {
		args = append(args, "--tmpfs", t)
	}
	for _, e := range sp.env {
		args = append(args, "-e", e)
	}
	var extra []string
	if sp.secretName != "" {
		args = append(args, "-e", sp.secretName)
		extra = []string{sp.secretName + "=" + sp.password}
	}
	args = append(args, sp.ref)
	if _, err := s.runPodman(ctx, extra, args...); err != nil {
		return "", err
	}
	out, err := s.runPodman(ctx, nil, "port", o.container, strconv.Itoa(sp.port))
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	port := line[strings.LastIndex(line, ":")+1:]
	if _, err := strconv.Atoi(port); err != nil {
		return "", fmt.Errorf("unparsable port mapping %q", line)
	}
	return "http://127.0.0.1:" + port, nil
}

// runPodman runs podman and returns its standard output. A failure carries
// the standard error, redacted.
func (s *Stack) runPodman(ctx context.Context, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, s.podman, args...)
	cmd.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("podman %s: %w: %s", args[0], err, s.redact(strings.TrimSpace(stderr.String())))
	}
	return stdout.String(), nil
}

func (s *Stack) redact(text string) string {
	return strings.ReplaceAll(text, s.secret, "[redacted]")
}

// logTail returns the container's last log lines, redacted, as a
// parenthesized suffix for an error message.
func (s *Stack) logTail(ctx context.Context, name string) string {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.podman, "logs", "--tail", logTailLines, name)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	_ = cmd.Run()
	text := strings.TrimSpace(s.redact(buf.String()))
	if text == "" {
		return ""
	}
	return "\nlast log lines:\n" + text
}

// Close removes both containers and their anonymous volumes. It runs even
// when ctx is already cancelled, under its own timeout, because a command
// built on a cancelled context never starts.
func (s *Stack) Close(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupWait)
	defer cancel()
	args := []string{"rm", "-f", "-v", "-i"}
	for _, o := range s.Oracles {
		args = append(args, o.container)
	}
	// Teardown is best effort: the containers are loopback-only and
	// labelled, so a failure leaves an orphan the label finds.
	_, _ = s.runPodman(ctx, nil, args...)
}

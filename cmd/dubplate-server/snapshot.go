package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/glw907/dubplate/internal/atomicfile"
	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/pictures"
	"github.com/glw907/dubplate/internal/store"
	"github.com/spf13/cobra"
)

// The names at a snapshot's top besides its pictures folder. SQLite
// writes its own files beside snapshotStaged, under that name and a
// hyphen.
const (
	snapshotDB     = "dubplate.db"
	snapshotStaged = snapshotDB + ".new"
)

// newSnapshotCmd builds the snapshot verb, whose Long text lists every
// exit status it assigns.
func newSnapshotCmd(environ []string, reg *config.Registry) *cobra.Command {
	var to string
	cmd := &cobra.Command{
		Use:   "snapshot --to DIR",
		Short: "Copy the database and the pictures into a folder while the server runs",
		Long: `Copy the library database and the pictures into DIR, a folder a backup tool
can then read safely. Run it as the server's own user; the server keeps
running. DIR must already exist, outside the state directory and the library,
and hold nothing but an earlier snapshot, which this one brings up to date.

A snapshot leaves out the music, the lossy copies, the transliteration table,
the source tokens, and the auth folder. Back up the music folder on its own.
For a restore, follow docs/server-runbook.md.

The new database takes the earlier one's place in the last step, so a run
that fails before then leaves the earlier one there. The next run removes
what it left unfinished.

Exit statuses:
  0    the database and every stored picture are in DIR
  1    the run failed, or DIR was refused
  75   another snapshot is running`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runSnapshot(cmd.Context(), environ, reg, to, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "the folder the snapshot is written into (required)")
	_ = cmd.MarkFlagRequired("to")
	return cmd
}

// runSnapshot writes one snapshot into the folder to. The database is
// copied before the pictures, so the store holds the file of every
// picture its rows name by the time the pictures are read. Its rename
// comes last, once they are in place. Nothing compares the rows with the
// files, so a picture the store had already lost is missing here too.
func runSnapshot(ctx context.Context, environ []string, reg *config.Registry, to string, stdout, stderr io.Writer) (err error) {
	storeCtx, cancelStore := context.WithTimeout(ctx, storeWait)
	defer cancelStore()
	h, cfg, err := openOperatorStore(storeCtx, environ, reg)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, h.Close()) }()

	if to == "" {
		return errors.New("--to names no folder")
	}
	dir, err := folderToRead(to, cfg.LibraryRoot, cfg.StateDir)
	if err != nil {
		return err
	}
	// The pictures leaf may be a link out of the state directory.
	if _, err := folderToRead(dir, cfg.LibraryRoot, pictures.Dir(cfg.StateDir)); err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}

	lease, err := h.TakeKindLease("snapshot")
	if errors.Is(err, store.ErrLeaseBusy) {
		return &exitError{code: exitTempFail, err: err}
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Release()) }()

	unfinished, err := unfinishedSnapshot(dir)
	if err != nil {
		return err
	}
	for _, path := range unfinished {
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("remove an unfinished file: %w", err)
		}
	}

	staged, final := filepath.Join(dir, snapshotStaged), filepath.Join(dir, snapshotDB)
	if err := h.SnapshotTo(ctx, verbLogger(stderr), staged); err != nil {
		return err
	}
	copied, kept, err := pictures.CopyTo(ctx, cfg.StateDir, dir)
	if err != nil {
		return err
	}
	if err := os.Rename(staged, final); err != nil {
		return fmt.Errorf("put the new database in place: %w", err)
	}
	if err := atomicfile.SyncDir(dir); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "%s: %d pictures copied, %d already there\n", final, copied, kept)
	return err
}

// unfinishedSnapshot returns the paths of the files an interrupted run
// left in dir. It refuses, naming the first one, any entry in dir that a
// snapshot does not write, so a mistyped folder is never written to.
func unfinishedSnapshot(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var left []string
	for _, e := range entries {
		name := e.Name()
		path := filepath.Join(dir, name)
		staged := name == snapshotStaged || strings.HasPrefix(name, snapshotStaged+"-")
		switch {
		case path == pictures.Dir(dir):
		case e.Type().IsRegular() && staged:
			left = append(left, path)
		case e.Type().IsRegular() && name == snapshotDB:
		default:
			return nil, fmt.Errorf("%q is not part of a snapshot; name a folder that is empty or holds an earlier snapshot", path)
		}
	}
	unfinished, err := pictures.UnfinishedCopies(dir)
	return append(left, unfinished...), err
}

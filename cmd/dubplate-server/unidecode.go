package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/unidecode"
	"github.com/spf13/cobra"
)

// unidecodeInstallTimeout bounds the install verb's wheel download.
const unidecodeInstallTimeout = 30 * time.Second

// newUnidecodeCmd builds the unidecode subcommand's parent: today it
// carries the install verb alone.
func newUnidecodeCmd(environ []string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "unidecode",
		Short: "Manage the pinned Unidecode transliteration table",
	}
	cmd.AddCommand(newUnidecodeInstallCmd(environ))
	return cmd
}

// newUnidecodeInstallCmd builds the install verb: it reads
// DUBPLATE_STATE_DIR alone, never config.Load, because setup runs it
// before the rest of the wall may be rendered.
func newUnidecodeInstallCmd(environ []string) *cobra.Command {
	var from string
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install the pinned Unidecode transliteration table",
		Long: fmt.Sprintf(
			"Downloads Unidecode %s's pinned wheel from %s (sha256 %s) and\n"+
				"builds its transliteration table into the state directory. Offline,\n"+
				"download the wheel yourself and pass --from its path.",
			unidecode.Version, unidecode.WheelURL, unidecode.WheelSHA256),
		RunE: func(cmd *cobra.Command, _ []string) error {
			client := &http.Client{Timeout: unidecodeInstallTimeout}
			if err := runUnidecodeInstall(cmd.Context(), environ, from, client, cmd.OutOrStdout()); err != nil {
				return fmt.Errorf("unidecode install: %w", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "install from a local wheel file instead of downloading")
	return cmd
}

// runUnidecodeInstall reads DUBPLATE_STATE_DIR and installs the table
// into it, from the wheel at from when it is set and over client
// otherwise, then names the table on stdout. A failed download carries
// the offline guidance: the wheel's URL, its sha256, and --from.
func runUnidecodeInstall(ctx context.Context, environ []string, from string, client *http.Client, stdout io.Writer) error {
	stateDir, ok := config.Lookup(environ, config.StateDirKey)
	if !ok {
		return errors.New(config.StateDirKey + " is not set")
	}
	path, already, err := unidecode.Install(ctx, stateDir, unidecode.InstallOptions{WheelFile: from, Client: client})
	if errors.Is(err, unidecode.ErrDownload) {
		return fmt.Errorf("%w; download the wheel from %s (sha256 %s) and retry with --from, or pass --from directly",
			err, unidecode.WheelURL, unidecode.WheelSHA256)
	}
	if err != nil {
		return err
	}
	if already {
		_, err = fmt.Fprintf(stdout, "unidecode: already installed at %s (version %s)\n", path, unidecode.Version)
		return err
	}
	_, err = fmt.Fprintf(stdout, "unidecode: installed %s (version %s)\n", path, unidecode.Version)
	return err
}

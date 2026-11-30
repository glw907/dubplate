package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/glw907/dubplate/internal/harness/subsonic/fixture"
	"github.com/glw907/dubplate/internal/harness/subsonic/stack"
	"github.com/spf13/cobra"
)

// newReferenceUpCmd builds the reference-up subcommand: it builds the
// streamer fixture library, starts the pinned Navidrome and gonic
// reference servers on it, prints their loopback base URLs and the run's
// credentials to standard output, and holds until interrupted, then
// removes the containers. The credentials go nowhere else, since a
// roster walk types them into a client.
func newReferenceUpCmd() *cobra.Command {
	var lib collectionFlags

	cmd := &cobra.Command{
		Use:   "reference-up",
		Short: "Run the pinned Navidrome and gonic servers on the fixture library until interrupted",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := defaultSubsonicPaths()
			if err != nil {
				return err
			}
			cols, digests, err := lib.resolve(p)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return runReferenceUp(ctx, cmd.OutOrStdout(), cmd.ErrOrStderr(), cols, digests)
		},
	}
	lib.register(cmd)
	return cmd
}

func runReferenceUp(ctx context.Context, stdout, stderr io.Writer, cols []fixture.Collection, digests string) error {
	root, err := os.MkdirTemp("", "dubplate-reference-music-")
	if err != nil {
		return fmt.Errorf("create library directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(root) }()
	built, _, err := fixture.BuildCollections(root, cols)
	if err != nil {
		return err
	}

	s, err := stack.Start(ctx, stack.Config{Collections: stackCollections(built), DigestFile: digests})
	if err != nil {
		return err
	}
	defer s.Close(ctx)

	for _, o := range s.Oracles {
		if _, err := fmt.Fprintf(stdout, "%-10s %s  user %s  password %s\n", o.Name, o.BaseURL, o.User, o.Password); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(stderr, "reference servers ready; interrupt to stop"); err != nil {
		return err
	}
	<-ctx.Done()
	if errors.Is(ctx.Err(), context.Canceled) {
		return nil
	}
	return ctx.Err()
}

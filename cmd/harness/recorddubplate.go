package main

import (
	"cmp"
	"log/slog"
	"os"

	"github.com/glw907/dubplate/internal/harness/subsonic/fixture"
	"github.com/glw907/dubplate/internal/harness/subsonic/record"
	"github.com/glw907/dubplate/internal/harness/subsonic/record/dubplate"
	"github.com/spf13/cobra"
)

// newRecordDubplateCmd builds the record-dubplate subcommand: it serves
// dubplate in process on the fixture library, records a session spec's
// requests against it, and writes a copy of a committed session with
// dubplate's answers joined in. No container runs.
func newRecordDubplateCmd() *cobra.Command {
	var spec, sessionDir, out, manifest string
	var collectionArgs []string

	cmd := &cobra.Command{
		Use:   "record-dubplate",
		Short: "Join dubplate's answers to a session spec into a copy of a recorded session",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := defaultSubsonicPaths()
			if err != nil {
				return err
			}
			cols, err := parseCollections(collectionArgs)
			if err != nil {
				return err
			}
			if len(cols) == 0 {
				cols = []fixture.Collection{{Name: fixture.DefaultCollectionName, Manifest: cmp.Or(manifest, p.manifest)}}
			}
			return record.Join(cmd.Context(), record.JoinConfig{
				Spec:        cmp.Or(spec, p.seedSpec),
				Session:     cmp.Or(sessionDir, p.seedSession),
				Out:         out,
				Collections: cols,
				Start: dubplate.Starter(dubplate.Config{
					Version: version,
					Timeout: requestTimeout,
					Logger:  slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
				}),
				Unanswered: dubplate.Unanswered,
			})
		},
	}
	cmd.Flags().StringVar(&spec, "spec", "", "session spec (default: the committed seed spec)")
	cmd.Flags().StringVar(&sessionDir, "session", "", "recorded session to join (default: the committed seed session)")
	cmd.Flags().StringVar(&manifest, "manifest", "", "fixture manifest, the only collection (default: the committed one)")
	cmd.Flags().StringArrayVar(&collectionArgs, "collection", nil, "collection as name=manifest; repeat for several, at most two")
	cmd.MarkFlagsMutuallyExclusive("manifest", "collection")
	cmd.Flags().StringVar(&out, "out", "", "session directory to create for the joined copy")
	requireFlags(cmd, "out")
	return cmd
}

package main

import (
	"cmp"
	"context"
	"time"

	"github.com/glw907/dubplate/internal/harness/subsonic/fixture"
	"github.com/glw907/dubplate/internal/harness/subsonic/record"
	"github.com/glw907/dubplate/internal/harness/subsonic/stack"
	"github.com/spf13/cobra"
)

// requestTimeout bounds one request to a reference server.
const requestTimeout = 30 * time.Second

// newRecordReferenceCmd builds the record-reference subcommand: it starts
// the pinned reference servers on the fixture library, issues a session
// spec's requests against each, and writes the session.
func newRecordReferenceCmd() *cobra.Command {
	var spec, manifest, digests, out string
	var collectionFlags []string

	cmd := &cobra.Command{
		Use:           "record-reference",
		Short:         "Record the pinned Navidrome and gonic answers to a session spec",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cols, digests, err := resolveCollections(manifest, collectionFlags, digests)
			if err != nil {
				return err
			}
			if spec == "" || out == "" {
				p, err := defaultSubsonicPaths()
				if err != nil {
					return err
				}
				spec = cmp.Or(spec, p.seedSpec)
				out = cmp.Or(out, p.seedSession)
			}
			return record.Run(cmd.Context(), record.Config{
				Spec:        spec,
				Out:         out,
				Collections: cols,
				Start: func(ctx context.Context, built []fixture.BuiltCollection) ([]record.Server, func(), error) {
					return startStack(ctx, digests, stackCollections(built))
				},
			})
		},
	}
	cmd.Flags().StringVar(&spec, "spec", "", "session spec (default: the committed seed spec)")
	cmd.Flags().StringVar(&manifest, "manifest", "", "fixture manifest, the only collection (default: the committed one)")
	cmd.Flags().StringArrayVar(&collectionFlags, "collection", nil, "collection as name=manifest; repeat for several")
	cmd.MarkFlagsMutuallyExclusive("manifest", "collection")
	cmd.Flags().StringVar(&digests, "digests", "", "reference image digest file (default: the committed one)")
	cmd.Flags().StringVar(&out, "out", "", "session directory to create (default: the committed seed session)")
	return cmd
}

// startStack runs the podman stack and reads each running image's digest,
// so the session records the image that answered.
func startStack(ctx context.Context, digests string, cols []stack.Collection) ([]record.Server, func(), error) {
	s, err := stack.Start(ctx, stack.Config{Collections: cols, DigestFile: digests})
	if err != nil {
		return nil, nil, err
	}
	var servers []record.Server
	for _, o := range s.Oracles {
		digest, err := s.ImageDigest(ctx, o)
		if err != nil {
			s.Close(ctx)
			return nil, nil, err
		}
		servers = append(servers, record.Server{Name: o.Name, Client: o.Client(requestTimeout), ImageDigest: digest})
	}
	return servers, func() { s.Close(ctx) }, nil
}

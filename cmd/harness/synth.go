package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
	"github.com/glw907/dubplate/internal/harness/corpus/synth"
	"github.com/spf13/cobra"
)

// newSynthCmd builds the synth subcommand: it reads a compact release
// spec and writes a ready-to-derive case directory (corpus/README.md,
// "The synth tool"). The base name of --out is the case's id.
func newSynthCmd() *cobra.Command {
	var specPath, out string

	cmd := &cobra.Command{
		Use:   "synth",
		Short: "Generate a synthetic case's case.json and release response from a release spec",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := runSynth(specPath, out); err != nil {
				return err
			}
			_, err := fmt.Fprintf(cmd.ErrOrStderr(), "synthesized case at %s\n", out)
			return err
		},
	}

	cmd.Flags().StringVar(&specPath, "spec", "", "release spec file (JSON) to build the case from")
	cmd.Flags().StringVar(&out, "out", "", "case directory to create")
	for _, name := range []string{"spec", "out"} {
		if err := cmd.MarkFlagRequired(name); err != nil {
			panic(err)
		}
	}
	return cmd
}

// runSynth reads specPath, builds the case it describes, and writes
// case.json plus responses/001.json under outDir. Like capture, it
// refuses an outDir that already holds a case.
func runSynth(specPath, outDir string) error {
	data, err := os.ReadFile(specPath)
	if err != nil {
		return fmt.Errorf("read spec: %w", err)
	}

	var spec synth.ReleaseSpec
	if err := json.Unmarshal(data, &spec); err != nil {
		return fmt.Errorf("parse spec: %w", err)
	}

	c, doc, err := synth.Build(filepath.Base(outDir), &spec)
	if err != nil {
		return err
	}

	if err := cassette.Create(outDir); err != nil {
		return fmt.Errorf("synth: %w", err)
	}
	name, err := cassette.WriteResponse(outDir, 1, doc)
	if err != nil {
		return err
	}
	c.Requests[0].Response = name
	if err := cassette.SaveCase(outDir, c); err != nil {
		return fmt.Errorf("write case: %w", err)
	}
	return nil
}

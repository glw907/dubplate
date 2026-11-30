package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
	"github.com/glw907/dubplate/internal/harness/corpus/synth"
	"github.com/spf13/cobra"
)

// newSeedItemsCmd builds the seed-items subcommand: it reads a staged
// case's primary captured response and writes a baseline Input.Items
// into case.json (corpus/README.md, "The seed-items tool").
// --overrides perturbs the baseline with synth's field, missing, and
// extra ops. --facts instead prints the case's structural facts to
// stdout and writes nothing.
func newSeedItemsCmd() *cobra.Command {
	var caseDir, overridesPath string
	var facts bool

	cmd := &cobra.Command{
		Use:   "seed-items",
		Short: "Project a staged case's Input.Items from its own captured response",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if facts {
				out, err := runFacts(caseDir)
				if err != nil {
					return err
				}
				_, err = fmt.Fprint(cmd.OutOrStdout(), out)
				return err
			}
			n, err := runSeedItems(caseDir, overridesPath)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.ErrOrStderr(), "projected %d item(s) into case %s\n", n, caseDir)
			return err
		},
	}

	cmd.Flags().StringVar(&caseDir, "case", "", "staged or committed case directory to project items into")
	cmd.Flags().StringVar(&overridesPath, "overrides", "", "JSON file of synth.Override entries to perturb the projected baseline")
	cmd.Flags().BoolVar(&facts, "facts", false, "print the case's structural facts to stdout and write nothing")
	if err := cmd.MarkFlagRequired("case"); err != nil {
		panic(err)
	}
	cmd.MarkFlagsMutuallyExclusive("facts", "overrides")
	return cmd
}

// runSeedItems projects Input.Items from the case's primary response,
// applies any overrides, and saves the case. The case must already
// load, so a human has set its Profile and EvalDate.
func runSeedItems(dir, overridesPath string) (int, error) {
	c, doc, err := primaryResponse(dir)
	if err != nil {
		return 0, err
	}

	overrides, err := loadOverrides(overridesPath)
	if err != nil {
		return 0, err
	}

	items, err := synth.ProjectItems(doc, overrides)
	if err != nil {
		return 0, fmt.Errorf("project items: %w", err)
	}

	c.Input.Items = items
	if err := cassette.SaveCase(dir, c); err != nil {
		return 0, fmt.Errorf("write case: %w", err)
	}
	return len(items), nil
}

// runFacts returns the structural facts of the case's primary response.
func runFacts(dir string) (string, error) {
	_, doc, err := primaryResponse(dir)
	if err != nil {
		return "", err
	}

	facts, err := synth.FactsText(doc)
	if err != nil {
		return "", fmt.Errorf("extract facts: %w", err)
	}
	return facts, nil
}

// primaryResponse loads the case at dir and returns it with the body of
// the response its first request names, which both seed-items forms
// read from.
func primaryResponse(dir string) (*cassette.Case, []byte, error) {
	c, err := cassette.LoadCase(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("load case: %w", err)
	}
	if len(c.Requests) == 0 {
		return nil, nil, fmt.Errorf("seed-items: %s: case carries no requests to read items from", dir)
	}
	doc, err := cassette.ReadResponse(dir, c.Requests[0].Response)
	if err != nil {
		return nil, nil, err
	}
	return c, doc, nil
}

// loadOverrides reads path as a JSON array of synth.Override entries.
// An empty path means no overrides.
func loadOverrides(path string) ([]synth.Override, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read overrides: %w", err)
	}
	var overrides []synth.Override
	if err := json.Unmarshal(data, &overrides); err != nil {
		return nil, fmt.Errorf("parse overrides: %w", err)
	}
	return overrides, nil
}

// Command harness is dubplate's workstation-only dev tool for its two
// conformance harnesses. It is never shipped, and the repository gate
// never runs it against the live network: `go test` exercises only its
// request planning and file I/O against fakes.
//
// The corpus verbs drive the beets corpus's capture-derive loop (the
// cassette substrate):
//
//   - corpus capture --mbid <release> --out <dir>: seeds a case by
//     fetching one release lookup, and, for a Pseudo-Release, its linked
//     actual release too, at beets' own maximal inc=.
//   - corpus capture --case <dir>: fetches exactly the requests a
//     derivation's stub could not answer, appending each to the case.
//   - corpus freeze --case <dir>: derives a case and writes its expected
//     record back to case.json, refusing to do so when the derivation
//     leaves the case half-derived.
//   - corpus synth --spec <file> --out <dir>: builds a synthetic case's
//     case.json and release response from a compact release spec, the
//     input side of the authoring loop for every structural-stratum
//     case (corpus/README.md, "The synth tool").
//   - corpus seed-items --case <dir>: projects a staged case's
//     Input.Items from its own captured response, the sanctioned way to
//     author a real-catalog case without an agent reading
//     responses/*.json directly (corpus/README.md, "The seed-items
//     tool").
//
// The subsonic verbs drive the OpenSubsonic harness against the pinned
// reference servers, Navidrome and gonic:
//
//   - subsonic reference-up: builds the streamer fixture library, runs
//     the reference servers on it under podman, prints their loopback
//     URLs and run credentials, and removes them on interrupt.
//   - subsonic record-reference: runs the same servers and writes a
//     session of the answers each gives to a spec's requests, resolving
//     symbolic references to each server's own ids.
//   - subsonic grade --session <dir> --pair <a,b> --out <file>: grades a
//     recorded session between two of its sources against the
//     divergence ledger and writes the report, failing on any
//     unledgered finding.
//
// Two verbs fill workstation caches that tests across the module read:
//
//   - fetch-unidecode: fills the cached copy of Unidecode's pinned
//     wheel, a no-op once the cache verifies. `make unidecode-wheel` runs
//     it; the gate never does.
//   - fetch-subsonic-xsd: fills the cached copy of the pinned Subsonic
//     1.16.1 XSD, a no-op once the cache verifies. `make subsonic-xsd`
//     runs it; the gate never does.
//
// Every live request carries the identified User-Agent
// corpus/README.md documents. corpus capture, the one command that
// sends live requests, refuses to run when DUBPLATE_HARNESS_CONTACT is
// unset.
package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/glw907/dubplate/internal/harness"
	"github.com/spf13/cobra"
)

// version is set via -ldflags "-X main.version=..." at release build
// time; it stays "dev" for workstation invocations, which is every
// invocation this tool ever sees.
var version = "dev"

func main() {
	cmd := newRootCmd()
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "harness",
		Short:         "Workstation dev tool for the beets corpus and the OpenSubsonic harness",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.AddCommand(newCorpusCmd())
	cmd.AddCommand(newSubsonicCmd())
	cmd.AddCommand(newFetchUnidecodeCmd(&http.Client{Timeout: fetchUnidecodeTimeout}))
	cmd.AddCommand(newFetchXSDCmd(&http.Client{Timeout: fetchXSDTimeout}))
	return cmd
}

// newCorpusCmd groups the beets corpus's capture-derive verbs.
func newCorpusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "corpus",
		Short: "Capture, derive, and author the beets conformance corpus",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newCaptureCmd(os.Environ(), version))
	cmd.AddCommand(newFreezeCmd())
	cmd.AddCommand(newSynthCmd())
	cmd.AddCommand(newSeedItemsCmd())
	return cmd
}

// newSubsonicCmd groups the OpenSubsonic harness's reference-server and
// grading verbs.
func newSubsonicCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "subsonic",
		Short: "Run, record, and grade the OpenSubsonic reference servers",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newReferenceUpCmd())
	cmd.AddCommand(newRecordReferenceCmd())
	cmd.AddCommand(newGradeCmd())
	return cmd
}

// subsonicPaths are the committed streamer-harness files the subsonic
// verbs read and write by default.
type subsonicPaths struct {
	manifest, digests, ledger, assignment, openAPI, sessions, seedSpec, seedSession string
}

// defaultSubsonicPaths locates the committed streamer-harness data under
// the repository root.
func defaultSubsonicPaths() (subsonicPaths, error) {
	root, err := harness.RepoRoot()
	if err != nil {
		return subsonicPaths{}, err
	}
	data := filepath.Join(root, "internal", "harness", "subsonic", "data")
	sessions := filepath.Join(data, "sessions")
	return subsonicPaths{
		manifest:    filepath.Join(data, "fixture", "manifest.json"),
		digests:     filepath.Join(data, "oracles.json"),
		ledger:      filepath.Join(data, "ledger.json"),
		assignment:  filepath.Join(data, "assignment.json"),
		openAPI:     filepath.Join(data, "openapi"),
		sessions:    sessions,
		seedSpec:    filepath.Join(sessions, "seed.spec.json"),
		seedSession: filepath.Join(sessions, "seed"),
	}, nil
}

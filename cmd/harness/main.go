// Command harness is dubplate's workstation-only dev tool for its two
// conformance harnesses. It is never shipped, and the repository gate
// never runs it against the live network: `go test` exercises only its
// request planning and file I/O against fakes.
//
// The corpus verbs capture, derive, and author the beets conformance
// corpus. The subsonic verbs run, record, and grade the OpenSubsonic
// reference servers. Two fetch verbs fill the workstation caches that
// tests across the module read. `harness help` lists each verb and its
// flags.
//
// Every live request carries the identified User-Agent
// corpus/README.md documents. corpus capture, the one command that
// sends requests to MusicBrainz, refuses to run when
// DUBPLATE_HARNESS_CONTACT is unset.
package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"
)

// version is the User-Agent's tool version. A build may set it with
// -ldflags "-X main.version=...".
var version = "dev"

// httpClient serves every live request the tool makes, and tests swap
// it for one that never leaves the machine. The timeout covers the
// largest response it fetches, a maximal release lookup.
var httpClient = &http.Client{Timeout: 30 * time.Second}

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
	cmd.AddCommand(newFetchCmd(wheelFile))
	cmd.AddCommand(newFetchCmd(xsdFile))
	return cmd
}

// newCorpusCmd groups the beets corpus's capture-derive verbs.
func newCorpusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "corpus",
		Short: "Capture, derive, and author the beets conformance corpus",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newCaptureCmd())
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
	cmd.AddCommand(newRecordDubplateCmd())
	cmd.AddCommand(newGradeCmd())
	return cmd
}

// requireFlags marks each named flag of cmd required. A name cmd does
// not define is a programming error, so it panics.
func requireFlags(cmd *cobra.Command, names ...string) {
	for _, name := range names {
		if err := cmd.MarkFlagRequired(name); err != nil {
			panic(err)
		}
	}
}

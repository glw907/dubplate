package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
	"github.com/spf13/cobra"
)

// contactEnvVar names the contact every live request advertises.
// MusicBrainz's terms require a reachable one, and the tool never
// invents it.
const contactEnvVar = "DUBPLATE_HARNESS_CONTACT"

// requestInterval holds capture to MusicBrainz's one request per second.
const requestInterval = time.Second

const mbAPIRoot = "https://musicbrainz.org"

// doFetch and sleep are swapped by tests, which never touch the network
// or wait on real time.
var (
	doFetch = liveFetch
	sleep   = time.Sleep
)

// newCaptureCmd builds the capture subcommand: --mbid seeds a case
// from a release id, --case consumes an existing case's miss list.
// Neither runs without a contact in DUBPLATE_HARNESS_CONTACT.
func newCaptureCmd() *cobra.Command {
	var mbid, out, caseDir string

	cmd := &cobra.Command{
		Use:   "capture",
		Short: "Capture MusicBrainz responses into a corpus case",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			contact, err := requireContact()
			if err != nil {
				return err
			}

			if mbid != "" {
				if err := runCapture(cmd.Context(), contact, mbid, out); err != nil {
					return err
				}
				_, err := fmt.Fprintf(cmd.ErrOrStderr(), "seeded case at %s\n", out)
				return err
			}

			n, err := runCaptureMisses(cmd.Context(), contact, caseDir)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.ErrOrStderr(), "captured %d miss(es) into %s\n", n, caseDir)
			return err
		},
	}

	cmd.Flags().StringVar(&mbid, "mbid", "", "MusicBrainz release id to seed a case from")
	cmd.Flags().StringVar(&out, "out", "", "case directory to create (with --mbid)")
	cmd.Flags().StringVar(&caseDir, "case", "", "existing case directory whose miss list to capture")
	cmd.MarkFlagsOneRequired("mbid", "case")
	cmd.MarkFlagsMutuallyExclusive("mbid", "case")
	cmd.MarkFlagsRequiredTogether("mbid", "out")
	return cmd
}

// requireContact returns the contact DUBPLATE_HARNESS_CONTACT holds. An
// unset or empty variable is an error: the tool refuses to touch the
// live API unidentified.
func requireContact() (string, error) {
	if contact := os.Getenv(contactEnvVar); contact != "" {
		return contact, nil
	}
	return "", fmt.Errorf("%s is not set; the harness refuses to hit MusicBrainz unidentified", contactEnvVar)
}

// userAgent builds the identified User-Agent every live request
// carries, per corpus/README.md's wire discipline.
func userAgent(contact string) string {
	return fmt.Sprintf("dubplate-harness/%s ( %s )", version, contact)
}

// capturer fetches requests into one case directory, numbering the
// response files from next and pacing every request after the first.
type capturer struct {
	dir, userAgent string
	next           int
	started        bool
}

// fetch makes one live request and writes its body verbatim as the
// case's next response file. It returns the logged request and the body.
func (c *capturer) fetch(ctx context.Context, method, pathQuery string) (cassette.Request, []byte, error) {
	if c.started {
		sleep(requestInterval)
	}
	c.started = true

	body, err := doFetch(ctx, pathQuery, c.userAgent)
	if err != nil {
		return cassette.Request{}, nil, err
	}
	name, err := cassette.WriteResponse(c.dir, c.next, body)
	if err != nil {
		return cassette.Request{}, nil, err
	}
	c.next++
	return cassette.Request{Method: method, PathQuery: pathQuery, Response: name}, body, nil
}

// runCapture seeds a case at outDir from mbid. It fetches the release
// at beets' maximal inc=, follows a Pseudo-Release's backward
// transl-tracklisting relation with the same inc=, and logs both
// requests in a fresh cassette.Case. Input, Profile, and EvalDate are
// left for a human to fill in.
func runCapture(ctx context.Context, contact, mbid, outDir string) error {
	if err := cassette.CreateCase(outDir); err != nil {
		return fmt.Errorf("capture: %w", err)
	}

	c := capturer{dir: outDir, userAgent: userAgent(contact), next: 1}
	req, body, err := c.fetch(ctx, http.MethodGet, cassette.ReleaseLookupPathQuery(mbid))
	if err != nil {
		return fmt.Errorf("fetch release %s: %w", mbid, err)
	}
	requests := []cassette.Request{req}

	if followUp, ok := pseudoReleaseFollowUp(body); ok {
		req, _, err := c.fetch(ctx, http.MethodGet, cassette.ReleaseLookupPathQuery(followUp))
		if err != nil {
			return fmt.Errorf("fetch pseudo-release follow-up %s: %w", followUp, err)
		}
		requests = append(requests, req)
	}

	return cassette.SaveCase(outDir, &cassette.Case{ID: filepath.Base(outDir), Requests: requests})
}

// runCaptureMisses fetches exactly the requests the case's misses.json
// names, appends each to case.json, and removes the consumed miss file.
// It reports how many requests it captured; zero with a nil error means
// there was nothing to do.
func runCaptureMisses(ctx context.Context, contact, caseDir string) (int, error) {
	kase, err := cassette.LoadCase(caseDir)
	if err != nil {
		return 0, fmt.Errorf("load case: %w", err)
	}

	misses, err := cassette.ReadMisses(caseDir)
	if err != nil {
		return 0, err
	}
	if len(misses) == 0 {
		return 0, nil
	}
	next, err := cassette.NextResponse(caseDir)
	if err != nil {
		return 0, err
	}

	c := capturer{dir: caseDir, userAgent: userAgent(contact), next: next}
	logged := len(kase.Requests)
	for _, miss := range misses {
		req, _, err := c.fetch(ctx, miss.Method, miss.PathQuery)
		if err != nil {
			// LoadCase refuses a response file no request names, so the
			// bodies this run wrote go too, or a retry could not load the
			// case.
			for _, r := range kase.Requests[logged:] {
				_ = os.Remove(filepath.Join(caseDir, r.Response))
			}
			return 0, fmt.Errorf("fetch miss %s %s: %w", miss.Method, miss.PathQuery, err)
		}
		kase.Requests = append(kase.Requests, req)
	}

	if err := cassette.SaveCase(caseDir, kase); err != nil {
		return 0, err
	}
	if err := cassette.WriteMisses(caseDir, nil); err != nil {
		return 0, err
	}
	return len(misses), nil
}

// pseudoReleaseFollowUp reports the actual release id a Pseudo-Release
// body links to via a backward transl-tracklisting relation. Beets
// fetches and merges that release too, so a capture missing it would
// replay a 404 the moment pinned beets follows it.
func pseudoReleaseFollowUp(body []byte) (mbid string, ok bool) {
	var doc struct {
		Status    string `json:"status"`
		Relations []struct {
			Type      string `json:"type"`
			Direction string `json:"direction"`
			Release   struct {
				ID string `json:"id"`
			} `json:"release"`
		} `json:"relations"`
	}
	if err := json.Unmarshal(body, &doc); err != nil || doc.Status != "Pseudo-Release" {
		return "", false
	}
	for _, rel := range doc.Relations {
		if rel.Type == "transl-tracklisting" && rel.Direction == "backward" && rel.Release.ID != "" {
			return rel.Release.ID, true
		}
	}
	return "", false
}

// liveFetch is doFetch's production form: a GET against mbAPIRoot that
// accepts only a 200 response.
func liveFetch(ctx context.Context, pathQuery, userAgent string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mbAPIRoot+pathQuery, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", pathQuery, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: status %d", pathQuery, resp.StatusCode)
	}
	return body, nil
}

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/glw907/dubplate/internal/atomicfile"
	"github.com/glw907/dubplate/internal/harness/subsonic/xmlrule"
	"github.com/glw907/dubplate/internal/unidecode"
	"github.com/spf13/cobra"
)

// fetchTimeout bounds one pinned-file download. The larger file,
// Unidecode 1.4.0's wheel, is 235,837 bytes.
const fetchTimeout = 30 * time.Second

// pinnedFile is one file a fetch verb keeps in the workstation cache,
// verified against its pin both before a fetch is skipped and after one
// is made.
type pinnedFile struct {
	use, short string
	noun       string // "schema" or "wheel", for the messages
	label      string // what a failed fetch names
	path       func() (string, error)
	verifies   func(path string) bool
	fetch      func(ctx context.Context, client *http.Client) ([]byte, error)
}

// xsdFile is the pinned Subsonic schema the harness's XML tier reads.
var xsdFile = pinnedFile{
	use:   "fetch-subsonic-xsd",
	short: "Fill the workstation's cached copy of the pinned Subsonic XSD",
	noun:  "schema",
	label: "subsonic xsd",
	path:  xmlrule.CachePath,
	verifies: func(string) bool {
		_, err := xmlrule.Cached()
		return err == nil
	},
	fetch: xmlrule.Fetch,
}

// wheelFile is Unidecode's pinned wheel, which package unidecode's tests
// and dubplate-server's install verb both read.
var wheelFile = pinnedFile{
	use:   "fetch-unidecode",
	short: "Fill the workstation's cached copy of Unidecode's pinned wheel",
	noun:  "wheel",
	label: "unidecode wheel",
	path:  unidecode.WheelCachePath,
	verifies: func(path string) bool {
		data, err := os.ReadFile(path)
		if err != nil {
			return false
		}
		_, err = unidecode.ReadWheel(bytes.NewReader(data))
		return err == nil
	},
	fetch: unidecode.FetchWheel,
}

// newFetchCmd builds the verb that fills f's cached copy, the file its
// readers use rather than downloading on every run. The verb makes no
// request when the cached file already verifies.
func newFetchCmd(f pinnedFile) *cobra.Command {
	client := &http.Client{Timeout: fetchTimeout}
	return &cobra.Command{
		Use:   f.use,
		Short: f.short,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFetch(cmd.Context(), f, client, cmd.ErrOrStderr())
		},
	}
}

func runFetch(ctx context.Context, f pinnedFile, client *http.Client, stderr io.Writer) error {
	path, err := f.path()
	if err != nil {
		return err
	}
	if f.verifies(path) {
		_, err := fmt.Fprintf(stderr, "cached %s at %s already verifies; no request made\n", f.noun, path)
		return err
	}

	data, err := f.fetch(ctx, client)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", f.label, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create cache directory: %w", err)
	}
	if err := atomicfile.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write cached %s: %w", f.noun, err)
	}
	_, err = fmt.Fprintf(stderr, "fetched and verified %s to %s\n", f.noun, path)
	return err
}

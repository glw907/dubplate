package main

import (
	"encoding/json/v2"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/harness/subsonic/session"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// TestRecordDubplateSeed records dubplate in process over the committed
// fixture and joins its answers into a copy of the committed seed session.
// Fixture state: populated, the committed manifest as one collection, and a
// podman on PATH that leaves a marker file when anything runs it.
//
// dubplate answers the 42 seed requests that name no folder: reference,
// each with an ok envelope, and none of the 20 that do, since dubplate
// browses by tags alone (fork C). The joined session loads, and grade runs
// over it with dubplate and navidrome as its pair.
//
// Mutation: a starter whose server answers error 0 to every request fails
// the recording itself, since no reference then resolves; one that answers
// error 0 to ping alone fails the ok check on both pings.
func TestRecordDubplateSeed(t *testing.T) {
	fake := t.TempDir()
	marker := filepath.Join(t.TempDir(), "podman-ran")
	script := "#!/bin/sh\ntouch '" + marker + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(fake, "podman"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fake+string(os.PathListSeparator)+os.Getenv("PATH"))

	out := filepath.Join(t.TempDir(), "seed")
	cmd := newRootCmd()
	cmd.SetArgs([]string{"subsonic", "record-dubplate", "--out", out})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("record-dubplate: %v", err)
	}

	joined, err := session.Load(out)
	if err != nil {
		t.Fatalf("load the joined session: %v", err)
	}
	committed, err := session.Load(subsonicData + "/data/sessions/seed")
	if err != nil {
		t.Fatal(err)
	}
	src, ok := joined.Sources["dubplate"]
	if !ok {
		t.Fatalf("joined sources %v hold no dubplate", joined.Sources)
	}
	if src.ImageDigest != "" || src.LibraryDigest != committed.Sources["navidrome"].LibraryDigest {
		t.Errorf("dubplate source = %+v, want no image digest and navidrome's library digest", src)
	}
	if len(joined.Requests) != 62 || len(committed.Requests) != 62 {
		t.Fatalf("joined %d requests, committed %d; want 62 each", len(joined.Requests), len(committed.Requests))
	}

	var answered, folders int
	for i, req := range joined.Requests {
		names := strings.Contains(req.Key(), "=folder%3A")
		if names {
			folders++
		}
		var resp *session.Response
		for j := range req.Responses {
			if req.Responses[j].Source == "dubplate" {
				resp = &req.Responses[j]
			}
		}
		if len(req.Responses)-len(committed.Requests[i].Responses) != btoi(resp != nil) {
			t.Errorf("request %d: %d responses beside the committed %d", i+1, len(req.Responses), len(committed.Requests[i].Responses))
		}
		switch {
		case names && resp != nil:
			t.Errorf("request %d (%s) names a folder and dubplate answered it", i+1, req.Key())
		case !names && resp == nil:
			t.Errorf("request %d (%s) has no dubplate answer", i+1, req.Key())
		case resp != nil:
			answered++
			if status, err := envelopeStatus(resp.Body, req.Format); err != nil || status != "ok" {
				t.Errorf("request %d (%s): status %q, %v; want ok\n%s", i+1, req.Key(), status, err, resp.Body)
			}
		}
	}
	if answered != 42 || folders != 20 {
		t.Errorf("dubplate answered %d and %d name a folder; want 42 and 20", answered, folders)
	}

	report := filepath.Join(t.TempDir(), "report.txt")
	cmd = newRootCmd()
	cmd.SetArgs([]string{"subsonic", "grade", "--session", out, "--pair", "dubplate,navidrome", "--out", report})
	if err := cmd.Execute(); err != nil && !errors.Is(err, errUnledgered) {
		t.Errorf("grade: %v, want a graded report", err)
	}
	if b, err := os.ReadFile(report); err != nil || len(b) == 0 {
		t.Errorf("grade wrote no report: %v", err)
	}

	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("podman ran: %v", err)
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// envelopeStatus reads the status attribute of an answer's envelope.
func envelopeStatus(body []byte, format opensubsonic.Format) (string, error) {
	if format == opensubsonic.JSON {
		var v struct {
			Response struct {
				Status string `json:"status"`
			} `json:"subsonic-response"`
		}
		err := json.Unmarshal(body, &v)
		return v.Response.Status, err
	}
	var v struct {
		Status string `xml:"status,attr"`
	}
	err := xml.Unmarshal(body, &v)
	return v.Status, err
}

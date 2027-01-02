//go:build rendered

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/glw907/dubplate/internal/ops"
)

// renderedWaitingRows are the rows of "Waiting on you", which
// web/scripts/rendered/waiting.ts reports. Each signs one fixture member
// in once, but the real-server row, which signs in both.
var renderedWaitingRows = []renderedRow{
	{id: "waiting/list-390", consumptions: 1},
	{id: "waiting/list-1280", consumptions: 1},
	{id: "waiting/stopped-390", consumptions: 1},
	{id: "waiting/stopped-1280", consumptions: 1},
	{id: "waiting/empty-390", consumptions: 1},
	{id: "waiting/empty-1280", consumptions: 1},
	{id: "waiting/offline-390", consumptions: 1},
	{id: "waiting/offline-1280", consumptions: 1},
	{id: "waiting/order", consumptions: 1},
	{id: "waiting/words", consumptions: 1},
	{id: "waiting/causes", consumptions: 1},
	{id: "waiting/open-item", consumptions: 1},
	{id: "waiting/open-settled", consumptions: 1},
	{id: "waiting/open-bad-id", consumptions: 1},
	{id: "waiting/reads-again", consumptions: 1},
	{id: "waiting/decide-390", consumptions: 1},
	{id: "waiting/dropped-390", consumptions: 1},
	{id: "waiting/decide-1280", consumptions: 1},
	{id: "waiting/dropped-1280", consumptions: 1},
	{id: "waiting/decide-each", consumptions: 1},
	{id: "waiting/unlisted-kind", consumptions: 1},
	{id: "waiting/note-required", consumptions: 1},
	{id: "waiting/reject", consumptions: 1},
	{id: "waiting/decided-first", consumptions: 1},
	{id: "waiting/count-follows", consumptions: 1},
	{id: "waiting/dropped", consumptions: 1},
	{id: "waiting/report-390", consumptions: 1},
	{id: "waiting/drop-dialog-390", consumptions: 1},
	{id: "waiting/report-1280", consumptions: 1},
	{id: "waiting/drop-dialog-1280", consumptions: 1},
	{id: "waiting/report-each", consumptions: 1},
	{id: "waiting/report-closed", consumptions: 1},
	{id: "waiting/fix-390", consumptions: 1},
	{id: "waiting/fix-progress-390", consumptions: 1},
	{id: "waiting/fix-1280", consumptions: 1},
	{id: "waiting/fix-progress-1280", consumptions: 1},
	{id: "waiting/fix-prefill", consumptions: 1},
	{id: "waiting/fix-progress", consumptions: 1},
	{id: "waiting/fix-failed", consumptions: 1},
	{id: "waiting/fix-refusals", consumptions: 1},
	{id: "waiting/retry", consumptions: 1},
	{id: "waiting/drop-stopped", consumptions: 1},
	{id: "waiting/member", consumptions: 1},
	{id: "waiting/real-server", consumptions: 2},
}

// TestRenderedWaiting runs the rows of "Waiting on you" alone, on the
// same fixture server TestRendered builds, with
// DUBPLATE_RENDERED_ONLY=waiting. Fixture state: most rows sign in as the
// admin and answer list_waiting, get_me, and find_albums themselves from
// web/scripts/rendered/fixtures, and the rows that settle an ask, a
// report, or a stopped album, or that change an album's release, answer
// that write too. The member row
// and the real-server row intercept nothing, and nothing waits on the fixture
// server until the member reports a seeded album.
func TestRenderedWaiting(t *testing.T) {
	runRenderedAlone(t, "waiting", renderedWaitingRows)
}

// TestQueueFixturesMatchTheServer holds each answer the rows of "Waiting
// on you" draw to the server's own type, so that a field the server
// renames or drops cannot live on in a fixture.
func TestQueueFixturesMatchTheServer(t *testing.T) {
	checkRenderedFixtures(t, "list_waiting", func() any { return new(ops.ListWaitingResponse) })
}

// checkRenderedFixtures decodes every fixture the rendered rows hold for
// operation into a fresh answer, and fails on a field the type lacks or
// on an operation with no fixtures.
func checkRenderedFixtures(t *testing.T, operation string, answer func() any) {
	t.Helper()
	paths, err := filepath.Glob("../../web/scripts/rendered/fixtures/" + operation + "/*.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Errorf("no %s fixtures", operation)
	}
	for _, path := range paths {
		t.Run(operation+"/"+filepath.Base(path), func(t *testing.T) {
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			dec := json.NewDecoder(bytes.NewReader(body))
			dec.DisallowUnknownFields()
			if err := dec.Decode(answer()); err != nil {
				t.Errorf("decode: %v", err)
			}
		})
	}
}

package intake

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/reject"
	"github.com/glw907/dubplate/internal/store"
)

// TestAnswerSizeIsBounded holds the largest answer an album of loose files
// can make get_submission encode: the most files a group may allow, each
// refused, with their paths at the cap. Every filler byte is "<", which
// JSON writes in six.
func TestAnswerSizeIsBounded(t *testing.T) {
	h, seam := newTestService(t)
	lim := testLimits()
	lim.policy.MaxFiles = 2000
	seam.limits = func(context.Context) (limits, error) { return lim, nil }
	m := member(t, h)

	req := albumRequest(2000)
	total := 0
	for i := range req.Files {
		size := 262
		if i == 0 {
			size += 288
		}
		req.Files[i].Path = fmt.Sprintf("%04d%s.flac", i, strings.Repeat("<", size-len("0000.flac")))
		total += len(req.Files[i].Path)
	}
	if total != 524_288 {
		t.Fatalf("the paths total %d bytes, want 524288", total)
	}

	over := req
	over.Files = append([]ops.ManifestFile(nil), req.Files...)
	over.Files[0].Path = "<" + over.Files[0].Path
	_, err := seam.CreateSubmission(deadline(t), actorOf(m), over)
	if err == nil {
		t.Fatal("CreateSubmission took paths one byte over the cap")
	}
	if e := opsError(t, err); e.Code != ops.CodeInvalidRequest || e.Detail != ops.DetailManifest {
		t.Errorf("one byte over the cap = %s, detail %q, want invalid_request, detail manifest", e.Code, e.Detail)
	}

	created := mustCreateVia(t, seam, m, req)
	// One statement marks all but one file, because receive counts every
	// file again on each call. The last goes through receive, which moves
	// the submission to checking.
	last := created.Files[0].FileID
	if err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE submission_files SET received_at = ? WHERE submission_id = ? AND id <> ?`,
			testNow, created.SubmissionID, last)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := seam.subs.receive(t.Context(), last); err != nil {
		t.Fatal(err)
	}

	v := verdict{to: stateRejected}
	for _, f := range created.Files {
		v.files = append(v.files, fileVerdict{id: f.FileID, result: gate.FileResult{Code: reject.TagsTooLarge}})
	}
	if err := seam.subs.commitVerdict(t.Context(), created.SubmissionID, v); err != nil {
		t.Fatal(err)
	}

	got, err := seam.GetSubmission(deadline(t), actorOf(m), ops.GetSubmissionRequest{SubmissionID: created.SubmissionID})
	if err != nil {
		t.Fatal(err)
	}
	refused := 0
	for _, f := range got.Files {
		if f.Reason != nil {
			refused++
		}
	}
	if refused != 2000 {
		t.Fatalf("the answer holds %d refused files, want 2000", refused)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) >= 8_388_608 {
		t.Errorf("the answer encodes to %d bytes, want under 8388608", len(data))
	}
	t.Logf("the answer encodes to %d bytes", len(data))
}

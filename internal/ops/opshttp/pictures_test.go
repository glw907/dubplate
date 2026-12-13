package opshttp

import (
	"encoding/json"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// fixturesDir holds the rendered harness's intercepted answers, one
// folder an operation.
const fixturesDir = "../../../web/scripts/rendered/fixtures"

// fixtureStatus is the status the harness serves a fixture with: the
// one the mount answers its error code with when the body is an error
// body, else 200.
func fixtureStatus(body []byte) int {
	var e struct {
		Error *struct {
			Code ops.Code `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) != nil || e.Error == nil {
		return http.StatusOK
	}
	if status, ok := statuses[e.Error.Code]; ok {
		return status
	}
	return http.StatusInternalServerError
}

// fixtureFindings validates every <operation>/*.json under root against
// that operation's answer in d, 200 for a success body and the code's
// status for an error body, and returns one finding a file that fails
// and one a folder that names no operation the mount routes.
func fixtureFindings(t *testing.T, d *document, root string) []string {
	t.Helper()
	known := slices.Collect(maps.Keys(newFixture(t, admitAnn()).m.routes))
	folders, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read the fixtures: %v", err)
	}
	var findings []string
	for _, folder := range folders {
		op := ops.Op(folder.Name())
		if !folder.IsDir() || !slices.Contains(known, op) {
			findings = append(findings, folder.Name()+": names no operation")
			continue
		}
		files, err := fs.Glob(os.DirFS(filepath.Join(root, folder.Name())), "*.json")
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range files {
			body, err := os.ReadFile(filepath.Join(root, folder.Name(), name))
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			rec.Header().Set("Content-Type", "application/json")
			rec.WriteHeader(fixtureStatus(body))
			rec.Body.Write(body)
			if err := d.checkResponse(t.Context(), op, rec); err != nil {
				findings = append(findings, folder.Name()+"/"+name+": "+err.Error())
			}
		}
	}
	return findings
}

// copyFixtures copies the committed fixtures into a fresh directory, so
// a subtest can break one.
func copyFixtures(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	if err := os.CopyFS(dst, os.DirFS(fixturesDir)); err != nil {
		t.Fatalf("copy the fixtures: %v", err)
	}
	return dst
}

// rewrite replaces old with replacement in the fixture file at path,
// failing when old is absent so the break can't be vacuous.
func rewrite(t *testing.T, path, old, replacement string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s lacks %q", path, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, replacement, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestRenderedFixturesValidate proves every intercepted answer the
// rendered harness serves is one the contract allows, in the closed
// copy, so a fixture can't name a field the server never sends, and
// that the check fails for a renamed field, an extra field, and a
// folder that names no operation.
func TestRenderedFixturesValidate(t *testing.T) {
	d := loadDocument(t, true)
	pictures := filepath.Join("get_submission_pictures", "found-and-fallback.json")
	if _, err := os.Stat(filepath.Join(fixturesDir, pictures)); err != nil {
		t.Fatalf("the committed get_submission_pictures fixture is missing: %v", err)
	}
	t.Run("the committed fixtures", func(t *testing.T) {
		for _, finding := range fixtureFindings(t, d, fixturesDir) {
			t.Error(finding)
		}
	})
	for _, tt := range []struct {
		name   string
		breaks func(t *testing.T, root string)
	}{
		{"a renamed field", func(t *testing.T, root string) {
			rewrite(t, filepath.Join(root, pictures), `"can_change": true`, `"changeable": true`)
		}},
		{"an extra field", func(t *testing.T, root string) {
			rewrite(t, filepath.Join(root, pictures), `"new": true,`, `"new": true, "rank": 1,`)
		}},
		{"an unknown operation folder", func(t *testing.T, root string) {
			if err := os.Mkdir(filepath.Join(root, "get_album_pictures"), 0o700); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := copyFixtures(t)
			tt.breaks(t, root)
			if findings := fixtureFindings(t, d, root); len(findings) != 1 {
				t.Errorf("findings = %q, want the one break", findings)
			}
		})
	}
}

// TestPictureOperationsReceiveTheGrantedPrivilege proves the mount hands
// each picture operation the privilege the verifier granted, since an
// admin may change any picture and a member only their own.
func TestPictureOperationsReceiveTheGrantedPrivilege(t *testing.T) {
	for _, p := range []ops.Privilege{ops.PrivilegeMember, ops.PrivilegeAdmin} {
		f := newFixture(t, grant(ann, p))
		for _, op := range []ops.Op{ops.OpGetSubmissionPictures, ops.OpUploadPicture} {
			if rec := f.post(op, requestSamples[op]); rec.Code != http.StatusOK {
				t.Fatalf("%s as %v = %d %s", op, p, rec.Code, rec.Body)
			}
		}
		if want := []ops.Privilege{p, p}; !slices.Equal(f.pics.granted, want) {
			t.Errorf("granted = %v, want %v", f.pics.granted, want)
		}
		if got := f.pics.calls[0].actor.String(); got != annWire {
			t.Errorf("actor = %s, want %s", got, annWire)
		}
	}
}

// TestUploadPictureBodiesAreBounded proves the mount reads at most two
// upload_picture bodies at once and one for each member: a request past
// either bound answers busy before its body reaches the operation, and
// a freed place admits the next.
func TestUploadPictureBodiesAreBounded(t *testing.T) {
	gate := newFixture(t, admitAnn()).m.gates[ops.OpUploadPicture]
	if gate == nil || cap(gate.slots) != 2 {
		t.Fatalf("upload_picture's gate = %v, want two places", gate)
	}
	busy := func(t *testing.T, f *fixture) {
		t.Helper()
		rec := f.post(ops.OpUploadPicture, requestSamples[ops.OpUploadPicture])
		if code, _, _ := errorAnswer(t, rec); rec.Code != http.StatusServiceUnavailable || code != ops.CodeUnavailable {
			t.Fatalf("upload = %d %s, want 503 unavailable", rec.Code, rec.Body)
		}
		if detail, _ := errorDetailOf(t, rec); detail != string(ops.DetailBusy) {
			t.Errorf("detail = %q, want busy", detail)
		}
		if n := operationCalls(f); n != 0 {
			t.Fatalf("a refused upload reached the seam %d times", n)
		}
	}
	bo, cy := identity.UserID{0x0b}, identity.UserID{0x0c}

	t.Run("every place held", func(t *testing.T) {
		f := newFixture(t, admitAnn())
		g := f.m.gates[ops.OpUploadPicture]
		releaseBo, _ := g.take(bo)
		if _, ok := g.take(cy); !ok {
			t.Fatal("a second member found no place")
		}
		busy(t, f)
		releaseBo()
		if rec := f.post(ops.OpUploadPicture, requestSamples[ops.OpUploadPicture]); rec.Code != http.StatusOK {
			t.Fatalf("an upload with a place free = %d %s, want 200", rec.Code, rec.Body)
		}
		if len(g.slots) != 1 || len(g.held) != 1 {
			t.Errorf("places held after the upload = %d by %v, want the one cy holds", len(g.slots), g.held)
		}
	})
	t.Run("the member already holds one", func(t *testing.T) {
		f := newFixture(t, admitAnn())
		g := f.m.gates[ops.OpUploadPicture]
		if _, ok := g.take(ann.UserID); !ok {
			t.Fatal("ann found no place")
		}
		busy(t, f)
		if _, ok := g.take(bo); !ok {
			t.Error("another member found no place beside ann's one")
		}
	})
	if newFixture(t, admitAnn()).m.gates[ops.OpGetSubmissionPictures] != nil {
		t.Error("get_submission_pictures is bounded, want only upload_picture")
	}
}

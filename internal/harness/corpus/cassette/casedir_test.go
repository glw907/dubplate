package cassette

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCreateCaseMakesTheResponsesDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new-case")
	if err := CreateCase(dir); err != nil {
		t.Fatalf("CreateCase: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "responses"))
	if err != nil || !info.IsDir() {
		t.Fatalf("responses dir after CreateCase: info %v, err %v", info, err)
	}
}

func TestCreateCaseRefusesAnExistingCase(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "case.json")
	if err := os.WriteFile(path, []byte(`{"id":"kept"}`), 0o644); err != nil {
		t.Fatalf("seed case.json: %v", err)
	}

	err := CreateCase(dir)
	if err == nil {
		t.Fatal("CreateCase over an existing case.json: got nil error, want a refusal")
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("error %q does not name %s", err, path)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "responses")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("CreateCase made responses/ despite refusing: %v", statErr)
	}
}

func TestWriteResponseKeepsTheBodyVerbatim(t *testing.T) {
	dir := t.TempDir()
	if err := CreateCase(dir); err != nil {
		t.Fatalf("CreateCase: %v", err)
	}
	body := []byte("{\"title\": \"a <b> & c\",\n  \"n\": 1.0}")

	name, err := WriteResponse(dir, 7, body)
	if err != nil {
		t.Fatalf("WriteResponse: %v", err)
	}
	if want := filepath.Join("responses", "007.json"); name != want {
		t.Errorf("name = %q, want %q", name, want)
	}
	got, err := os.ReadFile(filepath.Join(dir, "responses", "007.json"))
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if string(got) != string(body) {
		t.Errorf("response bytes = %q, want %q", got, body)
	}
}

func TestReadResponse(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "case")
	if err := os.MkdirAll(filepath.Join(dir, "responses"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := []byte("{\"title\": \"a <b> & c\",\n  \"n\": 1.0}")
	if err := os.WriteFile(filepath.Join(dir, "responses", "003.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := ReadResponse(dir, filepath.Join("responses", "003.json"))
	if err != nil {
		t.Fatalf("ReadResponse: %v", err)
	}
	if string(got) != string(body) {
		t.Errorf("ReadResponse = %q, want %q", got, body)
	}

	_, err = ReadResponse(dir, filepath.Join("responses", "004.json"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ReadResponse of a missing file = %v, want an os.ErrNotExist", err)
	}
	if !strings.Contains(err.Error(), "004.json") {
		t.Errorf("error %q does not name the missing response", err)
	}

	if err := os.WriteFile(filepath.Join(base, "outside.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadResponse(dir, filepath.Join("..", "outside.json")); err == nil {
		t.Errorf("ReadResponse of a name escaping the case = %q, want a refusal", got)
	}
}

func TestNextResponse(t *testing.T) {
	tests := []struct {
		name  string
		files []string // nil means no responses directory at all
		want  int
	}{
		{"no responses dir", nil, 1},
		{"empty responses dir", []string{}, 1},
		{"gap and a stray file", []string{"001.json", "003.json", "notes.txt"}, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.files != nil {
				if err := os.Mkdir(filepath.Join(dir, "responses"), 0o755); err != nil {
					t.Fatalf("mkdir: %v", err)
				}
			}
			for _, f := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, "responses", f), []byte("{}"), 0o644); err != nil {
					t.Fatalf("seed %s: %v", f, err)
				}
			}
			got, err := NextResponse(dir)
			if err != nil {
				t.Fatalf("NextResponse: %v", err)
			}
			if got != tt.want {
				t.Errorf("NextResponse = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestNextResponseReportsAnUnreadableDir(t *testing.T) {
	dir := t.TempDir()
	// A regular file where the responses directory belongs makes
	// ReadDir fail with an error other than ErrNotExist.
	if err := os.WriteFile(filepath.Join(dir, "responses"), nil, 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := NextResponse(dir); err == nil {
		t.Fatal("NextResponse over a responses file: got nil error, want one")
	}
}

func TestWriteMissesThenReadMisses(t *testing.T) {
	dir := t.TempDir()
	misses := []Miss{
		{Method: "GET", PathQuery: "/ws/2/release/a?fmt=json"},
		{Method: "GET", PathQuery: "/ws/2/release?fmt=json&query=b"},
	}
	if err := WriteMisses(dir, misses); err != nil {
		t.Fatalf("WriteMisses: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "misses.json"))
	if err != nil {
		t.Fatalf("read misses.json: %v", err)
	}
	if !strings.Contains(string(raw), `"path_query": "/ws/2/release/a?fmt=json"`) {
		t.Errorf("misses.json does not carry the documented path_query key:\n%s", raw)
	}

	got, err := ReadMisses(dir)
	if err != nil {
		t.Fatalf("ReadMisses: %v", err)
	}
	if !slices.Equal(got, misses) {
		t.Errorf("ReadMisses = %v, want %v", got, misses)
	}
}

func TestWriteMissesWithNoneRemovesTheFile(t *testing.T) {
	dir := t.TempDir()
	if err := WriteMisses(dir, []Miss{{Method: "GET", PathQuery: "/x"}}); err != nil {
		t.Fatalf("seed WriteMisses: %v", err)
	}
	if err := WriteMisses(dir, nil); err != nil {
		t.Fatalf("WriteMisses(nil): %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "misses.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("misses.json after WriteMisses(nil): %v, want it gone", err)
	}
	// A second empty write finds nothing to remove and still succeeds.
	if err := WriteMisses(dir, nil); err != nil {
		t.Errorf("WriteMisses(nil) with no file: %v", err)
	}
}

func TestReadMisses(t *testing.T) {
	tests := []struct {
		name    string
		content *string // nil means no miss file
		want    []Miss
		wantErr bool
	}{
		{"absent", nil, nil, false},
		{"malformed", new(`[{"method":`), nil, true},
		{"one miss", new(`[{"method":"GET","path_query":"/y"}]`), []Miss{{Method: "GET", PathQuery: "/y"}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.content != nil {
				if err := os.WriteFile(filepath.Join(dir, "misses.json"), []byte(*tt.content), 0o644); err != nil {
					t.Fatalf("seed: %v", err)
				}
			}
			got, err := ReadMisses(dir)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ReadMisses err = %v, wantErr %v", err, tt.wantErr)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("ReadMisses = %v, want %v", got, tt.want)
			}
		})
	}
}

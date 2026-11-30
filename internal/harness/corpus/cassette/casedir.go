package cassette

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/glw907/dubplate/internal/atomicfile"
)

// responsesDir is the directory inside a case that holds its verbatim
// response bodies, one NNN.json file per logged request.
const responsesDir = "responses"

// missesFileName is the file a derivation leaves in a case directory
// when its replay saw a request the case log did not cover.
const missesFileName = "misses.json"

// Miss is one request a case's log did not cover: the method and
// canonical path and query the replay server received. Its JSON tags
// are the misses.json format documented in corpus/README.md.
type Miss struct {
	Method    string `json:"method"`
	PathQuery string `json:"path_query"`
}

// CreateCase prepares dir for a new case. It refuses a directory that
// already holds case.json, so a seed never drops an existing case's
// Input, Profile, EvalDate, or Expected, and it creates the responses
// directory a seed writes into. The refusal names the case.json path.
func CreateCase(dir string) error {
	path := filepath.Join(dir, caseFileName)
	_, err := os.Stat(path)
	switch {
	case err == nil:
		return fmt.Errorf("%s already exists; a seed never overwrites a case", path)
	case !errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("check existing case: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, responsesDir), 0o755); err != nil {
		return fmt.Errorf("create case dir: %w", err)
	}
	return nil
}

// WriteResponse writes body verbatim to response number n under dir,
// atomically and never re-encoded, so the file stays byte-identical to
// the wire response. It returns the name a [Request.Response] carries.
func WriteResponse(dir string, n int, body []byte) (string, error) {
	name := filepath.Join(responsesDir, fmt.Sprintf("%03d.json", n))
	if err := atomicfile.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
		return "", fmt.Errorf("write response %s: %w", name, err)
	}
	return name, nil
}

// ReadResponse returns the verbatim body of the response a
// [Request.Response] names, read from the case at dir. Like LoadCase's
// check, it refuses a name that escapes dir.
func ReadResponse(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open case dir: %w", err)
	}
	defer func() { _ = root.Close() }()
	body, err := root.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("read response %s: %w", name, err)
	}
	return body, nil
}

// listResponses returns the entries of dir's responses directory, and
// none when the case has no responses directory.
func listResponses(dir string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(filepath.Join(dir, responsesDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list responses: %w", err)
	}
	return entries, nil
}

// NextResponse returns one past the highest response number already
// under dir, or 1 when the case has no responses directory.
func NextResponse(dir string) (int, error) {
	entries, err := listResponses(dir)
	if err != nil {
		return 0, err
	}
	highest := 0
	for _, e := range entries {
		if n, convErr := strconv.Atoi(strings.TrimSuffix(e.Name(), ".json")); convErr == nil && n > highest {
			highest = n
		}
	}
	return highest + 1, nil
}

// WriteMisses records misses in dir's miss file atomically, or removes
// the file when misses is empty, so the file is present exactly when
// the case's latest derivation left a request unanswered.
func WriteMisses(dir string, misses []Miss) error {
	path := filepath.Join(dir, missesFileName)
	if len(misses) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove miss file: %w", err)
		}
		return nil
	}

	if err := writeJSON(path, misses); err != nil {
		return fmt.Errorf("write miss file: %w", err)
	}
	return nil
}

// ReadMisses decodes dir's miss file. A missing file reads as no
// misses, not an error.
func ReadMisses(dir string) ([]Miss, error) {
	data, err := os.ReadFile(filepath.Join(dir, missesFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read miss file: %w", err)
	}

	var misses []Miss
	if err := json.Unmarshal(data, &misses); err != nil {
		return nil, fmt.Errorf("parse miss file: %w", err)
	}
	return misses, nil
}

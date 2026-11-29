package unidecode

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/glw907/dubplate/internal/doctor"
)

// DoctorRows renders the unidecode row for the state directory
// stateDir, which is "" when the environment does not set it.
func DoctorRows(stateDir string) []doctor.Row {
	row := doctor.Row{Name: "unidecode"}
	row.Status, row.Failed = rowStatus(stateDir)
	return []doctor.Row{row}
}

// rowStatus renders the unidecode row for the state directory
// stateDir: "not checked" when stateDir is empty (the wall row already
// fails), "ok (<version>)" for a table [Parse] accepts, "missing: ..."
// when the read's error satisfies fs.ErrNotExist, and "invalid: ..."
// otherwise.
func rowStatus(stateDir string) (status string, failed bool) {
	if stateDir == "" {
		return "not checked", false
	}
	err := checkInstalled(stateDir)
	if err == nil {
		return fmt.Sprintf("ok (%s)", Version), false
	}
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Sprintf("missing: run dubplate-server %s", installVerb), true
	}
	return fmt.Sprintf("invalid: %s: run dubplate-server %s", err, installVerb), true
}

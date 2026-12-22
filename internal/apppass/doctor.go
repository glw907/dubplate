package apppass

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/glw907/dubplate/internal/doctor"
	"github.com/glw907/dubplate/internal/store"
)

// DoctorRows renders the app password addresses row and the app
// password key row.
//
// The addresses row says whether the admin's app password list counts
// the client addresses each app password signs in from. It counts them
// only when serve runs behind a trusted proxy, since in direct mode a
// proxy left untrusted would show every client as its one address.
// checked is false when doctor could not read serve's mode, which the
// row that reads the same configuration reports; trusted is whether
// serve runs behind a trusted proxy.
//
// The key row compares the key file under stateDir, "" when the
// environment does not set it, with the app passwords f counted. It
// never mints a key. It reads f only when doctor vouches for the store,
// since any other state leaves the app passwords uncounted.
func DoctorRows(checked, trusted bool, stateDir string, report store.Report, f Facts) []doctor.Row {
	addresses := doctor.Row{Name: "app password addresses"}
	switch {
	case !checked:
		addresses.Status = "not checked"
	case trusted:
		addresses.Status = "ok"
	default:
		addresses.Status = "warning: direct mode, so the admin's app password list counts no addresses; turn on trusted proxy to count them"
	}
	key := doctor.Row{Name: "app password key"}
	key.Status, key.Failed = keyStatus(stateDir, report, f)
	return []doctor.Row{addresses, key}
}

// keyStatus words the app password key row. A key file serve would
// refuse fails the row whatever the store holds. A missing one fails it
// only when app passwords exist, since serve mints the first key.
func keyStatus(stateDir string, report store.Report, f Facts) (status string, failed bool) {
	if stateDir == "" {
		return "not checked", false
	}
	raw, err := readKey(filepath.Join(stateDir, keyFile))
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		// The row names the file already, so a path error gives its
		// cause alone.
		if pe, ok := errors.AsType[*fs.PathError](err); ok {
			err = pe.Err
		}
		return fmt.Sprintf("%s: %v", keyFile, err), true
	}
	if !report.State.Vouches() {
		return "not checked", false
	}

	// With no key, every app password is stranded, whatever sealed it.
	var stranded int
	sum := sha256.Sum256(raw)
	for keyID, n := range f.live {
		if missing || keyID != [8]byte(sum[:8]) {
			stranded += n
		}
	}
	noun, verb := "app passwords", "are"
	if stranded == 1 {
		noun, verb = "app password", "is"
	}
	switch {
	case stranded == 0:
		return "ok", false
	case missing:
		return fmt.Sprintf("%s is missing; serve will mint a new key, and %d %s will stop working", keyFile, stranded, noun), true
	default:
		return fmt.Sprintf("%d %s %s sealed under another key; %s was replaced", stranded, noun, verb, keyFile), true
	}
}

package pictures

import (
	"fmt"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/doctor"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/tokens"
)

// switchLists maps each source switch list's key to the sources it may
// name, the closed set of its setting.
var switchLists = map[string][]string{
	coverSourcesSetting.Key: coverSourcesSetting.Values,
	photoSourcesSetting.Key: photoSourcesSetting.Values,
}

// A TokenCheck refines doctor's rows for the two source switch lists,
// DUBPLATE_PICTURES_COVER_SOURCES and DUBPLATE_PICTURES_PHOTO_SOURCES,
// with the state of each source's token. It adds no row of its own: a
// fault belongs to the setting that turns the source on.
type TokenCheck struct {
	leaf tokens.Store
	// on maps each switch list's key to the sources it turns on. It is
	// nil when the lists in force are unknown.
	on map[string][]string
}

// CheckTokens reads which sources the switch lists turn on, from the
// settings in force as report and the settings facts f its inspection
// read give them, the way [settings.DoctorRows] reads them, and the
// tokens leaf of environ's state directory. A store doctor does not
// vouch for, or a refused switch list, leaves the lists unknown, and
// then only a token file's mode is checked.
func CheckTokens(environ []string, reg *config.Registry, report store.Report, f settings.Facts) TokenCheck {
	stateDir, _ := config.Lookup(environ, config.StateDirKey)
	c := TokenCheck{leaf: tokens.Leaf(stateDir)}
	facts, ok := settings.SeedFacts(report, f)
	if !report.State.Vouches() || !ok {
		return c
	}
	ev := settings.EvaluateFacts(reg, environ, facts)
	on := map[string][]string{}
	for _, o := range ev.Outcomes {
		if _, listed := switchLists[o.Key]; !listed {
			continue
		}
		if o.Err != nil {
			return c
		}
		on[o.Key] = strings.Split(o.Value, ",")
	}
	if len(on) == len(switchLists) {
		c.on = on
	}
	return c
}

// Refine returns row with each token fault its switch list owns added
// to its status, failing it: a source the list turns on with no token
// saved, and a token file of a source the list may name that anyone but
// the server may read. A source on with its token saved says so. Every
// other row is returned as is. No status carries a token.
func (c TokenCheck) Refine(row doctor.Row) doctor.Row {
	names, listed := switchLists[row.Name]
	if !listed {
		return row
	}
	for _, name := range tokens.Sources() {
		if !slices.Contains(names, name) {
			continue
		}
		mode, set, err := c.leaf.Mode(name)
		on := slices.Contains(c.on[row.Name], name)
		var note string
		switch {
		case err != nil:
			note, row.Failed = name+" token unreadable: "+err.Error(), true
		case set && mode != tokens.FileMode:
			note, row.Failed = fmt.Sprintf("%s token file mode %#o, want %#o", name, mode, tokens.FileMode), true
		case on && !set:
			note, row.Failed = name+" is on but has no token: set it up on Covers and photos", true
		case on:
			note = name + " token set"
		}
		if note != "" {
			row.Status += "; " + note
		}
	}
	return row
}

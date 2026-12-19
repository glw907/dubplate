package apppass

import "github.com/glw907/dubplate/internal/doctor"

// DoctorRows reports whether the admin's app password list counts the
// client addresses each app password signs in from. It counts them only
// when serve runs behind a trusted proxy, since in direct mode a proxy
// left untrusted would show every client as its one address. checked
// is false when doctor could not read serve's mode, which the row that
// reads the same configuration reports; trusted is whether serve runs
// behind a trusted proxy.
func DoctorRows(checked, trusted bool) []doctor.Row {
	row := doctor.Row{Name: "app password addresses"}
	switch {
	case !checked:
		row.Status = "not checked"
	case trusted:
		row.Status = "ok"
	default:
		row.Status = "warning: direct mode, so the admin's app password list counts no addresses; turn on trusted proxy to count them"
	}
	return []doctor.Row{row}
}

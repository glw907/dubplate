package apppass

import "github.com/glw907/dubplate/internal/doctor"

// DoctorRows reports whether the admin's app password list counts the
// client addresses each app password signs in from. It counts them only
// when serve runs behind a trusted proxy, since in direct mode a proxy
// left untrusted would show every client as its one address. trusted is
// whether serve does; err is why doctor could not tell, which the row
// leaves to the row that reads the same configuration.
func DoctorRows(trusted bool, err error) []doctor.Row {
	row := doctor.Row{Name: "app password addresses"}
	switch {
	case err != nil:
		row.Status = "not checked"
	case trusted:
		row.Status = "ok"
	default:
		row.Status = "warning: direct mode, so the admin's app password list counts no addresses; turn on trusted proxy to count them"
	}
	return []doctor.Row{row}
}

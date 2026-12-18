package apppass

import "github.com/glw907/dubplate/internal/config"

// CapSetting is DUBPLATE_APP_PASSWORD_CAP: how many live app passwords
// a member with no cap of their own may hold. Ten covers a phone,
// a tablet, and a desktop for each of a few apps.
var CapSetting = config.Setting{
	Key:         "DUBPLATE_APP_PASSWORD_CAP",
	Kind:        config.KindInt,
	Default:     "10",
	Form:        "an integer count from 1 to 100, for example 10",
	Apply:       config.ApplyNextOperation,
	Floor:       "1",
	Ceiling:     "100",
	Description: "how many app passwords a member may hold at once",
	Sensitivity: config.NotSensitive,
}

// Register adds [CapSetting] to reg.
func Register(reg *config.Registry) {
	reg.AddSetting(CapSetting)
}

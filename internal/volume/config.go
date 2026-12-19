package volume

import "github.com/glw907/dubplate/internal/config"

// NoticeFloorSetting is DUBPLATE_VOLUME_NOTICE_FLOOR: the fewest
// distinct tracks in 24 hours past which the admins hear of a member's
// streaming. The line is this or half the library's tracks, whichever
// is larger, so a small library does not send a notice for one album.
var NoticeFloorSetting = config.Setting{
	Key:         "DUBPLATE_VOLUME_NOTICE_FLOOR",
	Kind:        config.KindInt,
	Default:     "1000",
	Form:        "an integer count of tracks from 1 to 1000000, for example 1000",
	Apply:       config.ApplyNextOperation,
	Floor:       "1",
	Ceiling:     "1000000",
	Description: "tell the admins when a member streams more tracks in a day than this",
	Sensitivity: config.NotSensitive,
}

// Register adds [NoticeFloorSetting] to reg.
func Register(reg *config.Registry) {
	reg.AddSetting(NoticeFloorSetting)
}

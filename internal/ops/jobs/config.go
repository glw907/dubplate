package jobs

import (
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/settings"
)

// jobRetentionSetting is DUBPLATE_JOB_RETENTION: how long a finished
// job record survives past its own kind's newest succeeded record.
var jobRetentionSetting = config.Setting{
	Key:         "DUBPLATE_JOB_RETENTION",
	Kind:        config.KindDuration,
	Default:     "2160h",
	Form:        "a Go duration string, for example 2160h",
	Apply:       config.ApplyNextOperation,
	Floor:       "24h",
	Ceiling:     "87600h",
	Description: "how long a finished job record is kept",
	Sensitivity: config.NotSensitive,
}

// Register adds the job runner's one setting to reg.
func Register(reg *config.Registry) {
	reg.AddSetting(jobRetentionSetting)
}

// RetentionFrom returns the [Config.Retention] reader of
// DUBPLATE_JOB_RETENTION through acc.
func RetentionFrom(acc *settings.Accessor) settings.Reader[time.Duration] {
	return acc.DurationReader(jobRetentionSetting)
}

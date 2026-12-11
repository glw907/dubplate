package jobs

import (
	"time"

	"github.com/glw907/dubplate/internal/backup"
	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/pictures"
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

// BackupConfigFrom builds the backup job's configuration from cfg and
// acc: the flag and the remote through the integration class, the
// library root through its owned wall row, the pictures leaf under the
// state directory, and the policy through acc.
func BackupConfigFrom(cfg *config.Config, acc *settings.Accessor) BackupConfig {
	return BackupConfig{
		Enabled:     cfg.IntegrationEnabled(backup.Class.Name),
		Remote:      cfg.IntegrationValue(backup.Class.Name, backup.RemoteKey),
		LibraryRoot: cfg.LibraryRoot,
		PicturesDir: pictures.Dir(cfg.StateDir),
		Policy:      backup.PolicyFrom(acc),
	}
}

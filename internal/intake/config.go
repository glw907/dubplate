package intake

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/settings"
)

// StagingKey names the owned wall row holding the staging directory.
const StagingKey = "DUBPLATE_STAGING_DIR"

// stagingRow declares DUBPLATE_STAGING_DIR: the directory on the music
// volume where an upload stages until admission moves it. It is
// required and has no default, since a path a stranger's volume
// layout decides is no place for one.
var stagingRow = config.KeyDecl{
	Key:         StagingKey,
	Description: "the directory on the music volume where uploads stage before admission",
	Sensitivity: config.Sensitive,
}

// The retired names the staging row replaces: uploads stage in one
// directory and no trigger file is kept.
const (
	retiredUploadsKey = "DUBPLATE_UPLOADS_DIR"
	retiredTriggerKey = "DUBPLATE_TRIGGER_DIR"
	retiredIntakeNote = "superseded by " + StagingKey + ": uploads stage in one directory on the music volume"
)

// maxAlbumBytesCeiling is DUBPLATE_INTAKE_MAX_ALBUM_BYTES's ceiling,
// 16 GiB, which also bounds tusd's MaxSize.
const maxAlbumBytesCeiling = 16 << 30

// The intake limits. Each is store-homed and read at the next operation
// unless noted, so a raised cap reaches the next create without a
// restart. Each comment records the key's basis. A setting always
// carries a default, so the group cap's "unset" is zero.
var (
	// A 79.8-minute 24-bit/192 kHz stereo album is about 5.5 GB raw
	// and about 3.3 GB at a typical 0.6 FLAC ratio, so the default
	// admits it. The floor is 100 MiB, the ceiling 16 GiB.
	maxAlbumBytesSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_MAX_ALBUM_BYTES",
		Kind:        config.KindInt,
		Default:     "4294967296",
		Form:        "an integer byte count from 104857600 to " + strconv.Itoa(maxAlbumBytesCeiling) + ", for example 4294967296",
		Apply:       config.ApplyNextOperation,
		Floor:       "104857600",
		Ceiling:     strconv.Itoa(maxAlbumBytesCeiling),
		Description: "the largest total size of one album upload",
		Sensitivity: config.NotSensitive,
	}

	// A multi-disc box set plus scans. The ceiling, 2000, bounds the
	// entries one ZIP may hold.
	maxFilesSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_MAX_FILES",
		Kind:        config.KindInt,
		Default:     "500",
		Form:        "an integer count from 1 to 2000, for example 500",
		Apply:       config.ApplyNextOperation,
		Floor:       "1",
		Ceiling:     "2000",
		Description: "the most files one upload may hold",
		Sensitivity: config.NotSensitive,
	}

	// Album, disc, and scan subfolders with margin.
	maxPathDepthSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_MAX_PATH_DEPTH",
		Kind:        config.KindInt,
		Default:     "8",
		Form:        "an integer count from 1 to 32, for example 8",
		Apply:       config.ApplyNextOperation,
		Floor:       "1",
		Ceiling:     "32",
		Description: "the deepest folder nesting one upload may use",
		Sensitivity: config.NotSensitive,
	}

	// 1 MiB, below FLAC's 24-bit metadata block length (16777215
	// bytes), which is the ceiling.
	maxTagBytesSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_MAX_TAG_BYTES",
		Kind:        config.KindInt,
		Default:     "1048576",
		Form:        "an integer byte count from 4096 to 16777215, for example 1048576",
		Apply:       config.ApplyNextOperation,
		Floor:       "4096",
		Ceiling:     "16777215",
		Description: "the largest tag block one file may carry",
		Sensitivity: config.NotSensitive,
	}

	// 8 MiB, below the same FLAC block length, so the cap bounds
	// something.
	maxPictureBytesSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_MAX_PICTURE_BYTES",
		Kind:        config.KindInt,
		Default:     "8388608",
		Form:        "an integer byte count from 65536 to 16777215, for example 8388608",
		Apply:       config.ApplyNextOperation,
		Floor:       "65536",
		Ceiling:     "16777215",
		Description: "the largest embedded picture one file may carry",
		Sensitivity: config.NotSensitive,
	}

	// CD quality or better (the product copy's first section). The
	// floor is the default: no setting admits less than CD.
	minSampleRateSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_MIN_SAMPLE_RATE",
		Kind:        config.KindInt,
		Default:     "44100",
		Form:        "an integer rate in hertz from 44100 to 192000, for example 44100",
		Apply:       config.ApplyNextOperation,
		Floor:       "44100",
		Ceiling:     "192000",
		Description: "the lowest sample rate an upload may have",
		Sensitivity: config.NotSensitive,
	}

	// CD quality or better. The ceiling is 24, the deepest sample the
	// FLAC decoder hashes.
	minBitsPerSampleSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_MIN_BITS_PER_SAMPLE",
		Kind:        config.KindInt,
		Default:     "16",
		Form:        "an integer depth from 16 to 24, for example 16",
		Apply:       config.ApplyNextOperation,
		Floor:       "16",
		Ceiling:     "24",
		Description: "the lowest bit depth an upload may have",
		Sensitivity: config.NotSensitive,
	}

	sessionsPerMemberSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_SESSIONS_PER_MEMBER",
		Kind:        config.KindInt,
		Default:     "3",
		Form:        "an integer count from 1 to 20, for example 3",
		Apply:       config.ApplyNextOperation,
		Floor:       "1",
		Ceiling:     "20",
		Description: "how many uploads one member may have open at once",
		Sensitivity: config.NotSensitive,
	}

	// 5 GiB holds one maximum-size album's tag-write copies. Sensitive on the reasoning the backup floors
	// carry: a stale session should not lower a protective floor
	// without re-authentication and a notice.
	freeSpaceFloorSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_FREE_SPACE_FLOOR",
		Kind:        config.KindInt,
		Default:     "5368709120",
		Form:        "an integer byte count from 1073741824 to 1099511627776, for example 5368709120",
		Apply:       config.ApplyNextOperation,
		Floor:       "1073741824",
		Ceiling:     "1099511627776",
		Description: "the free space on the music volume uploads must leave untouched",
		Sensitivity: config.Sensitive,
	}

	// Zero means no group cap; the ceiling is 2^60.
	groupQuotaBytesSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_GROUP_QUOTA_BYTES",
		Kind:        config.KindInt,
		Default:     "0",
		Form:        "an integer byte count from 0 to 1152921504606846976, where 0 means no group cap",
		Apply:       config.ApplyNextOperation,
		Floor:       "0",
		Ceiling:     "1152921504606846976",
		Description: "the most the group may have uploaded and not yet admitted",
		Sensitivity: config.NotSensitive,
	}

	// A weekend away from a slow residential upload, plus margin.
	resumeWindowSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_RESUME_WINDOW",
		Kind:        config.KindDuration,
		Default:     "168h",
		Form:        "a Go duration string from 1h to 720h, for example 168h",
		Apply:       config.ApplyNextOperation,
		Floor:       "1h",
		Ceiling:     "720h",
		Description: "how long an interrupted upload may wait to resume",
		Sensitivity: config.NotSensitive,
	}

	// Long enough to add a release to MusicBrainz and come back.
	holdSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_HOLD",
		Kind:        config.KindDuration,
		Default:     "168h",
		Form:        "a Go duration string from 24h to 720h, for example 168h",
		Apply:       config.ApplyNextOperation,
		Floor:       "24h",
		Ceiling:     "720h",
		Description: "how long a held upload waits before it expires",
		Sensitivity: config.NotSensitive,
	}

	// Thirty minutes, an allowance not yet measured against the gate's
	// decode throughput.
	stallAfterSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_STALL_AFTER",
		Kind:        config.KindDuration,
		Default:     "30m",
		Form:        "a Go duration string from 5m to 24h, for example 30m",
		Apply:       config.ApplyNextOperation,
		Floor:       "5m",
		Ceiling:     "24h",
		Description: "how long a check may run before the admins are told it has stalled",
		Sensitivity: config.NotSensitive,
	}

	// The interval is read once when the sweep starts, so a change
	// waits for a restart. The default leaves the stall rule's margin
	// a multiple of the interval.
	sweepIntervalSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_SWEEP_INTERVAL",
		Kind:        config.KindDuration,
		Default:     "10m",
		Form:        "a Go duration string from 1m to 1h, for example 10m",
		Apply:       config.ApplyRestart,
		Floor:       "1m",
		Ceiling:     "1h",
		Description: "how often the server sweeps uploads for stalls and expiries",
		Sensitivity: config.NotSensitive,
	}

	// Off, so a library takes an album with tracks missing only when an
	// admin says it does (record 0078).
	acceptIncompleteSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_ACCEPT_INCOMPLETE",
		Kind:        config.KindBool,
		Default:     "false",
		Form:        "true or false",
		Apply:       config.ApplyNextOperation,
		Description: "whether this library takes an album with tracks missing",
		Sensitivity: config.NotSensitive,
	}

	// One worker, so a decode never starves the requests that share
	// the process. The worker pool is sized once at start.
	checkWorkersSetting = config.Setting{
		Key:         "DUBPLATE_INTAKE_CHECK_WORKERS",
		Kind:        config.KindInt,
		Default:     "1",
		Form:        "an integer count from 1 to 8, for example 1",
		Apply:       config.ApplyRestart,
		Floor:       "1",
		Ceiling:     "8",
		Description: "how many uploads the server checks at once",
		Sensitivity: config.NotSensitive,
	}
)

// formatAllowlistThreshold is DUBPLATE_INTAKE_FORMAT_ALLOWLIST:
// the formats an upload may carry, comma-separated, flac alone by
// default. The registry has no list kind and a string setting takes
// only a closed value set, so it registers as a KindString threshold,
// and its consumer splits and validates it against the formats tagio
// supports.
var formatAllowlistThreshold = config.Threshold{
	Key:         "DUBPLATE_INTAKE_FORMAT_ALLOWLIST",
	Kind:        config.KindString,
	Default:     "flac",
	Form:        "a comma-separated list of formats, for example flac",
	Description: "the audio formats an upload may carry, comma-separated",
	Sensitivity: config.NotSensitive,
}

// Register adds the intake configuration to reg: the
// staging wall row, the two names it retires as superseded rows, the
// sixteen settings, and the format allowlist. Call it once per
// registry: a name registered twice panics.
func Register(reg *config.Registry) {
	reg.AddWallRow(stagingRow)
	reg.AddSuperseded(retiredUploadsKey, retiredIntakeNote)
	reg.AddSuperseded(retiredTriggerKey, retiredIntakeNote)
	for _, s := range []config.Setting{
		maxAlbumBytesSetting,
		maxFilesSetting,
		maxPathDepthSetting,
		maxTagBytesSetting,
		maxPictureBytesSetting,
		minSampleRateSetting,
		minBitsPerSampleSetting,
		sessionsPerMemberSetting,
		freeSpaceFloorSetting,
		groupQuotaBytesSetting,
		resumeWindowSetting,
		holdSetting,
		stallAfterSetting,
		sweepIntervalSetting,
		checkWorkersSetting,
		acceptIncompleteSetting,
	} {
		reg.AddSetting(s)
	}
	reg.AddThreshold(formatAllowlistThreshold)
}

// Allowlist reads DUBPLATE_INTAKE_FORMAT_ALLOWLIST from environ as
// its comma-separated format names, refusing an entry, an empty one
// among them, that names no row of the gate's format table or a format
// tagio does not read: serve would otherwise accept uploads it cannot
// check, or render bad_extension's wording with no format in it.
func Allowlist(environ []string) ([]string, error) {
	value, err := formatAllowlistThreshold.Text(environ)
	if err != nil {
		return nil, err
	}
	names := strings.Split(value, ",")
	for i := range names {
		names[i] = strings.TrimSpace(names[i])
		format, ok := gate.LookupFormat(names[i])
		if !ok || !slices.Contains(tagio.SupportedFormats(), format) {
			return nil, fmt.Errorf("%s: %q names no format this server can check", formatAllowlistThreshold.Key, names[i])
		}
	}
	return names, nil
}

// Settings are the intake settings in force. The limits, the sweep's
// windows, and the free-space floor are read at each use, so a raised
// cap reaches the next create; the sweep interval and the worker count
// are read once by [SettingsFrom], so a change to either waits for a
// restart.
type Settings struct {
	limits        settings.Reader[limits]
	windows       settings.Reader[windows]
	floor         settings.Reader[int64]
	sweepInterval time.Duration
	checkWorkers  int
}

// SettingsFrom returns the intake settings read through acc. allowlist
// is the environment's format bound, which no setting changes. It reads
// the sweep interval and the worker count now, and refuses when either
// read fails.
func SettingsFrom(ctx context.Context, acc *settings.Accessor, allowlist []string) (Settings, error) {
	interval, err := acc.Duration(ctx, sweepIntervalSetting)
	if err != nil {
		return Settings{}, err
	}
	workers, err := acc.Int(ctx, checkWorkersSetting)
	if err != nil {
		return Settings{}, err
	}
	return Settings{
		limits:        limitsFrom(acc, allowlist),
		windows:       windowsFrom(acc),
		floor:         freeSpaceFloor(acc),
		sweepInterval: interval,
		checkWorkers:  workers,
	}, nil
}

// windowsFrom reads the sweep's windows in force through acc at each
// call. The first failed read fails the call naming its key.
func windowsFrom(acc *settings.Accessor) settings.Reader[windows] {
	return func(ctx context.Context) (windows, error) {
		var failed error
		read := func(s config.Setting) time.Duration {
			d, err := acc.Duration(ctx, s)
			if failed == nil {
				failed = err
			}
			return d
		}
		w := windows{
			resume:     read(resumeWindowSetting),
			hold:       read(holdSetting),
			stallAfter: read(stallAfterSetting),
		}
		return w, failed
	}
}

// limitsFrom reads the intake limits in force through acc at each call.
// The first failed read fails the call naming its key, and no limit
// falls back to a default.
func limitsFrom(acc *settings.Accessor, allowlist []string) settings.Reader[limits] {
	return func(ctx context.Context) (limits, error) {
		var failed error
		count := func(s config.Setting) int {
			n, err := acc.Int(ctx, s)
			if failed == nil {
				failed = err
			}
			return n
		}
		lim := limits{
			policy: gate.Policy{
				MaxAlbumBytes:    int64(count(maxAlbumBytesSetting)),
				MaxFiles:         count(maxFilesSetting),
				MaxPathDepth:     count(maxPathDepthSetting),
				MaxTagBytes:      int64(count(maxTagBytesSetting)),
				MaxPictureBytes:  int64(count(maxPictureBytesSetting)),
				MinSampleRate:    count(minSampleRateSetting),
				MinBitsPerSample: count(minBitsPerSampleSetting),
				Allowlist:        allowlist,
			},
			sessionsPerMember: count(sessionsPerMemberSetting),
			groupQuotaBytes:   int64(count(groupQuotaBytesSetting)),
			freeSpaceFloor:    int64(count(freeSpaceFloorSetting)),
		}
		accepts, err := acc.Bool(ctx, acceptIncompleteSetting)
		if failed == nil {
			failed = err
		}
		lim.policy.AcceptIncomplete = accepts
		return lim, failed
	}
}

// freeSpaceFloor reads DUBPLATE_INTAKE_FREE_SPACE_FLOOR in force through
// acc at each call.
func freeSpaceFloor(acc *settings.Accessor) settings.Reader[int64] {
	return func(ctx context.Context) (int64, error) {
		n, err := acc.Int(ctx, freeSpaceFloorSetting)
		return int64(n), err
	}
}

// ValidateStaging refuses a staging directory and a library root that
// overlap, in either direction or as one path. The library tree is what
// backup syncs and restore refuses to fill, so a partial upload inside
// it would be backed up and skew the sync guard's count.
//
// Both paths must be absolute: filepath.Rel fails on a mixed pair, and
// a relative path is not one directory until the working directory
// says so. The comparison is lexical on cleaned paths and never resolves
// symlinks: EvalSymlinks fails on a path that does not exist, and a
// fresh box must still load its configuration so doctor can report the
// absence. The startup check compares the resolved paths once both
// exist. The error is keyed by the staging row, so doctor prints it
// there.
func ValidateStaging(cfg *config.Config) error {
	staging := filepath.Clean(cfg.WallValue(StagingKey))
	library := filepath.Clean(cfg.LibraryRoot)
	if !filepath.IsAbs(staging) || !filepath.IsAbs(library) {
		return &config.KeyError{Key: StagingKey, Reason: fmt.Sprintf(
			"%s and DUBPLATE_LIBRARY_ROOT %s must both be absolute paths, so the overlap check can compare them", staging, library)}
	}
	if contains(staging, library) || contains(library, staging) {
		return &config.KeyError{Key: StagingKey, Reason: fmt.Sprintf(
			"%s and DUBPLATE_LIBRARY_ROOT %s overlap; staging and the library root must be separate directories", staging, library)}
	}
	return nil
}

// contains reports whether path is dir or lies inside it, lexically.
func contains(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

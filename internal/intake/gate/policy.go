package gate

import (
	"path"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/reject"
)

// Policy is the live limits a check runs under, read once per submission.
type Policy struct {
	MaxAlbumBytes    int64
	MaxFiles         int
	MaxPathDepth     int
	MaxTagBytes      int64
	MaxPictureBytes  int64
	MinSampleRate    int
	MinBitsPerSample int

	// Allowlist names the formats this submission admits: the
	// DUBPLATE_INTAKE_FORMAT_ALLOWLIST bound intersected with its
	// collection's admission_format_allowlist when that is set. Every name
	// has a row in the format table.
	Allowlist []string
}

// formatRow ties one configured format name to the tagio format that reads
// it and the file extensions that name it, lowercase with the dot.
type formatRow struct {
	Name       string
	Format     tagio.Format
	Extensions []string
}

// formats is the format table, one row per name the allowlist may hold.
var formats = []formatRow{
	{Name: "flac", Format: tagio.FormatFLAC, Extensions: []string{".flac"}},
}

// LookupFormat returns the tagio format that reads a configured format
// name, and false when the table holds no row for it.
func LookupFormat(name string) (tagio.Format, bool) {
	row, ok := formatNamed(name)
	return row.Format, ok
}

func formatNamed(name string) (formatRow, bool) {
	for _, row := range formats {
		if row.Name == name {
			return row, true
		}
	}
	return formatRow{}, false
}

// audioExtensions are the music extensions the format table does not
// carry, lowercase with the dot, so an MP3 answers bad_extension where it
// would otherwise ride along as an extra.
var audioExtensions = []string{".mp3", ".m4a", ".ogg", ".opus", ".wav", ".aiff"}

// IsAudio reports whether a member's path names a music file by its
// extension, a format the library keeps or not. A file it refuses is an
// extra, which rides along with an album.
func IsAudio(name string) bool {
	return isAudioExt(extension(name))
}

// isAudioExt reports whether ext names a music format, kept or not.
func isAudioExt(ext string) bool {
	return slices.Contains(audioExtensions, ext) || slices.ContainsFunc(formats, func(row formatRow) bool {
		return slices.Contains(row.Extensions, ext)
	})
}

// admitted returns the allowlisted format row ext names, and false when no
// row in the policy's allowlist carries it.
func (p Policy) admitted(ext string) (formatRow, bool) {
	for _, name := range p.Allowlist {
		if row, ok := formatNamed(name); ok && slices.Contains(row.Extensions, ext) {
			return row, true
		}
	}
	return formatRow{}, false
}

// extension is a member path's extension, lowercase with the dot.
func extension(name string) string {
	return strings.ToLower(path.Ext(name))
}

// FileReason is one file's refusal or warning: the path as the member sent
// it, in bytes because it need not be valid UTF-8, and the reason it drew.
type FileReason struct {
	Path   []byte
	Reason reject.Reason
}

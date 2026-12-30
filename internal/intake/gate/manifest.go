package gate

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/reject"
)

// Manifest is what a member declares when creating a submission, before a
// byte is sent.
type Manifest struct {
	Unit      Unit
	Container Container
	// Source is the member's answer to where the music came from.
	Source string
	Files  []ManifestFile
}

// ManifestFile is one declared file: the member's relative path, which need
// not be valid UTF-8, and its size in bytes.
type ManifestFile struct {
	Path string
	Size int64
}

// Rejects is every reason a manifest fails: the submission-level reasons,
// and one reason per failing file. A manifest with neither passes.
type Rejects struct {
	Submission []reject.Reason
	Files      []FileReason
}

// FileReason is one file's refusal or warning: the path as the member sent
// it, empty for a warning about the whole album, and the reason it drew.
type FileReason struct {
	Path   string
	Reason reject.Reason
}

// The two faults a client makes, which intake answers as a malformed
// request rather than as a reject reason.
var (
	// ErrMalformedManifest is a negative size, a duplicate path, or paths
	// that total more than [maxPathBytes].
	ErrMalformedManifest = errors.New("malformed manifest")
	// ErrExtraInTracks is a separate-tracks manifest that names a file
	// without an audio extension: the page leaves extras out, so a client
	// that sends one is at fault.
	ErrExtraInTracks = errors.New("separate tracks keep audio files only")
)

// maxPathBytes caps the bytes, as sent, that a manifest's paths may total,
// and separately the names in a ZIP. An answer about an upload repeats its
// paths, and JSON can write one byte in six, so the cap bounds what they add
// to the answer. The names a member enters for a track are not counted.
const maxPathBytes = 512 << 10

// sources are the answers to where the music came from, as the
// submissions.source column stores them.
var sources = []string{"bought", "cd", "vinyl", "free_download", "own_recording", "gift", "other"}

// CheckManifest runs the checks that need no bytes against m, collecting
// every reason rather than stopping at the first. It returns an error, and
// no reasons, for a manifest that is malformed rather than refused.
//
// A file's reason is the first of: unsafe_path for a name [fsys.ValidPath]
// refuses, path_too_deep, unsafe_path for a path under another file's name
// whichever the manifest lists first, then, for loose files, bad_extension.
// Extras count toward the album's size.
func CheckManifest(m Manifest, p Policy) (Rejects, error) {
	// This runs first and names no path, because the errors below repeat one
	// and only the total bounds its length.
	pathBytes := 0
	for _, f := range m.Files {
		pathBytes += len(f.Path)
	}
	if pathBytes > maxPathBytes {
		return Rejects{}, fmt.Errorf("%w: the paths total %d bytes, over the cap of %d",
			ErrMalformedManifest, pathBytes, maxPathBytes)
	}

	files := newFileSet(len(m.Files))
	for _, f := range m.Files {
		switch {
		case f.Size < 0:
			return Rejects{}, fmt.Errorf("%w: %q has a negative size", ErrMalformedManifest, f.Path)
		case files.has(f.Path):
			return Rejects{}, fmt.Errorf("%w: %q appears twice", ErrMalformedManifest, f.Path)
		case m.Unit == UnitTrack && m.Container == ContainerFiles && !isAudioExt(extension(f.Path)):
			return Rejects{}, fmt.Errorf("%w: %q", ErrExtraInTracks, f.Path)
		}
		files.add(f.Path)
	}

	var r Rejects
	var total int64
	tooLarge, audio := false, 0
	for _, f := range m.Files {
		ext := extension(f.Path)
		if reason, bad := p.pathFault(f.Path, ext, m.Container, files); bad {
			r.Files = append(r.Files, FileReason{Path: f.Path, Reason: reason})
		}
		if isAudioExt(ext) {
			audio++
		}
		// Compare against the room left, so a sum past int64 cannot wrap.
		switch {
		case tooLarge:
		case f.Size > p.MaxAlbumBytes-total:
			tooLarge = true
		default:
			total += f.Size
		}
	}

	if len(m.Files) > p.MaxFiles {
		r.Submission = append(r.Submission, reject.Of(reject.TooManyFiles))
	}
	if tooLarge {
		r.Submission = append(r.Submission, reject.Of(reject.TooLarge))
	}
	hasAudio := audio > 0
	if m.Container == ContainerZip {
		hasAudio = len(m.Files) == 1 && extension(m.Files[0].Path) == ".zip"
	}
	if !hasAudio {
		r.Submission = append(r.Submission, reject.Of(reject.NoAudio))
	}
	if !slices.Contains(sources, m.Source) {
		r.Submission = append(r.Submission, reject.Of(reject.MissingSource))
	}
	return r, nil
}

// pathFault returns the reason a path is refused, and false when it
// passes. The path is a declared one or a ZIP member's, a directory's with
// its trailing slash cut, and files is every file declared beside it or
// held by the ZIP. A path under another file's name is refused, never the
// shorter file. Only loose files meet the extension check, so a ZIP and
// its members pass [ContainerZip].
func (p Policy) pathFault(name, ext string, c Container, files fileSet) (reject.Reason, bool) {
	switch {
	case !fsys.ValidPath(name):
		return reject.Of(reject.UnsafePath), true
	case strings.Count(name, "/")+1 > p.MaxPathDepth:
		return reject.Of(reject.PathTooDeep), true
	case files.underFile(name):
		return reject.Of(reject.UnsafePath), true
	case c == ContainerFiles && isAudioExt(ext):
		if _, ok := p.admitted(ext); !ok {
			return reject.BadExtensionFor(p.Allowlist), true
		}
	}
	return reject.Reason{}, false
}

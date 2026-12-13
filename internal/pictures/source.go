package pictures

import (
	"context"
	"errors"
	"log/slog"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/intake"
)

// A kind is what a walk looks for: an album's cover or an artist's
// photo.
type kind int

const (
	kindCover kind = iota
	kindPhoto
)

// A mode says how far an adapter may go to find a picture. In modeWalk
// it follows only ids MusicBrainz linked; in modePicker, a member's
// search, it may also search by name.
type mode int

const (
	modeWalk mode = iota
	modePicker
)

// A target is what a source looks a picture up by. A cover's target
// holds the release's ids and the album's own staged files; a photo's
// holds the artist's stored links and name. Every field but the staged
// paths is outside input: MusicBrainz's text or a member's.
type target struct {
	kind kind

	// releaseID is the MusicBrainz release, empty for an unlisted album.
	releaseID string
	// barcode and discogsIDs are the release's barcode and its Discogs
	// release ids, empty when the probe stored none.
	barcode    string
	discogsIDs []string
	// extras and audio are the album's kept extra files and its first
	// kept audio file, which the files source reads.
	extras []intake.StagedFile
	audio  string

	// links are the artist's stored MusicBrainz URL relations, and name
	// the credited or entered name.
	links []musicbrainz.ArtistLink
	name  string
}

// A candidate is one image a source answered, as it answered it, with
// the credit, license, and page the stored picture keeps. sourceURL is
// empty or an https address.
type candidate struct {
	data      []byte
	credit    string
	license   string
	sourceURL string
}

// A source finds pictures for a target. It answers candidates, nil for
// a clean nothing, or an error for a failure. A timeout, a transport
// error, a 5xx, and a 429 are failures, never a clean nothing, so a walk
// can tell a source with no image from one that didn't answer.
type source interface {
	find(ctx context.Context, t target, m mode) ([]candidate, error)
}

// errSourceFailed is a source's answer that is neither a picture nor a
// clean nothing.
var errSourceFailed = errors.New("the source did not answer cleanly")

// sourceDeps is what an adapter is built from: the process's one
// fetcher, the source's saved token values, nil for a source that takes
// none, and the log.
type sourceDeps struct {
	fetch  *fetcher
	values map[string]string
	log    *slog.Logger
}

// adapters builds each source by its settings name. Each adapter's
// constructor sits in its own file, so a source's task changes that
// file alone.
var adapters = map[string]func(sourceDeps) source{
	"files":             newFiles,
	"cover_art_archive": newCAA,
	"wikimedia_commons": newCommons,
	"discogs":           newDiscogs,
	"deezer":            newDeezer,
	"spotify":           newSpotify,
}

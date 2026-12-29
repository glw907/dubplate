package intake

import (
	"context"
	"errors"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
)

// errReleaseTaken refuses a repair that would give its album a release
// another album holds by now.
var errReleaseTaken = errors.New("another album has the release already")

// newRelease is the release a repair gives its album.
type newRelease struct {
	rel *musicbrainz.AppliedRelease
	// pairs is the release track of each of the album's tracks, by its
	// index.
	pairs    map[int]musicbrainz.AppliedTrack
	translit func(rune) (string, bool)
}

// takeRelease gives b, with its tracks in the order of their paths, the
// names, positions, and credits of release as candidate stores it. A
// track's tags wait for its file.
func (b *built) takeRelease(candidate, release string, translit func(rune) (string, bool)) error {
	mc, err := readStoredMatch(candidate, release)
	if err != nil {
		return err
	}
	pairs, err := pairedTracks(mc, len(b.tracks))
	if err != nil {
		return err
	}
	matchAlbum(&b.album, mc, translit)
	b.release = &newRelease{rel: mc.Release, pairs: pairs, translit: translit}
	for i := range b.tracks {
		b.release.tag(&b.tracks[i], i, b.album)
	}
	return nil
}

// tag gives t, track i of album a, its facts from the release and its
// tags, laid over those t carries.
func (n *newRelease) tag(t *builtTrack, i int, a catalog.Album) {
	matchTrack(t, a, n.rel, n.pairs[i], t.tags, catalog.Level{Loudness: t.track.Loudness, TruePeak: t.track.TruePeak}, n.translit)
}

// awaitsCover reports whether r gives its album a release whose cover is
// still looked for, less than coverWait after the admin asked. A cover it
// can't read is looked for again.
func (in *Intake) awaitsCover(ctx context.Context, r catalog.Repair) bool {
	if r.Candidate == "" || in.cfg.Cover == nil || in.cfg.Now().Sub(time.UnixMicro(r.RequestedAt)) >= coverWait {
		return false
	}
	c, err := in.cfg.Cover(ctx, r.Submission, r.Release)
	if err != nil {
		in.cfg.Log.Warn("intake: reading a new release's cover failed", "repair", r.ID.String(), "cause", err.Error())
		return true
	}
	return !c.Walked
}

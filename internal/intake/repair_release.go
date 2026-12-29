package intake

import (
	"context"
	"errors"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/tagio"
)

// errAlbumTaken refuses a repair whose album another one bars by now.
var errAlbumTaken = errors.New("another album took its place")

// checkFree returns an error wrapping errAlbumTaken when an album
// admitted since r was queued bars it: for a move, in the collection it
// goes to, and for a new release, one that has the release.
func (in *Intake) checkFree(ctx context.Context, r catalog.Repair) error {
	var held bool
	var err error
	switch {
	case r.Moves:
		held, err = catalog.MoveHeld(ctx, in.cfg.Store, r.Album, r.Collection)
	case r.Candidate != "":
		held, err = catalog.ReleaseHeld(ctx, in.cfg.Store, r.Collection, r.Release, r.Album)
	}
	if err != nil {
		return err
	}
	if held {
		return errAlbumTaken
	}
	return nil
}

// takeRelease gives b, with its tracks in the order of their paths, the
// names, positions, and credits of release as candidate stores it. A
// track's tags wait for its file, in [built.releaseTags].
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
	b.release = mc.Release
	for i := range b.tracks {
		t := &b.tracks[i]
		t.matched = pairs[i]
		matchTrack(t, b.album, b.release, t.matched, tagio.TagSet{}, trackLevel(t.track), translit)
	}
	return nil
}

// releaseTags is the tags t takes from b's new release, laid over file,
// the ones its file carries.
func (b *built) releaseTags(t *builtTrack, file tagio.TagSet) tagio.TagSet {
	return catalog.MatchedTags(file, b.release, t.matched, trackLevel(t.track),
		catalog.Level{Loudness: b.album.Loudness, TruePeak: b.album.TruePeak})
}

func trackLevel(t catalog.Track) catalog.Level {
	return catalog.Level{Loudness: t.Loudness, TruePeak: t.TruePeak}
}

// awaitsCover reports whether r gives its album a release whose cover is
// still looked for, by the rule [Intake.ready] holds an accepted album
// to, from when the admin asked. A cover it can't read is looked for
// again.
func (in *Intake) awaitsCover(ctx context.Context, r catalog.Repair) bool {
	if r.Candidate == "" {
		return false
	}
	ok, err := in.ready(ctx, waiting{sub: r.Submission, release: r.Release, acceptedAt: r.RequestedAt})
	if err != nil {
		in.cfg.Log.Warn("intake: reading a new release's cover failed", "repair", r.ID.String(), "cause", err.Error())
		return true
	}
	return !ok
}

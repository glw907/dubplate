package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/autotag"
	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
)

// releaseCheckLimit bounds one release check's wait on MusicBrainz, the
// wait for the shared pace included: a person waits on the answer. It
// leaves the reads before the wait and the write after it time inside
// the server's 30-second write timeout, past which no answer arrives.
const releaseCheckLimit = 15 * time.Second

// releasePaste is a whole release id alone, or a link to that release or
// a page under it. It is anchored through the host, so no other host's
// link passes for MusicBrainz's.
var releasePaste = func() *regexp.Regexp {
	const uuid = `([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})`
	return regexp.MustCompile(`(?i)^(?:` + uuid + `|https://(?:beta\.)?musicbrainz\.org/release/` + uuid + `(?:[/?#].*)?)$`)
}()

// releaseFromPaste returns the release id paste names, in lower case, or
// the operation's refusal of a paste that names none.
func releaseFromPaste(paste string) (string, error) {
	m := releasePaste.FindStringSubmatch(strings.TrimSpace(paste))
	if m == nil {
		return "", ops.NewError(ops.CodeInvalidRequest, "release must be a MusicBrainz release id or a link to a release").
			WithDetail(ops.DetailNotAReleaseLink)
	}
	return strings.ToLower(m[1] + m[2]), nil
}

// releaseCheck is a release a person named for an album.
type releaseCheck struct {
	// paste is what the person typed.
	paste string
	// collection is the one the album is bound for or sits in.
	collection id.ID
	// items are the album's audio files.
	items []matcher.ItemFields
	// uploader is set when a member names a release for an upload of
	// their own, which must then score as a probe's match would.
	uploader bool
	// except is an admitted album whose hold on the release is passed
	// over, and the zero id for none.
	except id.ID
}

// checkRelease looks c's release up on MusicBrainz and returns it when
// the album may be it. Every refusal is an [*ops.Error]. It writes
// nothing, and its caller holds no transaction while it waits on
// MusicBrainz (record 0073).
//
// The id it returns is the one MusicBrainz answers with, which differs
// from the one named when that release was merged into another.
func (in *Intake) checkRelease(ctx context.Context, c releaseCheck) (ops.Release, error) {
	named, err := releaseFromPaste(c.paste)
	if err != nil {
		return ops.Release{}, err
	}
	proposal, err := lookUpRelease(ctx, in.cfg, named, c.items)
	if err != nil {
		return ops.Release{}, err
	}
	if len(proposal.Lookups) == 0 {
		return ops.Release{}, ops.NewError(ops.CodeInvalidRequest, "MusicBrainz has no release with that id").
			WithDetail(ops.DetailNoSuchRelease)
	}
	if len(proposal.Candidates) == 0 {
		// The matcher takes no release that lists no tracks.
		return ops.Release{}, wrongTrackCount(0, len(c.items))
	}
	best := proposal.Candidates[0]
	if answered, err := releaseFromPaste(best.Info.AlbumID); err != nil || answered != best.Info.AlbumID {
		return ops.Release{}, unreachable(in.cfg, named, fmt.Errorf("it answered the release id %q", best.Info.AlbumID))
	}
	held, err := catalog.ReleaseHeld(ctx, in.cfg.Store, c.collection, best.Info.AlbumID, c.except, string(stateAccepted))
	if err != nil {
		return ops.Release{}, err
	}
	if held {
		return ops.Release{}, ops.NewError(ops.CodeConflict, "the library already has that release").
			WithDetail(ops.DetailReleaseHeld)
	}
	if len(best.Info.Tracks) != len(c.items) {
		return ops.Release{}, wrongTrackCount(len(best.Info.Tracks), len(c.items))
	}
	// Admission tags an album from its stored release, so one with none
	// to store could never be accepted.
	storable := proposal.Lookups[best.Info.AlbumID].Applied != nil
	if !storable || c.uploader && proposal.Action != matcher.ActionApply {
		return ops.Release{}, ops.NewError(ops.CodeInvalidRequest, "that release does not look like these files").
			WithDetail(ops.DetailReleaseWeak)
	}
	return ops.Release{ReleaseID: best.Info.AlbumID, Title: releaseName(best.Info.Album), Label: releaseName(best.Info.Label),
		Year: best.Info.Year, Country: releaseName(best.Info.Country)}, nil
}

// lookUpRelease scores items against release named, on the foreground
// lane. Any failure to get an answer but the caller's own end is
// MusicBrainz's, whose remedy is to try again.
func lookUpRelease(ctx context.Context, cfg Config, named string, items []matcher.ItemFields) (*autotag.Proposal, error) {
	p := cfg.Probe
	err := p.unready()
	if err == nil {
		lctx, cancel := context.WithTimeout(ctx, min(releaseCheckLimit, p.Deadline))
		defer cancel()
		var proposal *autotag.Proposal
		if proposal, err = autotag.AlbumForRelease(lctx, p.Client, items, p.Tunables, cfg.Now(), named); err == nil {
			return proposal, nil
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, unreachable(cfg, named, err)
}

// unreachable logs why MusicBrainz gave no answer to use about release
// named, and refuses it as a failure to try again after.
func unreachable(cfg Config, named string, err error) error {
	cfg.Log.Warn("intake: MusicBrainz did not answer a named release", "release", named, "error", err)
	return ops.NewError(ops.CodeUnavailable, "MusicBrainz did not answer; try again").
		WithDetail(ops.DetailMusicBrainzUnreachable)
}

func wrongTrackCount(release, upload int) error {
	e := ops.NewError(ops.CodeInvalidRequest, fmt.Sprintf("that release has %d tracks, and the album has %d", release, upload))
	e.Tracks = &ops.TrackCounts{Release: release, Upload: upload}
	return e
}

// namedRelease is the release a member named, as requested_release
// stores it beside requested_release_id.
type namedRelease struct {
	Title   string `json:"title,omitempty"`
	Label   string `json:"label,omitempty"`
	Year    int    `json:"year,omitempty"`
	Country string `json:"country,omitempty"`
}

// eventNamedDropped is the reason of the pushed_back event that ends a
// member's named release the probe could not take.
const eventNamedDropped = "named_dropped"

// namedColumns select, over submissions s, what [namedColumn] reads and
// whether the submission's last event dropped a named release.
const namedColumns = `s.requested_release_id, s.requested_release,
	coalesce((SELECT e.reason FROM submission_events e WHERE e.submission_id = s.id ORDER BY e.seq DESC LIMIT 1), '') = '` + eventNamedDropped + `'`

// namedColumn is a stored named release, nil for none. A folder-admit
// run stores the id its operator gave and no release, which no member
// named.
type namedColumn struct {
	id, release sql.NullString
}

func (n namedColumn) read() (*ops.Release, error) {
	if !n.id.Valid || !n.release.Valid {
		return nil, nil
	}
	var r namedRelease
	if err := json.Unmarshal([]byte(n.release.String), &r); err != nil {
		return nil, fmt.Errorf("read the named release: %w", err)
	}
	return &ops.Release{ReleaseID: n.id.String, Title: r.Title, Label: r.Label, Year: r.Year, Country: r.Country}, nil
}

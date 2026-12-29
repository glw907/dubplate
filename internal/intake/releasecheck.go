package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// releaseCheckLimit bounds one release check from its wait for the
// person's turn to MusicBrainz's answer. It leaves the scoring and the
// write after it time inside the server's 30-second write timeout, past
// which no answer arrives.
const releaseCheckLimit = 15 * time.Second

// errCheckLimit is the cause a check's context ends with at its limit,
// which tells that from a caller who left.
var errCheckLimit = errors.New("the release check ran out of time")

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
	// release is the id [releaseFromPaste] read from what the person
	// typed.
	release string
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

// beginCheck starts a check of release for by, waiting for by's turn. It
// comes before the album's files are read, so requests that wait hold no
// tags in memory. The context it returns is the check's, which ends at
// releaseCheckLimit, and done ends the turn.
func (in *Intake) beginCheck(ctx context.Context, by identity.UserID, release string) (check context.Context, done func(), err error) {
	p := in.cfg.Probe
	if err := p.unready(); err != nil {
		return nil, nil, unreachable(in.cfg, release, err)
	}
	check, cancel := context.WithTimeoutCause(ctx, min(releaseCheckLimit, p.Deadline), errCheckLimit)
	end, err := in.turns.take(check, by)
	if err != nil {
		err = unanswered(check, in.cfg, release, fmt.Errorf("wait for an earlier check: %w", err))
		cancel()
		return nil, nil, err
	}
	return check, func() { cancel(); end() }, nil
}

// checkRelease is lookRelease's answer as an operation returns it.
func (in *Intake) checkRelease(ctx context.Context, c releaseCheck) (ops.Release, error) {
	info, _, err := in.lookRelease(ctx, c)
	if err != nil {
		return ops.Release{}, err
	}
	return ops.Release{ReleaseID: info.AlbumID, Title: releaseName(info.Album), Label: releaseName(info.Label),
		Year: info.Year, Country: releaseName(info.Country)}, nil
}

// lookRelease looks c's release up on MusicBrainz and returns it when
// the album may be it. ctx is beginCheck's. Every refusal is an
// [*ops.Error]. It writes nothing, and its caller holds no transaction
// while it waits on MusicBrainz (record 0073).
//
// The id it returns is the one MusicBrainz answers with, which differs
// from the one named when that release was merged into another.
func (in *Intake) lookRelease(ctx context.Context, c releaseCheck) (*matcher.AlbumInfo, musicbrainz.Lookup, error) {
	p := in.cfg.Probe
	info, lookup, err := p.Client.AlbumForID(ctx, c.release, p.Tunables.Preferred.Countries)
	if errors.Is(err, musicbrainz.ErrNotFound) {
		return nil, musicbrainz.Lookup{}, ops.NewError(ops.CodeInvalidRequest, "MusicBrainz has no release with that id").
			WithDetail(ops.DetailNoSuchRelease)
	}
	if err != nil {
		return nil, musicbrainz.Lookup{}, unanswered(ctx, in.cfg, c.release, err)
	}
	if answered, err := releaseFromPaste(info.AlbumID); err != nil || answered != info.AlbumID {
		return nil, musicbrainz.Lookup{}, unreachable(in.cfg, c.release, fmt.Errorf("it answered the release id %q", info.AlbumID))
	}
	held, err := catalog.ReleaseHeld(ctx, in.cfg.Store, c.collection, info.AlbumID, c.except, string(stateAccepted))
	if err != nil {
		return nil, musicbrainz.Lookup{}, err
	}
	if held {
		return nil, musicbrainz.Lookup{}, ops.NewError(ops.CodeConflict, "the library already has that release").
			WithDetail(ops.DetailReleaseHeld)
	}
	// The counts are compared before the scoring, whose cost grows with
	// both and which no context ends.
	if len(info.Tracks) != len(c.items) {
		return nil, musicbrainz.Lookup{}, wrongTrackCount(len(info.Tracks), len(c.items))
	}
	// Admission tags an album from its stored release, so one with none
	// to store could never be accepted.
	fits := lookup.Applied != nil
	if fits && c.uploader {
		if fits, err = applies(p.Tunables, c.items, info, in.cfg.Now()); err != nil {
			return nil, musicbrainz.Lookup{}, err
		}
	}
	if !fits {
		return nil, musicbrainz.Lookup{}, ops.NewError(ops.CodeInvalidRequest, "that release does not look like these files").
			WithDetail(ops.DetailReleaseWeak)
	}
	return info, lookup, nil
}

// applies reports whether a probe that scored items against info alone
// would accept the album as that release.
func applies(tun matcher.Tunables, items []matcher.ItemFields, info *matcher.AlbumInfo, now time.Time) (bool, error) {
	cands, err := matcher.NewCandidates(tun)
	if err != nil {
		return false, fmt.Errorf("score a named release: %w", err)
	}
	cands.Add(items, info, now)
	return matcher.ActionFor(tun, matcher.Recommend(tun, cands.Sorted())) == matcher.ActionApply, nil
}

// checkTurns gives each person one release check at a time, so one who
// sends many can't fill the MusicBrainz lane the probes share or hold
// more than one album's tags and one core scoring. The zero value is
// ready to use.
type checkTurns struct {
	mu   sync.Mutex
	busy map[identity.UserID]chan struct{}
}

// take waits for by's turn, and returns the function that ends it, or
// ctx's error when ctx ends first.
func (t *checkTurns) take(ctx context.Context, by identity.UserID) (done func(), err error) {
	t.mu.Lock()
	turn := t.busy[by]
	if turn == nil {
		if t.busy == nil {
			t.busy = map[identity.UserID]chan struct{}{}
		}
		turn = make(chan struct{}, 1)
		t.busy[by] = turn
	}
	t.mu.Unlock()
	select {
	case turn <- struct{}{}:
		return func() { <-turn }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// unanswered is the refusal of a check under ctx whose wait failed with
// err, or ctx's error when it was the caller who left.
func unanswered(ctx context.Context, cfg Config, named string, err error) error {
	if ctx.Err() != nil && !errors.Is(context.Cause(ctx), errCheckLimit) {
		return ctx.Err()
	}
	return unreachable(cfg, named, err)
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

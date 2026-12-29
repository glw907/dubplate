package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"time"

	"github.com/glw907/dubplate/internal/engine/autotag"
	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

// Probe is what the match probe needs from the binary's wiring.
type Probe struct {
	// Client is the process's one MusicBrainz client, whose pace every
	// probe shares.
	Client *musicbrainz.Client
	// Tunables are the matcher settings every probe scores under.
	Tunables matcher.Tunables
	// Unavailable, when set, is why no probe can run, such as a missing
	// transliteration table: each probe then ends in match_unavailable,
	// logged at error with this error.
	Unavailable error
	// Deadline bounds one album's probe.
	Deadline time.Duration
}

// unready is why no release can be looked up or scored, nil when one can.
func (p Probe) unready() error {
	if p.Unavailable == nil && p.Client == nil {
		return errors.New("no MusicBrainz client")
	}
	return p.Unavailable
}

// matchCandidate is the proposal's top candidate as match_candidate
// stores it. Of the release it keeps the names a reader shows and, for
// an accepted album, the credits a picture source keys on and the
// release as its tags will be written, so admission asks MusicBrainz
// nothing (record 0077).
type matchCandidate struct {
	ReleaseID string             `json:"release_id"`
	Artist    string             `json:"artist"`
	Album     string             `json:"album"`
	Distance  float64            `json:"distance"`
	Penalties map[string]float64 `json:"penalties"`
	// Pairs pairs each kept audio file, by its index in rel_path order,
	// with the release track it matched, by that track's 1-based place
	// in the release's whole tracklist: Release.Tracks[Track-1], never
	// its per-disc track number.
	Pairs   []matchPair                 `json:"pairs"`
	Credits *storedCredits              `json:"credits,omitempty"`
	Release *musicbrainz.AppliedRelease `json:"release,omitempty"`
	// Closest are the proposal's first three candidates, the top one
	// among them. A folder-admit run reports them for an album with no
	// confident match.
	Closest []Closest `json:"closest,omitempty"`
}

type matchPair struct {
	Item  int `json:"item"`
	Track int `json:"track"`
}

// storedCredits are a release's [musicbrainz.Credits] as match_candidate
// stores them.
type storedCredits struct {
	Barcode    string         `json:"barcode"`
	Artists    []storedArtist `json:"artists"`
	DiscogsIDs []string       `json:"discogs_ids"`
}

type storedArtist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func storedCreditsOf(c musicbrainz.Credits) *storedCredits {
	sc := &storedCredits{Barcode: c.Barcode, Artists: make([]storedArtist, len(c.Artists)),
		DiscogsIDs: append([]string{}, c.DiscogsIDs...)}
	for i, a := range c.Artists {
		sc.Artists[i] = storedArtist{ID: a.ID, Name: releaseName(a.Name)}
	}
	return sc
}

// probeOutcome is what one probe commits from matching.
type probeOutcome struct {
	// to is accepted, pushed_back, or match_unavailable. A move to
	// accepted runs accept, which may turn it to rejected.
	to        state
	releaseID string
	candidate *matchCandidate
	at        time.Time
	// tagArtist and tagAlbum are the names the files' tags agree on most,
	// which a pushed-back album takes where it has no entered name.
	tagArtist, tagAlbum string
}

// probe matches matching submission sub against MusicBrainz and commits
// the outcome. A cancelled ctx commits nothing, so the submission stays
// matching for the next start; a store fault leaves it for the worker's
// next read of its queue, until the backstop stops it.
func (in *Intake) probe(ctx context.Context, sub id.ID) {
	log := in.cfg.Log.With("submission", sub.String())
	out, err := in.match(ctx, sub, log)
	if ctx.Err() != nil {
		return
	}
	if errors.Is(err, errWrongState) {
		in.failures.clear(sub)
		return
	}
	err = in.subs.commitProbe(ctx, sub, out)
	if err != nil && !errors.Is(err, errWrongState) {
		log.Error("intake: commit a match", "error", err)
		// A probe gives up as match_unavailable, never check_unfinished:
		// from matching on, an archive's staged bytes are its members,
		// and check_unfinished stages the archive itself. The member's
		// retry probes again over the bytes matching kept.
		in.backstop(ctx, sub, err, log, func(ctx context.Context, sub id.ID) error {
			return in.subs.commitProbe(ctx, sub, probeOutcome{to: stateMatchUnavailable})
		})
		return
	}
	in.failures.clear(sub)
	if err != nil {
		return
	}
	if err := in.cleanSubmission(ctx, sub); err != nil {
		log.Error("intake: clean up after a match", "error", err)
	}
}

// match runs the probe for sub and returns the outcome to commit,
// logging why when it is match_unavailable. Its only error wraps
// errWrongState, for a submission no longer matching.
//
// A panic in the probe, on a member's tags or MusicBrainz's answer, is
// match_unavailable: it would otherwise end the process, and the next
// start would probe the same album to end it again.
func (in *Intake) match(ctx context.Context, sub id.ID, log *slog.Logger) (out probeOutcome, err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Error("intake: a probe panicked", "panic", r, "stack", string(debug.Stack()))
			out, err = probeOutcome{to: stateMatchUnavailable}, nil
		}
	}()
	return in.matchUncontained(ctx, sub, log)
}

func (in *Intake) matchUncontained(ctx context.Context, sub id.ID, log *slog.Logger) (probeOutcome, error) {
	p := in.cfg.Probe
	unavailable := probeOutcome{to: stateMatchUnavailable}
	if why := p.unready(); why != nil {
		log.Error("intake: no album can be matched", "error", why)
		return unavailable, nil
	}
	lim, run, err := in.limitsFor(ctx, sub)
	if err != nil {
		log.Error("intake: read intake limits", "error", err)
		return unavailable, nil
	}
	// A release is named in the write that moves a submission to matching,
	// so only one already there has the facts this probe must run on.
	if run.state != stateMatching {
		return probeOutcome{}, fmt.Errorf("%w: %s is %s", errWrongState, sub, run.state)
	}
	items, err := in.probeItems(ctx, sub, stateMatching, lim)
	if errors.Is(err, errWrongState) {
		return probeOutcome{}, err
	}
	if err != nil {
		log.Error("intake: read an album to match", "error", err)
		return unavailable, nil
	}

	evalDate := in.cfg.Now()
	pctx, cancel := context.WithTimeout(ctx, p.Deadline)
	defer cancel()
	if run.folder {
		// A run's requests yield to a member's at the pacer (record 0079).
		pctx = musicbrainz.WithBackground(pctx)
	}
	var proposal *autotag.Proposal
	if run.release != "" {
		proposal, err = autotag.AlbumForRelease(pctx, p.Client, items, p.Tunables, evalDate, run.release)
	} else {
		proposal, err = autotag.Album(pctx, p.Client, items, p.Tunables, evalDate)
	}
	switch {
	case ctx.Err() != nil:
		return probeOutcome{}, nil
	case errors.Is(err, musicbrainz.ErrUnavailable), errors.Is(err, context.DeadlineExceeded):
		log.Warn("intake: MusicBrainz did not answer a match", "error", err)
		return unavailable, nil
	case err != nil:
		log.Error("intake: a match failed", "error", err)
		return unavailable, nil
	}

	likelies, _ := matcher.MostCommonTags(items)
	out := probeOutcome{to: statePushedBack, at: evalDate, tagArtist: tagName(likelies.Artist), tagAlbum: tagName(likelies.Album)}
	if len(proposal.Candidates) > 0 {
		out.candidate = candidateOf(proposal.Candidates[0])
		for _, c := range proposal.Candidates[:min(3, len(proposal.Candidates))] {
			out.candidate.Closest = append(out.candidate.Closest, Closest{ReleaseID: c.Info.AlbumID,
				Artist: releaseName(c.Info.Artist), Album: releaseName(c.Info.Album), Distance: c.Dist.Distance()})
		}
	}
	taken := proposal.Action == matcher.ActionApply ||
		lim.policy.AcceptIncomplete && len(proposal.Candidates) > 0 && onlyTracksMissing(p.Tunables, proposal.Candidates[0])
	whole := len(proposal.Candidates) > 0 && pairsWhole(proposal.Candidates[0])
	switch {
	case run.admin:
		taken = whole
	case run.folder && run.release != "":
		taken = taken || whole
	}
	if taken {
		// Admission tags an accepted album from its stored release, so an
		// album whose release has none to store can't be accepted.
		l, ok := proposal.Lookups[out.candidate.ReleaseID]
		if !ok || l.Applied == nil {
			log.Error("intake: the matched release has no tags to store", "release", out.candidate.ReleaseID)
			return unavailable, nil
		}
		// An accepted album is named by its release, so it takes no tags.
		out.to, out.releaseID, out.tagArtist, out.tagAlbum = stateAccepted, out.candidate.ReleaseID, "", ""
		out.candidate.Credits = storedCreditsOf(l.Credits)
		out.candidate.Release = l.Applied
	}
	return out, nil
}

// missingTracksKey is the penalty key for release tracks no file
// matched.
const missingTracksKey = "missing_tracks"

// onlyTracksMissing reports whether c would be a strong match but for
// the release tracks no file matched: its distance without them is under
// tun's strong threshold, every file matched a track, and no other key
// tun caps the recommendation by is nonzero, on the album or any track.
// The matcher still scores c as beets does; this is intake's rule for a
// library that takes an album with tracks missing (record 0078).
//
// A file matched a track only when their own distance is under the
// strong threshold too. The assignment pairs every file while the
// release has tracks to spare, so a file from another record lands on a
// missing track, and among twenty good pairs one bad one stays under the
// album's threshold.
func onlyTracksMissing(tun matcher.Tunables, c matcher.Candidate) bool {
	capped := func(d *matcher.Distance) bool {
		return slices.ContainsFunc(d.NonzeroItems(), func(item matcher.PenaltyItem) bool {
			_, ok := tun.MaxRec[item.Key]
			return ok && item.Key != missingTracksKey
		})
	}
	if len(c.Assignment.ExtraItems) > 0 || c.Dist.DistanceWithout(missingTracksKey) >= tun.StrongRecThresh || capped(c.Dist) {
		return false
	}
	return !slices.ContainsFunc(c.Dist.Tracks, func(m matcher.TrackMatch) bool {
		return m.Dist.Distance() >= tun.StrongRecThresh || capped(m.Dist)
	})
}

// pairsWhole reports whether c pairs every file with a track and every
// track with a file. An operator who names a release with --release
// takes it for an album whose files it pairs whole, whatever the
// distance: the naming is the confirmation beets asks for. An admin's
// release for an asked album is held to this alone. A member's named
// release must score as any other match does.
func pairsWhole(c matcher.Candidate) bool {
	return len(c.Assignment.ExtraItems) == 0 && len(c.Assignment.ExtraTracks) == 0
}

// runFacts are what the probe and the check read of how a submission is
// to be matched: its state, whether it came from a folder-admit run, the
// one release to score, which the run's operator, the uploader, or an
// admin named, and whether an admin deciding the uploader's ask named it.
type runFacts struct {
	state   state
	folder  bool
	release string
	admin   bool
}

// limitsFor reads the limits sub's check and probe run under, and the
// facts of its run. A run never admits an incomplete album, whatever the
// setting says: the operator can fix files on disk (record 0078).
func (in *Intake) limitsFor(ctx context.Context, sub id.ID) (limits, runFacts, error) {
	var r runFacts
	if err := in.cfg.Store.QueryRow(ctx, `SELECT state, `+fromRun+`, coalesce(requested_release_id, '') FROM submissions
		WHERE id = ?`, sub).Scan(&r.state, &r.folder, &r.release); err != nil {
		return limits{}, runFacts{}, fmt.Errorf("read the submission's run: %w", err)
	}
	var err error
	if r.admin, err = queue.ReleaseChecking(ctx, in.cfg.Store, sub); err != nil {
		return limits{}, runFacts{}, err
	}
	lim, err := in.cfg.Settings.limits(ctx)
	if err != nil {
		return limits{}, runFacts{}, fmt.Errorf("read intake limits: %w", err)
	}
	lim.policy.AcceptIncomplete = lim.policy.AcceptIncomplete && !r.folder
	return lim, r, nil
}

// candidateOf is c as match_candidate stores it.
func candidateOf(c matcher.Candidate) *matchCandidate {
	mc := &matchCandidate{ReleaseID: c.Info.AlbumID, Artist: releaseName(c.Info.Artist), Album: releaseName(c.Info.Album),
		Distance: c.Dist.Distance(), Penalties: c.Dist.PerKey(), Pairs: make([]matchPair, len(c.Assignment.Pairs))}
	for i, p := range c.Assignment.Pairs {
		mc.Pairs[i] = matchPair{Item: p.Item, Track: c.Info.Tracks[p.Track].Index}
	}
	return mc
}

// probeFile is one kept audio file of a matching album.
type probeFile struct {
	name string
	// length is the stream's length in seconds, from the gate's row.
	length float64
}

// probeItems reads the kept audio files of submission sub, while it is
// in state st, in rel_path order, and projects each one's tags and
// stream length into the matcher's fields. A file's tags are read under
// lim's caps, which the gate read them under.
func (in *Intake) probeItems(ctx context.Context, sub id.ID, st state, lim limits) ([]matcher.ItemFields, error) {
	files, err := store.QueryAll(ctx, in.cfg.Store, func(rows *sql.Rows) (probeFile, error) {
		var f probeFile
		var file id.ID
		var container gate.Container
		if err := rows.Scan(&file, &container, &f.length); err != nil {
			return f, err
		}
		f.name = uploadName(file)
		if container == gate.ContainerZip {
			f.name = path.Join(extractDir(sub), file.String())
		}
		return f, nil
	}, `SELECT f.id, s.container, coalesce(CAST(f.samples AS REAL) / f.sample_rate, 0) FROM submission_files f
		JOIN submissions s ON s.id = f.submission_id
		WHERE s.id = ? AND s.state = ? AND f.role = ? AND f.verdict IS NULL ORDER BY f.rel_path`,
		sub, st, roleAudio)
	if err != nil {
		return nil, fmt.Errorf("read audio files: %w", err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%w: %s holds no %s album", errWrongState, sub, st)
	}
	return readItems(in.root.Name(), files, lim)
}

// readItems projects the tags and length of each of files, named under
// root, into the matcher's fields. It reads the tags under lim's caps.
func readItems(root string, files []probeFile, lim limits) ([]matcher.ItemFields, error) {
	bounds := tagio.Bounds{TagBytes: lim.policy.MaxTagBytes, PictureBytes: lim.policy.MaxPictureBytes}
	items := make([]matcher.ItemFields, len(files))
	for i, f := range files {
		c, err := tagio.ParseBounded(filepath.Join(root, filepath.FromSlash(f.name)), bounds)
		if err != nil {
			return nil, fmt.Errorf("read tags: %w", err)
		}
		items[i] = itemFields(c.Tags(), f.length)
	}
	return items, nil
}

// itemFields projects one file's tags and its length in seconds into
// the matcher's fields. An absent tag is the field's zero value, and a
// file carries no data source.
func itemFields(ts tagio.TagSet, length float64) matcher.ItemFields {
	return matcher.ItemFields{
		Artist:        deref(ts.Artist),
		Album:         deref(ts.Album),
		AlbumArtist:   deref(ts.AlbumArtist),
		Year:          deref(ts.Year),
		DiscTotal:     deref(ts.DiscTotal),
		MBAlbumID:     deref(ts.MBAlbumID),
		Label:         deref(ts.Label),
		Barcode:       deref(ts.Barcode),
		CatalogNum:    deref(ts.CatalogNum),
		Country:       deref(ts.Country),
		Media:         deref(ts.Media),
		AlbumDisambig: deref(ts.AlbumDisambig),
		Title:         deref(ts.Title),
		Track:         deref(ts.Track),
		MBTrackID:     deref(ts.MBTrackID),
		Disc:          deref(ts.Disc),
		Comp:          deref(ts.Comp),
		Length:        length,
	}
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// commitProbe writes out for matching submission sub in one Update: the
// match columns an outcome stores, the tags' names for a pushed-back
// album where it has no entered name, then the move. A submission that
// left matching meanwhile fails the move, and none of it lands.
//
// A named release the album is not accepted under is dropped, as
// [dropNamed] says, unless an admin named it and the matcher took it.
func (s *submissions) commitProbe(ctx context.Context, sub id.ID, out probeOutcome) error {
	var candidate any
	if out.candidate != nil {
		b, err := json.Marshal(out.candidate)
		if err != nil {
			return fmt.Errorf("encode match candidate: %w", err)
		}
		candidate = string(b)
	}
	return s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		to, reason, taken := out.to, "", false
		if to == stateAccepted {
			// accept reads the release the album matched from its row.
			if _, err := tx.Exec(ctx, `UPDATE submissions SET mb_release_id = ? WHERE id = ?`, out.releaseID, sub); err != nil {
				return fmt.Errorf("write matched release: %w", err)
			}
			var err error
			if to, reason, err = accept(ctx, tx, sub); err != nil {
				return err
			}
			// An admin's release is taken even where accept finds a twin.
			if taken, err = queue.TakeRelease(ctx, tx, sub, at); err != nil {
				return err
			}
		}
		if to != stateAccepted && !taken {
			if dropped, err := dropNamed(ctx, tx, sub, at); err != nil || dropped {
				return err
			}
		}
		if out.to != stateMatchUnavailable {
			if _, err := tx.Exec(ctx, `UPDATE submissions SET mb_release_id = ?, match_candidate = ?,
				match_evaluated_at = ?, entered_artist = coalesce(nullif(entered_artist, ''), ?),
				entered_album = coalesce(nullif(entered_album, ''), ?) WHERE id = ? AND state = ?`,
				nullable(out.releaseID), candidate, out.at.UnixMicro(), nullable(out.tagArtist), nullable(out.tagAlbum),
				sub, stateMatching); err != nil {
				return fmt.Errorf("write match: %w", err)
			}
		}
		return move(ctx, tx, sub, at, to, reason, stateMatching)
	})
}

// dropNamed drops the release named for matching submission sub, and
// reports whether there was one. The album goes back to whoever named it
// with the match it held before they did, and a retry searches afresh:
// to the asks that wait for an admin's release, whose ask stays open, and
// to the uploader for their own.
func dropNamed(ctx context.Context, tx *store.Tx, sub id.ID, at int64) (bool, error) {
	back, reason := statePushedBack, eventNamedDropped
	admins, err := queue.DropRelease(ctx, tx, sub, at)
	if err != nil {
		return false, err
	}
	if admins {
		back, reason = stateAsked, ""
	}
	res, err := tx.Exec(ctx, `UPDATE submissions SET requested_release_id = NULL, requested_release = NULL,
		mb_release_id = NULL WHERE id = ? AND requested_release_id IS NOT NULL AND job_id IS NULL`, sub)
	if err != nil {
		return false, fmt.Errorf("drop the named release: %w", err)
	}
	if dropped, err := store.Affected(res); err != nil || !dropped {
		return false, err
	}
	return true, move(ctx, tx, sub, at, back, reason, stateMatching)
}

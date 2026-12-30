package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// An AcceptedSubmission is a submission in state accepted or admitted,
// album or tracks, with the artists it carries.
type AcceptedSubmission struct {
	Submission id.ID
	// Uploader is the member who brought the submission in, and the zero
	// id for a folder-admit run's, which no member brought in: its
	// picture rows carry none, so only an admin changes them (record
	// 0074).
	Uploader identity.UserID
	// ReleaseID is the MusicBrainz release the submission matched, or one
	// an admin gave its album since. It is empty for one with none.
	ReleaseID string
	// Credited are that release's artists, then each track's, as they
	// were stored with it. They are MusicBrainz's text, and empty for a
	// submission with no release or no stored credits.
	Credited []CreditedArtist
	// Entered are the distinct artist names the member entered, for a
	// submission with no release. The name given for the whole upload
	// comes first, then each kept audio file's in rel_path order. Each is
	// trimmed, and none is empty.
	Entered []string
}

// A CreditedArtist is one artist a matched release credits: its
// MusicBrainz id and name.
type CreditedArtist struct {
	ID   string
	Name string
}

// AcceptedSubmissions returns each accepted or admitted submission h
// holds, in the order the submissions reached accepted. want sees each submission
// first, and one it refuses is left out before its names are read.
func AcceptedSubmissions(ctx context.Context, h *store.Handle, want func(sub id.ID) bool) ([]AcceptedSubmission, error) {
	type row struct {
		sub       AcceptedSubmission
		candidate string
		entered   string
	}
	rows, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (row, error) {
		var r row
		return r, rows.Scan(&r.sub.Submission, &r.sub.Uploader, &r.sub.ReleaseID, &r.candidate, &r.entered)
	}, `SELECT s.id, `+uploaderColumn+`, `+releaseColumns+`,
		coalesce(s.entered_artist, '') FROM submissions s`+changedRelease+` WHERE s.state IN (?, ?) `+acceptedOrder,
		stateAccepted, stateAdmitted, stateAccepted)
	if err != nil {
		return nil, fmt.Errorf("read accepted submissions: %w", err)
	}
	var subs []AcceptedSubmission
	for _, r := range rows {
		if !want(r.sub.Submission) {
			continue
		}
		if r.sub.ReleaseID != "" {
			r.sub.Credited = creditedIn(r.candidate)
			subs = append(subs, r.sub)
			continue
		}
		tracks, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (string, error) {
			var name string
			return name, rows.Scan(&name)
		}, `SELECT entered_artist FROM submission_files WHERE submission_id = ? AND role = ? AND verdict IS NULL
			AND entered_artist IS NOT NULL ORDER BY rel_path`, r.sub.Submission, roleAudio)
		if err != nil {
			return nil, fmt.Errorf("read entered artists of %s: %w", r.sub.Submission, err)
		}
		for _, name := range append([]string{r.entered}, tracks...) {
			if name = strings.TrimSpace(name); name != "" && !slices.Contains(r.sub.Entered, name) {
				r.sub.Entered = append(r.sub.Entered, name)
			}
		}
		subs = append(subs, r.sub)
	}
	return subs, nil
}

// ChangedReleases returns each accepted or admitted submission whose
// album has a finished change of release, in the order the submissions
// reached accepted. Its release and credited artists are the last
// finished change's, and a change that waits, is under way, or was
// refused gives none.
func ChangedReleases(ctx context.Context, h *store.Handle) ([]AcceptedSubmission, error) {
	subs, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (AcceptedSubmission, error) {
		var sub AcceptedSubmission
		var candidate string
		err := rows.Scan(&sub.Submission, &sub.Uploader, &sub.ReleaseID, &candidate)
		sub.Credited = creditedIn(candidate)
		return sub, err
	}, `SELECT s.id, `+uploaderColumn+`, `+releaseColumns+` FROM submissions s`+changedRelease+`
		WHERE s.state IN (?, ?) AND d.release_candidate IS NOT NULL `+acceptedOrder,
		stateAccepted, stateAdmitted, stateAccepted)
	if err != nil {
		return nil, fmt.Errorf("read changed releases: %w", err)
	}
	return subs, nil
}

// candidateCredits is the one part of a stored match_candidate the
// credit readers decode, so a read leaves the stored release undecoded.
type candidateCredits struct {
	Credits *storedCredits `json:"credits"`
}

// creditedIn is the credited artists a stored match_candidate holds. A
// candidate the probe wrote before it stored credits, or one that
// doesn't decode, holds none.
func creditedIn(candidate string) []CreditedArtist {
	var mc candidateCredits
	if json.Unmarshal([]byte(candidate), &mc) != nil || mc.Credits == nil {
		return nil
	}
	out := make([]CreditedArtist, 0, len(mc.Credits.Artists))
	for _, a := range mc.Credits.Artists {
		out = append(out, CreditedArtist(a))
	}
	return out
}

// releaseIDsIn is the barcode and Discogs release ids a stored
// match_candidate holds, none for one stored before credits were or one
// that doesn't decode, and none of a shape other than digits.
func releaseIDsIn(candidate string) (string, []string) {
	var mc candidateCredits
	if json.Unmarshal([]byte(candidate), &mc) != nil || mc.Credits == nil {
		return "", nil
	}
	// The probe stored digits only, and each is checked again here, since
	// a source puts them in a request path.
	barcode := mc.Credits.Barcode
	if !storedBarcode.MatchString(barcode) {
		barcode = ""
	}
	var discogs []string
	for _, d := range mc.Credits.DiscogsIDs {
		if storedDiscogsID.MatchString(d) {
			discogs = append(discogs, d)
		}
	}
	return barcode, discogs
}

// The shapes of a stored barcode and Discogs release id.
var (
	storedBarcode   = regexp.MustCompile(`^[0-9]{1,32}$`)
	storedDiscogsID = regexp.MustCompile(`^[0-9]{1,20}$`)
)

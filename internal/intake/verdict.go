package intake

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/reject"
	"github.com/glw907/dubplate/internal/store"
)

// A verdict is the gate's judgment on a checking submission, as the
// worker commits it.
//
// Only a final verdict, to matching, accepted, or rejected, carries
// members: commitVerdict inserts their rows whatever the target, and a
// check_unfinished submission's retry extracts again and mints new
// rows, which a second insert under the same paths would refuse. A move
// to accepted needs at least one file the gate passed.
type verdict struct {
	// to is matching, accepted, rejected, or check_unfinished. A move to
	// accepted runs accept, which may turn it to rejected.
	to state
	// reason is the event's reason: an album-level code, or why a check
	// could not run.
	reason   string
	files    []fileVerdict
	members  []memberVerdict
	warnings []gate.FileReason
	// albumKey is set for an album that passed the gate, and loudness and
	// truePeak with it where the album measured one.
	albumKey           []byte
	loudness, truePeak *float64
}

// fileVerdict is the gate's result for one of the submission's rows.
type fileVerdict struct {
	id     id.ID
	result gate.FileResult
}

// memberVerdict is the gate's result for one extracted ZIP member, which
// gets its row only now: id is the server-minted name it extracted to.
type memberVerdict struct {
	id     id.ID
	path   string
	size   int64
	result gate.FileResult
}

// conclude sets v's move from results, the gate's result for each audio
// file, and extras, the paths of the rest. An album with a failing file
// is rejected and its per-file verdicts say why; one whose files all
// pass meets the album checks, and passing them waits in matching with
// its key and warnings, or, on the unlisted route, which MusicBrainz
// never matches, is accepted. Separate tracks are accepted while one
// passes, and the extras a separate-tracks archive dropped are named in
// a warning each.
func (v *verdict) conclude(unit gate.Unit, unlisted bool, results []gate.FileResult, extras []string) {
	if unit == gate.UnitTrack {
		v.to = stateRejected
		if slices.ContainsFunc(results, func(r gate.FileResult) bool { return r.Code == "" }) {
			v.to = stateAccepted
		}
		for _, name := range extras {
			v.warnings = append(v.warnings, gate.FileReason{Path: name, Reason: reject.Of(reject.ExtrasDropped)})
		}
		return
	}
	if slices.ContainsFunc(results, func(r gate.FileResult) bool { return r.Code != "" }) {
		v.to = stateRejected
		return
	}
	album := gate.CheckAlbum(results, extras)
	if album.Verdict != "" {
		v.to, v.reason = stateRejected, string(album.Verdict)
		return
	}
	v.to, v.albumKey = stateMatching, album.Key
	v.loudness, v.truePeak = album.Loudness, album.TruePeak
	if unlisted {
		v.to = stateAccepted
	}
	for _, code := range album.Warnings {
		v.warnings = append(v.warnings, gate.FileReason{Reason: reject.Of(code)})
	}
}

// commitVerdict writes v for checking submission sub in one Update: each
// file's result, the members' rows, the warnings, the album key, the
// move, and, when the submission goes on, the reservation trued down to
// the files it keeps and the passing files' tags. A submission that left checking meanwhile fails
// the move, and none of it lands.
func (s *submissions) commitVerdict(ctx context.Context, sub id.ID, v verdict) error {
	return s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		for _, f := range v.files {
			if err := writeResult(ctx, tx, sub, f.id, f.result); err != nil {
				return err
			}
		}
		if err := writeMembers(ctx, tx, sub, v.members); err != nil {
			return err
		}
		if err := writeWarnings(ctx, tx, sub, at, v.warnings); err != nil {
			return err
		}
		if v.albumKey != nil {
			if _, err := tx.Exec(ctx, `UPDATE submissions SET album_key = ?, loudness = ?, true_peak = ? WHERE id = ?`,
				v.albumKey, v.loudness, v.truePeak, sub); err != nil {
				return fmt.Errorf("write album key and level: %w", err)
			}
		}

		to, reason := v.to, v.reason
		if to == stateAccepted {
			var err error
			if to, reason, err = accept(ctx, tx, sub); err != nil {
				return err
			}
		}
		if to == stateMatching || to == stateAccepted {
			if err := trueUpReservation(ctx, tx, sub); err != nil {
				return err
			}
			if err := writeTags(ctx, tx, sub, v); err != nil {
				return err
			}
		}
		return move(ctx, tx, sub, at, to, reason, stateChecking)
	})
}

// writeTags stores the tag set of each file of v that the gate passed, for
// a submission that goes on. The tags outlive the staged file only so
// admission can read them, so a refused file or a rejected submission
// stores none, and a member's refused upload adds no text to the store.
func writeTags(ctx context.Context, tx *store.Tx, sub id.ID, v verdict) error {
	write := func(file id.ID, r gate.FileResult) error {
		if r.Code != "" || r.Tags == nil {
			return nil
		}
		tags, err := encodeTags(r.Tags)
		if err != nil || tags == "" {
			return err
		}
		// verdict IS NULL passes over a track accept refused as a twin.
		if _, err := tx.Exec(ctx, `UPDATE submission_files SET original_tags = ?
			WHERE id = ? AND submission_id = ? AND verdict IS NULL`,
			tags, file, sub); err != nil {
			return fmt.Errorf("write original tags: %w", err)
		}
		return nil
	}
	for _, f := range v.files {
		if err := write(f.id, f.result); err != nil {
			return err
		}
	}
	for _, m := range v.members {
		if err := write(m.id, m.result); err != nil {
			return err
		}
	}
	return nil
}

// writeMembers inserts each extracted member's row of submission sub,
// then stores its result.
func writeMembers(ctx context.Context, tx *store.Tx, sub id.ID, members []memberVerdict) error {
	for _, m := range members {
		role := roleExtra
		if gate.IsAudio(m.path) {
			role = roleAudio
		}
		if _, err := tx.Exec(ctx, `INSERT INTO submission_files (id, submission_id, rel_path, size, role)
			VALUES (?, ?, ?, ?, ?)`, m.id, sub, []byte(m.path), m.size, role); err != nil {
			return fmt.Errorf("write extracted member: %w", err)
		}
		if err := writeResult(ctx, tx, sub, m.id, m.result); err != nil {
			return err
		}
	}
	return nil
}

// writeWarnings inserts each warning of submission sub. A warning about the
// whole album has no path and stores its subject NULL.
func writeWarnings(ctx context.Context, tx *store.Tx, sub id.ID, at int64, warnings []gate.FileReason) error {
	for _, w := range warnings {
		var subject any
		if w.Path != "" {
			subject = []byte(w.Path)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO submission_warnings (id, submission_id, code, subject, at)
			VALUES (?, ?, ?, ?, ?)`, id.New(), sub, string(w.Reason.Code), subject, at); err != nil {
			return fmt.Errorf("write warning: %w", err)
		}
	}
	return nil
}

// trueUpReservation lowers submission sub's reservation to the bytes of
// the files it keeps: every file but the archive that no verdict refused.
// It never raises the reservation.
func trueUpReservation(ctx context.Context, tx *store.Tx, sub id.ID) error {
	_, err := tx.Exec(ctx, `UPDATE submissions SET reserved_bytes = min(reserved_bytes,
		(SELECT coalesce(sum(size), 0) FROM submission_files
			WHERE submission_id = ?1 AND role != ?2 AND verdict IS NULL)) WHERE id = ?1`, sub, roleArchive)
	if err != nil {
		return fmt.Errorf("true up reservation: %w", err)
	}
	return nil
}

// maxStoredTags is the most bytes of encoded tags a file's row keeps,
// matching migration 0011's CHECK. A real file's tags, lyrics included,
// encode to a few kilobytes; the cap keeps one member's upload of crafted
// tag blocks, which encode up to about twelve times their size, from
// writing gigabytes into the store.
const maxStoredTags = 64 << 10

// encodeTags returns ts as the JSON object stored in original_tags, or ""
// when it encodes past maxStoredTags, and the row then keeps none. The
// tags are the member's text, kept as read: no HTML escaping, which would
// store each <, >, and & six bytes long.
func encodeTags(ts *tagio.TagSet) (string, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(ts); err != nil {
		return "", fmt.Errorf("encode original tags: %w", err)
	}
	s := strings.TrimSuffix(b.String(), "\n")
	if len(s) > maxStoredTags {
		return "", nil
	}
	return s, nil
}

// writeResult stores what the gate learned of one file. A zero or nil
// field is one the gate stopped before reaching or could not measure,
// stored NULL.
func writeResult(ctx context.Context, tx *store.Tx, submission, file id.ID, r gate.FileResult) error {
	_, err := tx.Exec(ctx, `UPDATE submission_files SET verdict = ?, sample_rate = ?, bits_per_sample = ?, channels = ?,
		samples = ?, audio_key = ?, header_md5 = ?, file_hash = ?, disc = ?, track = ?,
		loudness = ?, true_peak = ?
		WHERE id = ? AND submission_id = ?`,
		nullable(string(r.Code)), nonzero(int64(r.SampleRate)), nonzero(int64(r.BitsPerSample)),
		nonzero(int64(r.Channels)), nonzero(int64(r.Samples)), blob(r.AudioKey), blob(r.HeaderMD5), blob(r.FileHash),
		nonzero(int64(r.Disc)), nonzero(int64(r.Track)), r.Loudness, r.TruePeak,
		file, submission)
	if err != nil {
		return fmt.Errorf("write file verdict: %w", err)
	}
	return nil
}

// nonzero stores a zero as NULL.
func nonzero(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

// blob stores a nil slice as NULL.
func blob(b []byte) any {
	if b == nil {
		return nil
	}
	return b
}

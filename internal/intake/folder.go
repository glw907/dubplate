package intake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/reject"
	"github.com/glw907/dubplate/internal/store"
)

// sourceFolderAdmit is the source a folder-admit run's submission and
// album carry. A run asks no one where the music came from.
const sourceFolderAdmit = "folder_admit"

// A FolderAlbum is one album a folder-admit run found: a directory that
// directly holds FLAC files, with its other files as extras.
type FolderAlbum struct {
	// Dir is the album directory's path relative to the folder the run
	// reads, "." for the folder itself.
	Dir   string
	Files []FolderFile
}

// A FolderFile is one file of a [FolderAlbum].
type FolderFile struct {
	// Name is the file's name in its album directory, which becomes its
	// path in the submission.
	Name string
	Size int64
}

// A LeftOut is a directory a scan or a run leaves out, and why.
type LeftOut struct {
	Dir    string
	Reason string
}

// ScanFolder walks the folder root holds, read-only and confined to it,
// and returns each album directory in path order, and each directory
// that holds audio other than FLAC, which it leaves out. It follows no
// symbolic link and skips every entry that is not a regular file or a
// directory.
func ScanFolder(root *os.Root) ([]FolderAlbum, []LeftOut, error) {
	var albums []FolderAlbum
	var left []LeftOut
	err := fs.WalkDir(root.FS(), ".", func(dir string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		entries, err := fs.ReadDir(root.FS(), dir)
		if err != nil {
			return err
		}
		var a FolderAlbum
		flac, other := false, false
		for _, e := range entries {
			if !e.Type().IsRegular() {
				continue
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			switch {
			case strings.EqualFold(path.Ext(e.Name()), ".flac"):
				flac = true
			case gate.IsAudio(e.Name()):
				other = true
			}
			a.Files = append(a.Files, FolderFile{Name: e.Name(), Size: info.Size()})
		}
		switch {
		case other:
			left = append(left, LeftOut{Dir: dir, Reason: "holds audio that is not FLAC"})
		case flac:
			a.Dir = dir
			albums = append(albums, a)
		}
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("scan the folder: %w", err)
	}
	return albums, left, nil
}

// A FolderRun is what every submission of one folder-admit run carries.
type FolderRun struct {
	// Job is the run's job, which tells its rows from a member's upload.
	Job id.ID
	// Member is the member the run's albums are added by.
	Member identity.UserID
	// Folder is the absolute path of the folder the run reads.
	Folder string
	// Release is the MusicBrainz release an operator named for the run's
	// one album, or empty.
	Release string
}

// A FolderRefusal is an album the server refused at its hand-over, as a
// create refuses a member's upload, with the reason's code.
type FolderRefusal struct {
	Code reject.Code
}

func (e *FolderRefusal) Error() string { return "refused: " + string(e.Code) }

// HandOver hands album a, read through folder, to the server as one
// submission of run. Its space check writes a reservation of the album's
// bytes before a byte is copied, so every later check counts them. It
// then copies each file into staging under a name the server mints, and
// writes the submission and its files in one Update, already received
// and checking, bound for the Library, for the server's worker; that
// Update deletes the reservation. The submission is never uploading, so
// no member's tus request can reach its files. A limit that refuses the
// album returns a [*FolderRefusal], and a refused or failed hand-over
// removes what it staged and reserved. It never writes in folder.
//
// A run's album passes the group quota and the free-space floor as any
// upload does and counts toward run.Member, but takes no upload session
// and meets no member override (record 0074).
func (in *Intake) HandOver(ctx context.Context, folder *os.Root, run FolderRun, a FolderAlbum) (id.ID, error) {
	lim, err := in.cfg.Settings.limits(ctx)
	if err != nil {
		return id.ID{}, fmt.Errorf("read intake limits: %w", err)
	}
	// Free space is read before the copy, which the floor's check counts
	// as the album's bytes, reserved or in its row. The limits run once
	// before a byte is copied, so a refused album never fills staging,
	// and again in the write.
	free := in.subs.readFree()
	c := createdSubmission{id: id.New()}
	for _, f := range a.Files {
		c.files = append(c.files, createdFile{id: id.New(), path: f.Name})
	}
	if err := in.subs.reserveRun(ctx, run, a, c.id, lim, free); err != nil {
		return id.ID{}, refusalOf(err)
	}
	// A cancelled run still takes back what it staged and reserved.
	undo := func() error {
		return errors.Join(in.unstage(c), in.subs.unreserveRun(context.WithoutCancel(ctx), c.id))
	}
	if err := in.stage(folder, a, c); err != nil {
		return id.ID{}, errors.Join(fmt.Errorf("stage %s: %w", a.Dir, err), undo())
	}
	// The copy is done, so a cancel no longer stops the write: a write
	// that commits after its caller gave up must not lose its files to
	// undo.
	if err := in.subs.createRun(context.WithoutCancel(ctx), run, a, c, lim, free); err != nil {
		// A refusal hides what undo returns, so undo's own failure is
		// logged here.
		if uerr := undo(); uerr != nil {
			in.cfg.Log.Error("intake: take back a refused run album", "submission", c.id.String(), "error", uerr)
		}
		return id.ID{}, refusalOf(err)
	}
	return c.id, nil
}

// reserveRun runs createRun's manifest and space checks over album a,
// the submission sub becomes, and in the same Update reserves a's bytes
// for run.Member.
func (s *submissions) reserveRun(ctx context.Context, run FolderRun, a FolderAlbum, sub id.ID, lim limits, free freeRead) error {
	return s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if _, err := runLimits(ctx, tx, s, run, a, sub, lim, free); err != nil {
			return err
		}
		_, total := runManifest(a)
		if _, err := tx.Exec(ctx, `INSERT INTO run_reservations (id, user_id, bytes, created_at) VALUES (?, ?, ?, ?)`,
			sub, run.Member, total, at); err != nil {
			return fmt.Errorf("reserve the album's bytes: %w", err)
		}
		return nil
	})
}

// unreserveRun deletes sub's reservation, if it still has one.
func (s *submissions) unreserveRun(ctx context.Context, sub id.ID) error {
	return s.update(ctx, func(ctx context.Context, tx *store.Tx, _ int64) error {
		return deleteReservation(ctx, tx, sub)
	})
}

// deleteReservation deletes sub's reservation in tx, if it has one.
func deleteReservation(ctx context.Context, tx *store.Tx, sub id.ID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM run_reservations WHERE id = ?`, sub); err != nil {
		return fmt.Errorf("release the album's reservation: %w", err)
	}
	return nil
}

// expireRunReservations deletes each run reservation older than the
// resume window. A live run holds one only while it copies one album,
// so an older one is a dead run's, which would otherwise count against
// every member's create until the next run starts.
func (in *Intake) expireRunReservations(ctx context.Context) error {
	w, err := in.cfg.Settings.windows(ctx)
	if err != nil {
		return err
	}
	cutoff := in.cfg.Now().Add(-w.resume).UnixMicro()
	return in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, _ int64) error {
		if _, err := tx.Exec(ctx, `DELETE FROM run_reservations WHERE created_at < ?`, cutoff); err != nil {
			return fmt.Errorf("expire run reservations: %w", err)
		}
		return nil
	})
}

// ClearRunReservations deletes every run's reservation. A run calls it
// as it starts, holding the run's lease, when any reservation it finds
// is one a dead run left behind.
func (in *Intake) ClearRunReservations(ctx context.Context) error {
	return in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, _ int64) error {
		if _, err := tx.Exec(ctx, `DELETE FROM run_reservations`); err != nil {
			return fmt.Errorf("clear run reservations: %w", err)
		}
		return nil
	})
}

// refusalOf turns a limit's or the manifest's refusal into a
// [*FolderRefusal], and returns any other error as it is.
func refusalOf(err error) error {
	if lr, ok := errors.AsType[*limitError](err); ok && lr.code != reject.CouldNotCheck {
		return &FolderRefusal{Code: lr.code}
	}
	if me, ok := errors.AsType[*manifestError](err); ok {
		return &FolderRefusal{Code: firstCode(me.rejects)}
	}
	return err
}

// unstage removes c's staged copies.
func (in *Intake) unstage(c createdSubmission) error {
	var errs []error
	for _, f := range c.files {
		if err := in.root.Remove(uploadName(f.id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// firstCode is the first reason r names: the submission's, then a file's.
func firstCode(r gate.Rejects) reject.Code {
	if len(r.Submission) > 0 {
		return r.Submission[0].Code
	}
	if len(r.Files) > 0 {
		return r.Files[0].Reason.Code
	}
	return reject.CouldNotCheck
}

// runManifest is album a as a manifest, and its total size.
func runManifest(a FolderAlbum) (gate.Manifest, int64) {
	m := gate.Manifest{Unit: gate.UnitAlbum, Container: gate.ContainerFiles,
		// The manifest check asks for a member's answer, which a run has
		// none of; its rows store sourceFolderAdmit (record 0040).
		Source: "other"}
	var total int64
	for _, f := range a.Files {
		m.Files = append(m.Files, gate.ManifestFile{Path: f.Name, Size: f.Size})
		total += f.Size
	}
	return m, total
}

// runLimits runs a run's create checks over album a, the submission sub
// becomes, in tx: the manifest against the Library's allowlist, then the
// space limits with no member override and sub's own reservation left
// out. It returns the Library's collection.
func runLimits(ctx context.Context, tx *store.Tx, s *submissions, run FolderRun, a FolderAlbum, sub id.ID, lim limits,
	free freeRead) (id.ID, error) {
	m, total := runManifest(a)
	coll, err := routeCollection(ctx, tx, s.log, routeDefault, s.earliestAdmin)
	if err != nil {
		return id.ID{}, err
	}
	policy := lim.policy
	if policy.Allowlist, err = effectiveAllowlist(tx.QueryRow(ctx, collectionAllowlist, coll), policy.Allowlist); err != nil {
		return id.ID{}, err
	}
	refusal, err := gate.CheckManifest(m, policy)
	if err != nil {
		return id.ID{}, err
	}
	if len(refusal.Submission) > 0 || len(refusal.Files) > 0 {
		return id.ID{}, &manifestError{rejects: refusal}
	}
	return coll, checkSpace(ctx, tx, run.Member, sub, total, lim, free, false)
}

// createRun writes run's submission c of album a and its files, with the
// run's origin, received and moved to checking, in one Update that runs
// the create's checks first and deletes c's reservation.
func (s *submissions) createRun(ctx context.Context, run FolderRun, a FolderAlbum, c createdSubmission, lim limits, free freeRead) error {
	m, total := runManifest(a)
	originDir := filepath.Join(run.Folder, filepath.FromSlash(a.Dir))
	return s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		coll, err := runLimits(ctx, tx, s, run, a, c.id, lim, free)
		if err != nil {
			return err
		}
		if err := deleteReservation(ctx, tx, c.id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
			source, declared_bytes, reserved_bytes, created_at, updated_at, job_id, requested_release_id, origin_dir)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.id, run.Member, coll, string(m.Unit), string(m.Container), stateUploading, sourceFolderAdmit,
			total, total, at, at, run.Job, nullable(run.Release), []byte(originDir)); err != nil {
			return fmt.Errorf("write submission: %w", err)
		}
		for i, f := range a.Files {
			if _, err := tx.Exec(ctx, `INSERT INTO submission_files (id, submission_id, rel_path, size, role, origin_path,
				received_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, c.files[i].id, c.id, []byte(f.Name), f.Size,
				roleOf(m.Container, f.Name), []byte(filepath.Join(originDir, f.Name)), at); err != nil {
				return fmt.Errorf("write submission file: %w", err)
			}
		}
		if err := appendEvent(ctx, tx, c.id, at, string(stateUploading), ""); err != nil {
			return err
		}
		return move(ctx, tx, c.id, at, stateChecking, "", stateUploading)
	})
}

// stage copies each of a's files from folder into staging under the id
// c minted for it, refusing a file whose size moved since the scan, and
// syncs each copy and the directory before the hand-over says they
// exist.
func (in *Intake) stage(folder *os.Root, a FolderAlbum, c createdSubmission) error {
	if err := in.root.MkdirAll(tusDir, 0o750); err != nil {
		return fmt.Errorf("make the upload directory: %w", err)
	}
	for i, f := range a.Files {
		if err := in.copyIn(folder, path.Join(a.Dir, f.Name), uploadName(c.files[i].id), f.Size); err != nil {
			return err
		}
	}
	return in.subs.sync(filepath.Join(in.cfg.Staging, tusDir))
}

// copyIn copies the file at from in folder to name under staging,
// creating name and failing when it exists, and fails unless exactly
// size bytes arrive.
func (in *Intake) copyIn(folder *os.Root, from, name string, size int64) (err error) {
	// O_NONBLOCK keeps a FIFO swapped in since the scan from holding the
	// open; anything but a regular file is refused before a byte is read.
	src, err := folder.OpenFile(from, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", from, err)
	}
	defer func() { err = errors.Join(err, src.Close()) }()
	if info, err := src.Stat(); err != nil || !info.Mode().IsRegular() {
		return errors.Join(fmt.Errorf("%s is no longer a regular file", from), err)
	}
	dst, err := in.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return fmt.Errorf("create the staged copy: %w", err)
	}
	n, err := io.Copy(dst, io.LimitReader(src, size+1))
	if err == nil && n != size {
		err = fmt.Errorf("%s is %d bytes, not the %d the scan read", from, n, size)
	}
	return errors.Join(err, dst.Sync(), dst.Close())
}

// cancelRun ends run submission sub while it is held, so cleanup takes
// its staged bytes. One that has moved on is left as it is.
func (s *submissions) cancelRun(ctx context.Context, sub id.ID) error {
	err := s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		return move(ctx, tx, sub, at, stateCancelled, "", heldStates...)
	})
	if errors.Is(err, errWrongState) {
		return nil
	}
	return err
}

// A FolderOutcome is where one submission of a run stands.
type FolderOutcome struct {
	// State is the submission's state, and Reason the reason its last
	// event gives, or empty.
	State, Reason string
	// Ended reports that the server has finished with the album: it is
	// admitted or refused, or held for a member, which no run has.
	Ended bool
	// Admitted and Held report the two ends a run tells apart from a
	// refusal: an album in the library, and one the library already
	// held.
	Admitted, Held bool
	// Closest are the releases a pushed-back album came closest to, up
	// to three, as the probe stored them.
	Closest []Closest
}

// A Closest is one release a probe came close to. Its names are
// MusicBrainz's text.
type Closest struct {
	ReleaseID string  `json:"release_id"`
	Artist    string  `json:"artist"`
	Album     string  `json:"album"`
	Distance  float64 `json:"distance"`
}

// FolderOutcome reads where run submission sub stands.
func (in *Intake) FolderOutcome(ctx context.Context, sub id.ID) (FolderOutcome, error) {
	var st state
	var reason, candidate string
	err := in.cfg.Store.QueryRow(ctx, `SELECT s.state, coalesce((SELECT e.reason FROM submission_events e
		WHERE e.submission_id = s.id ORDER BY e.seq DESC LIMIT 1), ''), coalesce(s.match_candidate, '')
		FROM submissions s WHERE s.id = ?`, sub).Scan(&st, &reason, &candidate)
	if err != nil {
		return FolderOutcome{}, fmt.Errorf("read submission %s: %w", sub, err)
	}
	out := FolderOutcome{State: string(st), Reason: reason, Ended: st.terminal() || slices.Contains(heldStates, st),
		Admitted: st == stateAdmitted, Held: st == stateRejected && reason == string(reject.AlreadyInLibrary)}
	if st == statePushedBack && candidate != "" {
		var mc matchCandidate
		if err := json.Unmarshal([]byte(candidate), &mc); err != nil {
			return FolderOutcome{}, fmt.Errorf("read the match of %s: %w", sub, err)
		}
		out.Closest = mc.Closest
	}
	return out, nil
}

// SettleHeld cancels run submission sub while it waits on a member,
// which no run has, so cleanup takes its staged bytes.
func (in *Intake) SettleHeld(ctx context.Context, sub id.ID) error {
	return in.subs.cancelRun(ctx, sub)
}

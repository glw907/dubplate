package intake

import (
	"context"
	"database/sql"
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

// FolderMember resolves address to its live member's id, or returns an
// error naming no address.
func (in *Intake) FolderMember(ctx context.Context, address string) (identity.UserID, error) {
	normalized, err := identity.NormalizeAddress(address)
	if err != nil {
		return identity.UserID{}, errors.New("the member's address does not parse")
	}
	var u identity.UserID
	err = in.cfg.Store.QueryRow(ctx, `SELECT id FROM users WHERE address = ? AND tombstoned_at IS NULL`, normalized).Scan(&u)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.UserID{}, errors.New("no live member has that address")
	}
	if err != nil {
		return identity.UserID{}, fmt.Errorf("look up the member: %w", err)
	}
	return u, nil
}

// HandOver hands album a, read through folder, to the server as one
// submission of run: it writes the submission and its files in
// uploading, bound for the Library, copies each file into staging under
// a name the server mints, and moves the submission to checking for the
// server's worker. A limit that refuses the album returns a
// [*FolderRefusal] and writes nothing. A copy that fails cancels the
// submission, so cleanup takes what it staged. It never writes in
// folder.
//
// A run's album passes the group quota and the free-space floor as any
// upload does and counts toward run.Member, but takes no upload session
// and meets no member override (record 0074).
func (in *Intake) HandOver(ctx context.Context, folder *os.Root, run FolderRun, a FolderAlbum) (id.ID, error) {
	lim, err := in.cfg.Settings.limits(ctx)
	if err != nil {
		return id.ID{}, fmt.Errorf("read intake limits: %w", err)
	}
	c, err := in.subs.createRun(ctx, run, a, lim)
	var lr *limitError
	if errors.As(err, &lr) && lr.code != reject.CouldNotCheck {
		return id.ID{}, &FolderRefusal{Code: lr.code}
	}
	var me *manifestError
	if errors.As(err, &me) {
		return id.ID{}, &FolderRefusal{Code: firstCode(me.rejects)}
	}
	if err != nil {
		return id.ID{}, err
	}
	if err := in.stage(folder, a, c); err != nil {
		return c.id, errors.Join(fmt.Errorf("stage %s: %w", a.Dir, err), in.subs.cancelRun(ctx, c.id))
	}
	if err := in.subs.handOver(ctx, c.id); err != nil {
		return c.id, errors.Join(err, in.subs.cancelRun(ctx, c.id))
	}
	return c.id, nil
}

// firstCode is the first reason r names: the submission's, then a file's.
func firstCode(r gate.Rejects) reject.Code {
	if len(r.Submission) > 0 {
		return r.Submission[0].Code
	}
	for _, f := range r.Files {
		return f.Reason.Code
	}
	return reject.CouldNotCheck
}

// createRun writes run's submission of album a and its files in
// uploading, with the run's origin, in one Update that runs the create's
// space limits first.
func (s *submissions) createRun(ctx context.Context, run FolderRun, a FolderAlbum, lim limits) (createdSubmission, error) {
	m := gate.Manifest{Unit: gate.UnitAlbum, Container: gate.ContainerFiles,
		// The manifest check asks for a member's answer, which a run has
		// none of; its rows store sourceFolderAdmit (record 0040).
		Source: "other"}
	var total int64
	for _, f := range a.Files {
		m.Files = append(m.Files, gate.ManifestFile{Path: f.Name, Size: f.Size})
		total += f.Size
	}
	originDir := filepath.Join(run.Folder, filepath.FromSlash(a.Dir))
	free := s.readFree()
	var c createdSubmission
	err := s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		coll, err := routeCollection(ctx, tx, s.log, routeDefault, s.earliestAdmin)
		if err != nil {
			return err
		}
		policy := lim.policy
		if policy.Allowlist, err = effectiveAllowlist(tx.QueryRow(ctx, collectionAllowlist, coll), policy.Allowlist); err != nil {
			return err
		}
		refusal, err := gate.CheckManifest(m, policy)
		if err != nil {
			return err
		}
		if len(refusal.Submission) > 0 || len(refusal.Files) > 0 {
			return &manifestError{rejects: refusal}
		}
		if err := checkSpace(ctx, tx, run.Member, id.ID{}, total, lim, free, false); err != nil {
			return err
		}
		c = createdSubmission{id: id.New()}
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
			source, declared_bytes, reserved_bytes, created_at, updated_at, job_id, requested_release_id, origin_dir)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.id, run.Member, coll, string(m.Unit), string(m.Container), stateUploading, sourceFolderAdmit,
			total, total, at, at, run.Job, nullable(run.Release), []byte(originDir)); err != nil {
			return fmt.Errorf("write submission: %w", err)
		}
		for _, f := range a.Files {
			file := createdFile{id: id.New(), path: f.Name}
			if _, err := tx.Exec(ctx, `INSERT INTO submission_files (id, submission_id, rel_path, size, role, origin_path)
				VALUES (?, ?, ?, ?, ?, ?)`, file.id, c.id, []byte(f.Name), f.Size, roleOf(m.Container, f.Name),
				[]byte(filepath.Join(originDir, f.Name))); err != nil {
				return fmt.Errorf("write submission file: %w", err)
			}
			c.files = append(c.files, file)
		}
		return appendEvent(ctx, tx, c.id, at, string(stateUploading), "")
	})
	return c, err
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
	src, err := folder.Open(from)
	if err != nil {
		return fmt.Errorf("open %s: %w", from, err)
	}
	defer func() { err = errors.Join(err, src.Close()) }()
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

// handOver marks every file of run submission sub received and moves it
// to checking, in one Update.
func (s *submissions) handOver(ctx context.Context, sub id.ID) error {
	return s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if _, err := tx.Exec(ctx, `UPDATE submission_files SET received_at = ? WHERE submission_id = ?`, at, sub); err != nil {
			return fmt.Errorf("mark the files received: %w", err)
		}
		return move(ctx, tx, sub, at, stateChecking, "", stateUploading)
	})
}

// cancelRun ends run submission sub, uploading or held, so cleanup takes
// its staged bytes. One that has moved on is left as it is.
func (s *submissions) cancelRun(ctx context.Context, sub id.ID) error {
	err := s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		return move(ctx, tx, sub, at, stateCancelled, "", append([]state{stateUploading}, heldStates...)...)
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
	ReleaseID, Artist, Album string
	Distance                 float64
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
		for _, c := range mc.Closest {
			out.Closest = append(out.Closest, Closest{ReleaseID: c.ReleaseID, Artist: c.Artist, Album: c.Album, Distance: c.Distance})
		}
	}
	return out, nil
}

// SettleHeld cancels run submission sub while it waits on a member,
// which no run has, so cleanup takes its staged bytes.
func (in *Intake) SettleHeld(ctx context.Context, sub id.ID) error {
	return in.subs.cancelRun(ctx, sub)
}

package intake

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/reject"
	"github.com/glw907/dubplate/internal/store"
)

// admitDir is the directory under staging that holds each admission's
// build directory.
const admitDir = "admit"

// buildDir is where submission sub's album is built under staging,
// copied and tagged before the rename that admits it.
func buildDir(sub id.ID) string {
	return path.Join(admitDir, sub.String())
}

// admitEvery admits accepted albums, one at a time, at each wake, until
// ctx ends (record 0073). It runs only when the intake knows the
// library's root.
func (in *Intake) admitEvery(ctx context.Context) {
	for {
		if _, err := in.admitPass(ctx); err != nil && ctx.Err() == nil {
			in.cfg.Log.Error("intake: admission", "error", err)
		}
		select {
		case <-in.subs.admitWake:
		case <-ctx.Done():
			return
		}
	}
}

// admitPass tries once to admit each accepted album bound for Unlisted
// music, in the order they reached accepted, and returns how many it
// took: admitted, or refused as already in the library. An album whose
// admission fails stays accepted for the next pass, and the failures
// come back joined. While a journal entry is open, it admits nothing:
// an admission that stopped between its plan and its commit is
// finished before any other starts.
func (in *Intake) admitPass(ctx context.Context) (int, error) {
	open, err := catalog.OpenMoveCount(ctx, in.cfg.Store)
	if err != nil {
		return 0, err
	}
	if open > 0 {
		return 0, errors.New("an admission journal entry is open; admitting nothing until it is finished")
	}
	queue, err := store.QueryAll(ctx, in.cfg.Store, scanID, `SELECT s.id FROM submissions s
		JOIN collections c ON c.id = s.collection_id
		WHERE s.state = ? AND s.verdict_unit = ? AND c.intake_route = ? `+acceptedOrder,
		stateAccepted, gate.UnitAlbum, string(routeUnlisted), stateAccepted)
	if err != nil {
		return 0, fmt.Errorf("read the admission queue: %w", err)
	}
	if len(queue) == 0 {
		return 0, nil
	}
	lib, err := os.OpenRoot(in.cfg.Library)
	if err != nil {
		return 0, fmt.Errorf("open the library: %w", err)
	}
	defer func() { _ = lib.Close() }()
	var taken int
	var errs []error
	for _, sub := range queue {
		if err := in.admitOne(ctx, lib, sub); err != nil {
			errs = append(errs, fmt.Errorf("admit %s: %w", sub, err))
			continue
		}
		taken++
	}
	return taken, errors.Join(errs...)
}

// admitOne runs admission's three steps over accepted submission sub:
// build, with no lock held; plan, which records the journal entry; and
// admit, the one Update that writes the rows and renames the build
// directory into the library last. A failure before the rename leaves
// the submission accepted and removes the build directory.
func (in *Intake) admitOne(ctx context.Context, lib *os.Root, sub id.ID) error {
	b, err := in.build(ctx, sub)
	if err != nil {
		return errors.Join(err, in.root.RemoveAll(buildDir(sub)))
	}
	p, err := in.plan(ctx, lib, b)
	if err != nil {
		return errors.Join(err, in.root.RemoveAll(buildDir(sub)))
	}
	err = in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		return in.admit(ctx, tx, at, lib, p)
	})
	if err != nil {
		return errors.Join(err, in.abandon(ctx, p))
	}
	if p.refused {
		if err := in.root.RemoveAll(buildDir(sub)); err != nil {
			return fmt.Errorf("remove a refused build: %w", err)
		}
	}
	return in.cleanSubmission(ctx, sub)
}

// abandon undoes a plan whose admit transaction did not commit, while
// its build directory is still in staging, so the rename never ran: it
// closes the journal entry as refused and removes the build. A build
// directory already gone means the rename ran and the commit was lost;
// that entry stays open for recovery.
func (in *Intake) abandon(ctx context.Context, p *planned) error {
	if _, err := in.root.Stat(buildDir(p.sub)); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("find the build directory: %w", err)
	}
	err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, _ int64) error {
		return catalog.CloseMove(ctx, tx, p.move.ID, false)
	})
	return errors.Join(err, in.root.RemoveAll(buildDir(p.sub)))
}

// built is an album copied and tagged in its build directory, with the
// facts its rows will carry.
type built struct {
	sub   id.ID
	album catalog.Album
	// root is the collection's root under the library.
	root   string
	tracks []builtTrack
	extras []builtFile
}

// builtFile is one file of the build: the submission_files row it came
// from, its name under the build directory, and its hash and size once
// written.
type builtFile struct {
	file id.ID
	name string
	hash []byte
	size int64
}

type builtTrack struct {
	builtFile
	track catalog.Track
}

// admittedSubmission is an accepted submission as build reads it.
type admittedSubmission struct {
	coll             id.ID
	root             []byte
	user             identity.UserID
	source, storeURL string
	albumKey         []byte
	artist, album    string
	year             sql.NullInt64
	container        gate.Container
	level            catalog.Level
}

// keptFile is one file a submission keeps, as build reads it.
type keptFile struct {
	id                   id.ID
	rel                  []byte
	role                 role
	disc, track          sql.NullInt64
	artist, title, tags  string
	audioKey, fileHash   []byte
	rate, bits, channels sql.NullInt64
	samples              sql.NullInt64
	level                catalog.Level
}

// build copies submission sub's kept files into its build directory,
// checking each audio file against the hash the gate recorded, and
// writes each track's tags.
func (in *Intake) build(ctx context.Context, sub id.ID) (*built, error) {
	var s admittedSubmission
	err := in.cfg.Store.QueryRow(ctx, `SELECT s.collection_id, c.root_path, s.user_id, s.source, coalesce(s.store_url, ''),
		s.album_key, coalesce(s.entered_artist, ''), coalesce(s.entered_album, ''), s.entered_year, s.container,
		s.loudness, s.true_peak
		FROM submissions s JOIN collections c ON c.id = s.collection_id WHERE s.id = ? AND s.state = ?`,
		sub, stateAccepted).Scan(&s.coll, &s.root, &s.user, &s.source, &s.storeURL, &s.albumKey, &s.artist, &s.album,
		&s.year, &s.container, &s.level.Loudness, &s.level.TruePeak)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s is not accepted", errWrongState, sub)
	}
	if err != nil {
		return nil, fmt.Errorf("read the accepted submission: %w", err)
	}
	files, err := store.QueryAll(ctx, in.cfg.Store, func(rows *sql.Rows) (keptFile, error) {
		var f keptFile
		return f, rows.Scan(&f.id, &f.rel, &f.role, &f.disc, &f.track, &f.artist, &f.title, &f.tags, &f.audioKey,
			&f.fileHash, &f.rate, &f.bits, &f.channels, &f.samples, &f.level.Loudness, &f.level.TruePeak)
	}, `SELECT id, rel_path, role, disc, track, coalesce(entered_artist, ''), coalesce(entered_title, ''),
		coalesce(original_tags, ''), audio_key, file_hash, sample_rate, bits_per_sample, channels, samples, loudness, true_peak
		FROM submission_files WHERE submission_id = ? AND role IN (?, ?) AND verdict IS NULL ORDER BY rel_path`,
		sub, roleAudio, roleExtra)
	if err != nil {
		return nil, fmt.Errorf("read the kept files: %w", err)
	}

	b := &built{sub: sub, root: string(s.root), album: catalog.Album{
		Collection: s.coll, Submission: sub, User: s.user, Source: s.source, StoreURL: s.storeURL,
		AlbumKey: s.albumKey, Title: strings.TrimSpace(s.album), Artist: strings.TrimSpace(s.artist), DiscTotal: 1,
		Loudness: s.level.Loudness, TruePeak: s.level.TruePeak,
	}}
	if s.year.Valid {
		y := int(s.year.Int64)
		b.album.Year = &y
	}
	perDisc := map[int]int{}
	for _, f := range files {
		if f.role == roleAudio {
			disc := discOf(f)
			perDisc[disc]++
			b.album.DiscTotal = max(b.album.DiscTotal, disc)
		}
	}

	dir := buildDir(sub)
	if err := in.root.RemoveAll(dir); err != nil {
		return nil, fmt.Errorf("clear the build directory: %w", err)
	}
	if err := in.root.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("make the build directory: %w", err)
	}
	staged := func(f keptFile) string {
		if s.container == gate.ContainerZip {
			return path.Join(extractDir(sub), f.id.String())
		}
		return uploadName(f.id)
	}
	// Tracks go first, so an extra whose portable name meets a track's
	// takes the numbered name and never the track's.
	for _, f := range files {
		if f.role != roleAudio {
			continue
		}
		t, err := in.buildTrack(dir, staged(f), f, b.album, perDisc[discOf(f)])
		if err != nil {
			return nil, err
		}
		b.tracks = append(b.tracks, t)
	}
	for _, f := range files {
		if f.role != roleExtra {
			continue
		}
		x, err := in.buildExtra(dir, staged(f), f)
		if err != nil {
			return nil, err
		}
		b.extras = append(b.extras, x)
	}
	return b, nil
}

// discOf is a file's disc, 1 when its tags name none.
func discOf(f keptFile) int {
	if f.disc.Valid && f.disc.Int64 > 0 {
		return int(f.disc.Int64)
	}
	return 1
}

// buildTrack copies audio file f from staged into dir under its layout
// name, refusing a copy whose bytes differ from the gate's, and writes
// its tags: the names entered for the album and the track, the file's
// own keys a release never owns, and the gain from the gate's levels.
func (in *Intake) buildTrack(dir, staged string, f keptFile, a catalog.Album, discTracks int) (builtTrack, error) {
	title := strings.TrimSpace(f.title)
	var file tagio.TagSet
	if f.tags != "" {
		if err := json.Unmarshal([]byte(f.tags), &file); err != nil {
			return builtTrack{}, fmt.Errorf("read the original tags of %s: %w", f.rel, err)
		}
	}
	// A fallback is member text no form checked, so it is cleaned as a
	// name from MusicBrainz is.
	if title == "" && file.Title != nil {
		title = releaseName(*file.Title)
	}
	if title == "" {
		title = releaseName(strings.TrimSuffix(path.Base(string(f.rel)), path.Ext(string(f.rel))))
	}
	artist := strings.TrimSpace(f.artist)
	if artist == "" {
		artist = a.Artist
	}
	disc, number := discOf(f), int(f.track.Int64)
	name := catalog.TrackName(disc, number, a.DiscTotal, title)

	if err := in.copyChecked(staged, path.Join(dir, name), f.fileHash); err != nil {
		return builtTrack{}, err
	}
	tags := catalog.UnlistedTags(file, catalog.Names{
		Album: a.Title, AlbumArtist: a.Artist, Artist: artist, Title: title, Year: a.Year,
		Disc: disc, Track: number, TrackTotal: discTracks, DiscTotal: a.DiscTotal,
	}, f.level, catalog.Level{Loudness: a.Loudness, TruePeak: a.TruePeak})
	// The path is staging joined with a build directory the server named
	// and a component the layout sanitized, so it leaves staging nowhere.
	if err := tagio.Write(filepath.Join(in.cfg.Staging, filepath.FromSlash(path.Join(dir, name))), tags, nil, 0o640); err != nil {
		return builtTrack{}, fmt.Errorf("tag %s: %w", f.rel, err)
	}
	out, err := in.hashBuilt(path.Join(dir, name))
	if err != nil {
		return builtTrack{}, err
	}
	out.file, out.name = f.id, name
	var genre string
	if len(file.Genres) > 0 {
		genre = releaseName(file.Genres[0])
	}
	return builtTrack{builtFile: out, track: catalog.Track{
		ID: id.New(), Disc: disc, Track: number, Title: title, Artist: artist, Genre: genre,
		AudioKey: f.audioKey, FileHash: out.hash, Size: out.size,
		SampleRate: int(f.rate.Int64), BitsPerSample: int(f.bits.Int64), Channels: int(f.channels.Int64),
		Samples: f.samples.Int64, Loudness: f.level.Loudness, TruePeak: f.level.TruePeak,
	}}, nil
}

// buildExtra copies extra file f from staged into dir under its
// member's path made portable, with a number added when two paths
// become one.
func (in *Intake) buildExtra(dir, staged string, f keptFile) (builtFile, error) {
	base := catalog.ExtraPath(string(f.rel))
	name := base
	if parent := path.Dir(name); parent != "." {
		if err := in.root.MkdirAll(path.Join(dir, parent), 0o750); err != nil {
			return builtFile{}, fmt.Errorf("make the directory of %s: %w", f.rel, err)
		}
	}
	ext := path.Ext(base)
	for n := 2; ; n++ {
		err := in.copyChecked(staged, path.Join(dir, name), nil)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) || n > 99 {
			return builtFile{}, err
		}
		name = strings.TrimSuffix(base, ext) + fmt.Sprintf(" (%d)", n) + ext
	}
	out, err := in.hashBuilt(path.Join(dir, name))
	if err != nil {
		return builtFile{}, err
	}
	out.file, out.name = f.id, name
	return out, nil
}

// copyChecked copies staged to a new file at to, both under staging, and
// syncs it. With want set, the staged bytes must hash to it: a file that
// changed since the gate read it is refused.
func (in *Intake) copyChecked(staged, to string, want []byte) error {
	src, err := in.root.Open(staged)
	if err != nil {
		return fmt.Errorf("open staged %s: %w", staged, err)
	}
	defer func() { _ = src.Close() }()
	dst, err := in.root.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return fmt.Errorf("create %s: %w", to, err)
	}
	h := sha256.New()
	_, err = io.Copy(dst, io.TeeReader(src, h))
	err = errors.Join(err, dst.Sync(), dst.Close())
	if err != nil {
		return fmt.Errorf("copy %s: %w", staged, err)
	}
	if want != nil && !bytes.Equal(h.Sum(nil), want) {
		return fmt.Errorf("staged %s changed since the gate read it", staged)
	}
	return nil
}

// hashBuilt reads the SHA-256 and size of the built file at name.
func (in *Intake) hashBuilt(name string) (builtFile, error) {
	f, err := in.root.Open(name)
	if err != nil {
		return builtFile{}, fmt.Errorf("open built %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return builtFile{}, fmt.Errorf("hash built %s: %w", name, err)
	}
	return builtFile{hash: h.Sum(nil), size: n}, nil
}

// planned is a build with its place in the library and its journal
// entry.
type planned struct {
	*built
	move catalog.Move
	// refused is set by admit when the collection already holds the
	// album.
	refused bool
}

// plan places b's album in its collection, makes the directories above
// it in the library, and records the journal entry in its own Update.
func (in *Intake) plan(ctx context.Context, lib *os.Root, b *built) (*planned, error) {
	b.album.ID = id.New()
	p := &planned{built: b, move: catalog.Move{
		ID: id.New(), Submission: b.sub, Collection: b.album.Collection, BuildDir: buildDir(b.sub),
	}}
	err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		dir, err := catalog.PlaceAlbum(ctx, tx, b.album.Collection, catalog.AlbumDir(b.album.Artist, b.album.Title), b.album.ID)
		if err != nil {
			return err
		}
		if !fsys.ValidPath(b.root) || !fsys.ValidPath(dir) {
			return fmt.Errorf("album directory %q under root %q is not a path the library may store", dir, b.root)
		}
		b.album.RelDir, p.move.FinalDir = dir, dir
		return catalog.OpenMove(ctx, tx, p.move, at)
	})
	if err != nil {
		return nil, err
	}
	for i := range b.tracks {
		b.tracks[i].track.RelPath = b.album.RelDir + "/" + b.tracks[i].name
	}
	if err := lib.MkdirAll(path.Join(b.root, path.Dir(b.album.RelDir)), 0o750); err != nil {
		return nil, errors.Join(fmt.Errorf("make the album's parent: %w", err), in.abandon(ctx, p))
	}
	return p, nil
}

// admit writes p's album and tracks, records where each built file lies,
// releases the reservation, moves the submission to admitted, closes the
// journal entry, and renames the build directory into the library, last,
// with RENAME_NOREPLACE. A collection that already holds the album
// refuses it through its album-key index: the submission ends rejected
// as already in the library and the entry closes refused. It is the
// admit transaction's whole callback, so any error leaves no row.
func (in *Intake) admit(ctx context.Context, tx *store.Tx, at int64, lib *os.Root, p *planned) error {
	err := catalog.AddAlbum(ctx, tx, p.album, at)
	if errors.Is(err, catalog.ErrAlbumHeld) {
		p.refused = true
		if err := releaseReservation(ctx, tx, p.sub); err != nil {
			return err
		}
		if err := catalog.CloseMove(ctx, tx, p.move.ID, false); err != nil {
			return err
		}
		return move(ctx, tx, p.sub, at, stateRejected, string(reject.AlreadyInLibrary), stateAccepted)
	}
	if err != nil {
		return err
	}
	final := filepath.Join(in.cfg.Library, filepath.FromSlash(path.Join(p.root, p.album.RelDir)))
	for _, t := range p.tracks {
		if err := catalog.AddTrack(ctx, tx, p.album, t.track); err != nil {
			return err
		}
	}
	record := func(f builtFile) error {
		if _, err := tx.Exec(ctx, `UPDATE submission_files SET built_path = ?, built_hash = ?, built_size = ?
			WHERE id = ? AND submission_id = ?`, []byte(filepath.Join(final, filepath.FromSlash(f.name))), f.hash, f.size,
			f.file, p.sub); err != nil {
			return fmt.Errorf("record a built file: %w", err)
		}
		return nil
	}
	for _, t := range p.tracks {
		if err := record(t.builtFile); err != nil {
			return err
		}
	}
	for _, x := range p.extras {
		if err := record(x); err != nil {
			return err
		}
	}
	if err := releaseReservation(ctx, tx, p.sub); err != nil {
		return err
	}
	if err := move(ctx, tx, p.sub, at, stateAdmitted, "", stateAccepted); err != nil {
		return err
	}
	if err := catalog.CloseMove(ctx, tx, p.move.ID, true); err != nil {
		return err
	}
	return in.renameIn(lib, p)
}

// renameIn moves p's build directory to its final directory under lib,
// refusing an existing target, then syncs both parent directories. Once
// the rename has run, a failed sync is logged and not returned: an error
// would roll back the rows of an album already in the library.
func (in *Intake) renameIn(lib *os.Root, p *planned) error {
	from, err := in.root.Open(admitDir)
	if err != nil {
		return fmt.Errorf("open the admission directory: %w", err)
	}
	defer func() { _ = from.Close() }()
	finalParent, finalName := path.Split(path.Join(p.root, p.album.RelDir))
	to, err := lib.Open(path.Clean(finalParent))
	if err != nil {
		return fmt.Errorf("open the album's parent: %w", err)
	}
	defer func() { _ = to.Close() }()
	if err := fsys.RenameNoReplace(from, p.sub.String(), to, finalName); err != nil {
		return fmt.Errorf("move the album into the library: %w", err)
	}
	if err := errors.Join(to.Sync(), from.Sync()); err != nil {
		in.cfg.Log.Error("intake: sync the directories of an admitted album", "submission", p.sub.String(), "error", err)
	}
	return nil
}

// releaseReservation sets submission sub's reservation to zero: an
// admitted album's bytes are charged as tracks, and a refused one keeps
// none.
func releaseReservation(ctx context.Context, tx *store.Tx, sub id.ID) error {
	if _, err := tx.Exec(ctx, `UPDATE submissions SET reserved_bytes = 0 WHERE id = ?`, sub); err != nil {
		return fmt.Errorf("release reservation: %w", err)
	}
	return nil
}

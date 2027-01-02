package intake

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// repairsDir is staging's directory of repairs, each under its id. It is
// apart from admitDir, which cleanBuilds clears.
const repairsDir = "repair"

// repairDir is repair's directory under staging, repairBuildDir the
// album built there, and repairOldDir the place the album's directory
// takes when the build replaces it.
func repairDir(repair id.ID) string      { return path.Join(repairsDir, repair.String()) }
func repairBuildDir(repair id.ID) string { return path.Join(repairDir(repair), "new") }
func repairOldDir(repair id.ID) string   { return path.Join(repairDir(repair), "old") }

// repairPass queues a repair for each album whose kept cover changed,
// then takes the oldest that waits, and only that one, so an album
// accepted meanwhile goes ahead of the next (record 0097). It pokes the
// admitter when more wait. It passes over each repair whose album's new
// cover is still looked for, and reports whether it passed over any. A
// failure is logged and holds up no admission, so it returns none.
// rename moves the directories.
func (in *Intake) repairPass(ctx context.Context, rename renameFunc) (passed bool) {
	if in.cfg.Cover != nil {
		if err := in.queueCovers(ctx); err != nil {
			in.cfg.Log.Warn("intake: queueing cover repairs failed", "cause", err.Error())
		}
	}
	r, over, err := in.nextRepair(ctx)
	if err != nil {
		in.cfg.Log.Warn("intake: reading the repair queue failed", "cause", err.Error())
	}
	passed = len(over) > 0
	if err != nil || r == nil {
		return passed
	}
	if r.ID, err = in.unusedFolder(ctx, r.ID); err != nil {
		in.cfg.Log.Error("intake: a repair can't start", "repair", r.ID.String(), "album", r.Album.String(), "cause", err.Error())
		return passed
	}
	if err := in.repair(ctx, *r, rename); err != nil {
		// The next pass comes at the next poke or sweep: one now would
		// meet the same failure at once.
		in.cfg.Log.Error("intake: a repair is unfinished", "repair", r.ID.String(), "album", r.Album.String(), "cause", err.Error())
		return passed
	}
	if _, more, err := catalog.NextRepair(ctx, in.cfg.Store, over...); err == nil && more {
		nudge(in.subs.admitWake)
	}
	return passed
}

// nextRepair returns the oldest repair ready to run, nil for none, and
// the ones it passed over, which wait for a cover.
func (in *Intake) nextRepair(ctx context.Context) (r *catalog.Repair, over []id.ID, err error) {
	for {
		next, ok, err := catalog.NextRepair(ctx, in.cfg.Store, over...)
		if err != nil || !ok {
			return nil, over, err
		}
		if !in.awaitsCover(ctx, next) {
			return &next, over, nil
		}
		over = append(over, next.ID)
	}
}

// unusedFolder returns the id waiting repair runs under: its own, or a
// new one when its folder already holds an old directory. A database
// restored from before the repair opened leaves that, and it may be the
// album's only copy. Run in that folder, the repair would close, and the
// next pass would remove the folder with it.
func (in *Intake) unusedFolder(ctx context.Context, repair id.ID) (id.ID, error) {
	used, err := present(in.root, repairOldDir(repair))
	if err != nil || !used {
		return repair, err
	}
	to := id.New()
	if err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, _ int64) error {
		return catalog.RenumberRepair(ctx, tx, repair, to)
	}); err != nil {
		return repair, err
	}
	return to, nil
}

// queueCovers queues a cover repair for each album whose files carry
// another cover than the one the library keeps now, except one whose
// last repair with that same cover was refused, which would fail again.
// An album whose cover it can't read is passed over, and the failures
// come back joined.
func (in *Intake) queueCovers(ctx context.Context) error {
	albums, err := catalog.CoverCandidates(ctx, in.cfg.Store)
	if err != nil {
		return err
	}
	var errs []error
	type change struct {
		album id.ID
		cover []byte
	}
	var changed []change
	for _, a := range albums {
		c, err := in.cfg.Cover(ctx, a.Submission, a.Release)
		if err != nil {
			errs = append(errs, fmt.Errorf("read the cover of album %s: %w", a.Album, err))
			continue
		}
		if c.Path == "" || bytes.Equal(c.Hash, a.CoverHash) || bytes.Equal(c.Hash, a.Refused) {
			continue
		}
		changed = append(changed, change{a.Album, c.Hash})
	}
	if len(changed) > 0 {
		errs = append(errs, in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
			for _, c := range changed {
				if err := catalog.QueueCoverRepair(ctx, tx, c.album, c.cover, at); err != nil {
					return err
				}
			}
			return nil
		}))
	}
	return errors.Join(errs...)
}

// repair rebuilds r's album and puts the build in its place. A failure
// that leaves the album where it was closes r refused and removes the
// build. An error means r is not closed: the album may lie in staging,
// so nothing there is removed.
func (in *Intake) repair(ctx context.Context, r catalog.Repair, rename renameFunc) error {
	lib, err := os.OpenRoot(in.cfg.Library)
	if err != nil {
		return fmt.Errorf("open the library: %w", err)
	}
	defer func() { _ = lib.Close() }()
	b, err := in.buildRepair(ctx, lib, r)
	if err != nil {
		return in.refuseRepair(ctx, r, err)
	}
	if stuck, err := in.swap(ctx, lib, r, b, rename); err != nil {
		if stuck {
			return err
		}
		removeEmptyParent(lib, b.home())
		return in.refuseRepair(ctx, r, err)
	}
	in.cfg.Log.Info("intake: repaired an album", "repair", r.ID.String(), "album", r.Album.String())
	if err := in.root.RemoveAll(repairDir(r.ID)); err != nil {
		in.cfg.Log.Warn("intake: a finished repair's old files remain", "repair", r.ID.String(), "cause", err.Error())
	}
	return nil
}

// refuseRepair closes r refused for cause and removes its build. A
// repair the server's stop cut short is not refused.
func (in *Intake) refuseRepair(ctx context.Context, r catalog.Repair, cause error) error {
	if ctx.Err() != nil {
		return cause
	}
	err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		return catalog.CloseRepair(ctx, tx, r.ID, false, at)
	})
	if err != nil {
		return errors.Join(cause, err)
	}
	in.cfg.Log.Warn("intake: a repair failed and left its album as it was",
		"repair", r.ID.String(), "album", r.Album.String(), "cause", cause.Error())
	in.removeBuild(ctx, r.ID)
	return nil
}

// errBuildKept reports a build that clearBuild left in staging.
var errBuildKept = errors.New("the repair's last build may be the album's only copy")

// clearBuild removes repair's build if it has one. A build whose album
// isn't whole in the library stays, since a restore can leave it the
// album's only copy, and the error is then errBuildKept.
func (in *Intake) clearBuild(ctx context.Context, repair id.ID) error {
	dir := repairBuildDir(repair)
	built, err := present(in.root, dir)
	if err != nil || !built {
		return err
	}
	if !in.albumPlaced(ctx, repair) {
		return errBuildKept
	}
	return in.root.RemoveAll(dir)
}

// removeBuild clears repair's build, and removes its folder once that is
// empty, so an old directory put there is never removed with it. A
// failure is logged.
func (in *Intake) removeBuild(ctx context.Context, repair id.ID) {
	err := in.clearBuild(ctx, repair)
	if errors.Is(err, errBuildKept) {
		return
	}
	if err == nil {
		err = in.root.Remove(repairDir(repair))
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		in.cfg.Log.Warn("intake: a repair's build remains", "repair", repair.String(), "cause", err.Error())
	}
}

// buildRepair builds r's album under staging from the files the library
// holds, and opens r's journal entry over it. A move keeps every file as
// it is. Any other repair puts the cover the library keeps now in each
// track and as cover.jpg, and one that gives the album a release tags,
// names, and places it by that release. The build holds no store lock
// (record 0097).
func (in *Intake) buildRepair(ctx context.Context, lib *os.Root, r catalog.Repair) (*built, error) {
	b, dirs, err := in.readRepair(lib, r)
	if err != nil {
		return nil, err
	}
	if err := in.checkFree(ctx, r); err != nil {
		return nil, err
	}
	var cover, hash []byte
	if !r.Moves {
		// The cover is read now, since it may have changed while r waited.
		if cover, err = in.readCover(ctx, b); err != nil {
			return nil, err
		}
		switch {
		case cover != nil:
			b.setCover(cover)
			hash = b.cover.hash
		case b.release != nil:
			// The files carry the old release's cover, which goes with it.
			b.album.CoverHash = nil
		default:
			return nil, errors.New("the library keeps no cover for the album any more")
		}
	}
	if err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		return catalog.StartRepair(ctx, tx, r.ID, hash, len(b.allFiles()), at)
	}); err != nil {
		return nil, err
	}
	if err := in.writeRepair(ctx, lib, r, b, dirs, cover); err != nil {
		return nil, err
	}
	var files []catalog.RepairFile
	for _, f := range b.allFiles() {
		files = append(files, catalog.RepairFile{Path: []byte(f.name), Size: f.size, Hash: f.hash})
	}
	return b, in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if r.Moves || b.release != nil {
			dir := catalog.AlbumDir(b.album.Artist, b.album.Title)
			if b.album.RelDir, err = catalog.PlaceAlbum(ctx, tx, r.Collection, dir, r.Album); err != nil {
				return err
			}
		}
		return catalog.OpenRepair(ctx, tx, r.ID, r.Dir, repairBuildDir(r.ID), b.album.RelDir, files, at)
	})
}

// allFiles is b's files and, when it writes one, its cover.
func (b *built) allFiles() []*builtFile {
	files := b.files()
	if b.cover != nil {
		files = append(files, b.cover)
	}
	return files
}

// repairedAlbum is r's album with its tracks, each read from its place in
// the library and named as r's build names it.
func (in *Intake) repairedAlbum(r catalog.Repair) (*built, error) {
	b := &built{sub: r.Submission, root: r.FinalRoot}
	b.album = catalog.Album{ID: r.Album, ReleaseID: r.Release, Artist: r.Artist, Title: r.Title, RelDir: r.Dir,
		DiscTotal: r.DiscTotal, Loudness: r.Level.Loudness, TruePeak: r.Level.TruePeak, CoverHash: r.CoverHash}
	for _, t := range r.Tracks {
		b.tracks = append(b.tracks, builtTrack{
			staged: path.Join(r.Root, r.Dir, t.Name), name: t.Name, gateHash: t.Hash,
			track: catalog.Track{ID: t.ID, Disc: t.Disc, Track: t.Number, Loudness: t.Level.Loudness, TruePeak: t.Level.TruePeak},
		})
	}
	if r.Candidate == "" {
		return b, nil
	}
	return b, b.takeRelease(r.Candidate, r.Release, in.cfg.Probe.Tunables.Transliterate)
}

// readRepair lists the files of r's album in the library, and its
// directories, each before those it holds. It fails when a track's file
// is missing, or when the album holds anything but directories and
// regular files. The cover.jpg the library wrote is left out unless r is
// a move, since any other build writes another.
func (in *Intake) readRepair(lib *os.Root, r catalog.Repair) (b *built, dirs []string, err error) {
	if b, err = in.repairedAlbum(r); err != nil {
		return nil, nil, err
	}
	home := path.Join(r.Root, r.Dir)
	missing := map[string]bool{}
	for _, t := range r.Tracks {
		missing[t.Name] = true
	}
	album, err := lib.OpenRoot(home)
	if err != nil {
		return nil, nil, fmt.Errorf("open the album's directory: %w", err)
	}
	defer func() { _ = album.Close() }()
	err = fs.WalkDir(album.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, name)
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is no regular file", name)
		}
		if missing[name] {
			delete(missing, name)
			return nil
		}
		if name == coverName && r.CoverHash != nil && !r.Moves {
			return nil
		}
		b.extras = append(b.extras, builtFile{staged: path.Join(home, name), name: name})
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("read the album's directory: %w", err)
	}
	if len(missing) > 0 {
		return nil, nil, fmt.Errorf("the album's directory holds no %s", strings.Join(slices.Sorted(maps.Keys(missing)), ", "))
	}
	return b, dirs, nil
}

// writeRepair writes b's files into r's build directory, under the
// album's directories dirs, counting each on r's entry, and syncs every
// directory it made.
func (in *Intake) writeRepair(ctx context.Context, lib *os.Root, r catalog.Repair, b *built, dirs []string, cover []byte) error {
	dir := repairBuildDir(r.ID)
	if err := in.clearBuild(ctx, r.ID); err != nil {
		return fmt.Errorf("clear the repair's build directory: %w", err)
	}
	made := []string{".", repairsDir, repairDir(r.ID)}
	for _, d := range dirs {
		d = path.Join(dir, d)
		if err := in.root.MkdirAll(d, 0o750); err != nil {
			return fmt.Errorf("make the repair's build directory: %w", err)
		}
		made = append(made, d)
	}
	if cover != nil {
		if err := in.buildCover(dir, b, cover); err != nil {
			return err
		}
		if err := in.countRepaired(ctx, r.ID); err != nil {
			return err
		}
	}
	for i := range b.tracks {
		t := &b.tracks[i]
		var err error
		if r.Moves {
			err = in.copyFile(lib, dir, &t.builtFile, t.gateHash)
		} else {
			err = in.retagTrack(lib, dir, b, t, pictures(cover))
		}
		if err != nil {
			return err
		}
		if err := in.countRepaired(ctx, r.ID); err != nil {
			return err
		}
	}
	for i := range b.extras {
		if err := in.copyFile(lib, dir, &b.extras[i], nil); err != nil {
			return err
		}
		if err := in.countRepaired(ctx, r.ID); err != nil {
			return err
		}
	}
	for _, d := range made {
		if err := syncDir(in.root, d); err != nil {
			return err
		}
	}
	return nil
}

// copyFile copies f from the library into dir as it is, and records its
// hash and size. With want set, it refuses a file that hashes to
// anything else.
func (in *Intake) copyFile(lib *os.Root, dir string, f *builtFile, want []byte) error {
	name := path.Join(dir, f.name)
	if err := copyChecked(lib, f.staged, in.root, name, want); err != nil {
		return err
	}
	return hashFile(in.root, name, f)
}

// retagTrack copies b's track t from the library into dir, refusing a
// file that changed since its row was written, and replaces its pictures
// with pics. A write clears each tag it isn't handed, so the track takes
// the ones the copy carries, under those of the album's new release when
// it gets one.
func (in *Intake) retagTrack(lib *os.Root, dir string, b *built, t *builtTrack, pics []tagio.Picture) error {
	name := path.Join(dir, t.name)
	if err := copyChecked(lib, t.staged, in.root, name, t.gateHash); err != nil {
		return err
	}
	c, err := tagio.Parse(in.stagedPath(name))
	if err != nil {
		return fmt.Errorf("read the tags of %s: %w", t.staged, err)
	}
	t.tags = c.Tags()
	if b.release != nil {
		t.tags = b.releaseTags(t, t.tags)
	}
	return in.tagTrack(dir, t, pics)
}

// countRepaired records one file more of repair's build as written.
func (in *Intake) countRepaired(ctx context.Context, repair id.ID) error {
	return in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, _ int64) error {
		return catalog.CountRepairFile(ctx, tx, repair)
	})
}

// swap writes b's rows, closes r's entry done, and last, inside the same
// write, renames the album's directory out to staging and the build into
// the library. When the build can't move in, it puts the old directory
// back. It reports the repair stuck when the directories no longer match
// the rows that rolled back: the old one could not go back, or the
// write failed with the build already in.
func (in *Intake) swap(ctx context.Context, lib *os.Root, r catalog.Repair, b *built, rename renameFunc) (stuck bool, err error) {
	home, old := path.Join(r.Root, r.Dir), repairOldDir(r.ID)
	if err := makeParent(lib, b.home(), syncDir); err != nil {
		return false, err
	}
	err = in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if err := in.writeRepaired(ctx, tx, r, b); err != nil {
			return err
		}
		if err := catalog.CloseRepair(ctx, tx, r.ID, true, at); err != nil {
			return err
		}
		moved, err := moveDir(rename, lib, home, in.root, old)
		if !moved {
			return fmt.Errorf("move the album out: %w", err)
		}
		if err == nil {
			moved, err = moveDir(rename, in.root, repairBuildDir(r.ID), lib, b.home())
			if moved {
				stuck = true
				return err
			}
		}
		err = fmt.Errorf("move the repaired album in: %w", err)
		if _, back := moveDir(rename, in.root, old, lib, home); back != nil {
			stuck = true
			return errors.Join(err, fmt.Errorf("put the album back: %w", back))
		}
		return err
	})
	return stuck, err
}

// writeRepaired records in tx where the files of r's album lie and what
// they hold once b replaces them: on the album, on each track, and on
// each upload file the library took them from. A new release's names,
// credits, and ids go on the album and its tracks too.
func (in *Intake) writeRepaired(ctx context.Context, tx *store.Tx, r catalog.Repair, b *built) error {
	if err := catalog.RetagAlbum(ctx, tx, r.Album, r.Dir, b.album.CoverHash); err != nil {
		return err
	}
	if err := catalog.MoveAlbum(ctx, tx, r.Album, r.Collection, b.album.RelDir); err != nil {
		return err
	}
	if b.release != nil {
		for _, t := range b.tracks {
			if err := catalog.RenameTrack(ctx, tx, r.Album, t.track); err != nil {
				return err
			}
		}
		if err := catalog.RenameAlbum(ctx, tx, b.album); err != nil {
			return err
		}
	}
	for _, t := range b.tracks {
		if err := catalog.RetagTrack(ctx, tx, r.Album, t.track.ID, b.album.RelDir+"/"+t.name, t.hash, t.size); err != nil {
			return err
		}
	}
	return in.recordRepaired(ctx, tx, r, b)
}

// recordRepaired records in tx, on each upload file the library took a
// file of r's album from, the one b replaces it with. It reads every row
// before it writes one, since a new release may give one file the name
// another had.
func (in *Intake) recordRepaired(ctx context.Context, tx *store.Tx, r catalog.Repair, b *built) error {
	rows := make(map[string]id.ID)
	uploaded, err := tx.Query(ctx, `SELECT id, built_path FROM submission_files
		WHERE submission_id = ? AND built_path IS NOT NULL`, r.Submission)
	if err != nil {
		return fmt.Errorf("read the upload files of a repaired album: %w", err)
	}
	defer func() { _ = uploaded.Close() }()
	for uploaded.Next() {
		var file id.ID
		var built []byte
		if err := uploaded.Scan(&file, &built); err != nil {
			return fmt.Errorf("read an upload file of a repaired album: %w", err)
		}
		rows[string(built)] = file
	}
	if err := uploaded.Close(); err != nil {
		return fmt.Errorf("read the upload files of a repaired album: %w", err)
	}
	to := in.finalPath(b)
	for i, f := range b.files() {
		row, ok := rows[filepath.Join(in.cfg.Library, filepath.FromSlash(f.staged))]
		if !ok && i < len(b.tracks) {
			return fmt.Errorf("no upload file is recorded for repaired %s", f.name)
		}
		// An admin may have put another file beside the tracks.
		if !ok {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE submission_files SET built_path = ?, built_hash = ?, built_size = ? WHERE id = ?`,
			[]byte(filepath.Join(to, filepath.FromSlash(f.name))), f.hash, f.size, row); err != nil {
			return fmt.Errorf("record a repaired file: %w", err)
		}
	}
	return nil
}

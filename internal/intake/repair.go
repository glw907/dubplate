package intake

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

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
// admitter when more wait. A failure is logged and holds up no
// admission, so it returns none. rename moves the directories.
func (in *Intake) repairPass(ctx context.Context, rename renameFunc) {
	if in.cfg.Cover == nil {
		return
	}
	if err := in.queueCovers(ctx); err != nil {
		in.cfg.Log.Warn("intake: queueing cover repairs failed", "cause", err.Error())
	}
	r, ok, err := catalog.NextCoverRepair(ctx, in.cfg.Store)
	if err != nil {
		in.cfg.Log.Warn("intake: reading the repair queue failed", "cause", err.Error())
	}
	if err != nil || !ok {
		return
	}
	if err := in.repair(ctx, r, rename); err != nil {
		// The next pass comes at the next poke or sweep: one now would
		// meet the same failure at once.
		in.cfg.Log.Error("intake: a repair is unfinished", "repair", r.ID.String(), "album", r.Album.String(), "cause", err.Error())
		return
	}
	if _, more, err := catalog.NextCoverRepair(ctx, in.cfg.Store); err == nil && more {
		nudge(in.subs.admitWake)
	}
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
	for _, a := range albums {
		c, err := in.cfg.Cover(ctx, a.Submission, a.Release)
		if err != nil {
			errs = append(errs, fmt.Errorf("read the cover of album %s: %w", a.Album, err))
			continue
		}
		if c.Path == "" || bytes.Equal(c.Hash, a.CoverHash) || bytes.Equal(c.Hash, a.Refused) {
			continue
		}
		errs = append(errs, in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
			return catalog.QueueCoverRepair(ctx, tx, a.Album, c.Hash, at)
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
	// The repair's directory goes only once it is empty, so an old
	// directory put there is never removed with it.
	err = in.root.RemoveAll(repairBuildDir(r.ID))
	if err == nil {
		err = in.root.Remove(repairDir(r.ID))
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		in.cfg.Log.Warn("intake: a refused repair's build remains", "repair", r.ID.String(), "cause", err.Error())
	}
	return nil
}

// repairBuild is a repair's build with the directories of its album,
// each before those it holds.
type repairBuild struct {
	*built
	dirs []string
}

// buildRepair builds r's album under staging from the files the library
// holds, with the cover it keeps now in each track and as cover.jpg, and
// opens r's journal entry over it. The build holds no store lock
// (record 0097).
func (in *Intake) buildRepair(ctx context.Context, lib *os.Root, r catalog.Repair) (*built, error) {
	b, err := readRepair(lib, r)
	if err != nil {
		return nil, err
	}
	// The cover is read now, since it may have changed while r waited.
	cover, err := in.readCover(ctx, b.built)
	if err != nil {
		return nil, err
	}
	if cover == nil {
		return nil, errors.New("the library keeps no cover for the album any more")
	}
	b.setCover(cover)
	if err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		return catalog.StartCoverRepair(ctx, tx, r.ID, b.cover.hash, len(b.files())+1, at)
	}); err != nil {
		return nil, err
	}
	if err := in.writeRepair(ctx, lib, r, b, cover); err != nil {
		return nil, err
	}
	files := make([]catalog.RepairFile, 0, len(b.files())+1)
	for _, f := range append(b.files(), b.cover) {
		files = append(files, catalog.RepairFile{Path: []byte(f.name), Size: f.size, Hash: f.hash})
	}
	return b.built, in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		return catalog.OpenRepair(ctx, tx, r.ID, r.Dir, repairBuildDir(r.ID), r.Dir, files, at)
	})
}

// readRepair lists the directories and files of r's album in the
// library. It fails when a track's file is missing, or when the album
// holds anything but directories and regular files. The cover.jpg the
// library wrote is left out, since the build writes another.
func readRepair(lib *os.Root, r catalog.Repair) (*repairBuild, error) {
	b := &repairBuild{built: &built{sub: r.Submission, root: r.Root}}
	b.album.ID, b.album.ReleaseID, b.album.RelDir = r.Album, r.Release, r.Dir
	home := path.Join(r.Root, r.Dir)
	album, err := lib.OpenRoot(home)
	if err != nil {
		return nil, fmt.Errorf("open the album's directory: %w", err)
	}
	defer func() { _ = album.Close() }()
	found := map[string]bool{}
	err = fs.WalkDir(album.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			b.dirs = append(b.dirs, name)
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is no regular file", name)
		}
		found[name] = true
		isTrack := slices.ContainsFunc(r.Tracks, func(t catalog.RepairTrack) bool { return t.Name == name })
		if isTrack || name == coverName && r.CoverHash != nil {
			return nil
		}
		b.extras = append(b.extras, builtFile{staged: path.Join(home, name), name: name})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the album's directory: %w", err)
	}
	for _, t := range r.Tracks {
		if !found[t.Name] {
			return nil, fmt.Errorf("the album's directory holds no %s", t.Name)
		}
		b.tracks = append(b.tracks, builtTrack{
			staged: path.Join(home, t.Name), name: t.Name, gateHash: t.Hash,
			track: catalog.Track{ID: t.ID},
		})
	}
	return b, nil
}

// writeRepair writes b's files into r's build directory, counting each
// on r's entry, and syncs every directory it made.
func (in *Intake) writeRepair(ctx context.Context, lib *os.Root, r catalog.Repair, b *repairBuild, cover []byte) error {
	dir := repairBuildDir(r.ID)
	if err := in.root.RemoveAll(dir); err != nil {
		return fmt.Errorf("clear the repair's build directory: %w", err)
	}
	for _, d := range b.dirs {
		if err := in.root.MkdirAll(path.Join(dir, d), 0o750); err != nil {
			return fmt.Errorf("make the repair's build directory: %w", err)
		}
	}
	if err := in.buildCover(dir, b.built, cover); err != nil {
		return err
	}
	if err := in.countRepaired(ctx, r.ID); err != nil {
		return err
	}
	for i := range b.tracks {
		if err := in.retagTrack(lib, dir, &b.tracks[i], pictures(cover)); err != nil {
			return err
		}
		if err := in.countRepaired(ctx, r.ID); err != nil {
			return err
		}
	}
	for i := range b.extras {
		x := &b.extras[i]
		if err := copyChecked(lib, x.staged, in.root, path.Join(dir, x.name), nil); err != nil {
			return err
		}
		if err := hashFile(in.root, path.Join(dir, x.name), x); err != nil {
			return err
		}
		if err := in.countRepaired(ctx, r.ID); err != nil {
			return err
		}
	}
	made := []string{".", repairsDir, repairDir(r.ID)}
	for _, d := range b.dirs {
		made = append(made, path.Join(dir, d))
	}
	for _, d := range made {
		if err := syncDir(in.root, d); err != nil {
			return err
		}
	}
	return nil
}

// retagTrack copies t from the library into dir, refusing a file that
// changed since its row was written, and replaces its pictures with
// pics. A write clears each tag it isn't handed, so t takes the ones the
// copy carries.
func (in *Intake) retagTrack(lib *os.Root, dir string, t *builtTrack, pics []tagio.Picture) error {
	name := path.Join(dir, t.name)
	err := copyChecked(lib, t.staged, in.root, name, t.gateHash)
	if errors.Is(err, errStagedChanged) {
		return fmt.Errorf("%s no longer holds the bytes its row records", t.staged)
	}
	if err != nil {
		return err
	}
	c, err := tagio.Parse(in.stagedPath(name))
	if err != nil {
		return fmt.Errorf("read the tags of %s: %w", t.staged, err)
	}
	t.tags = c.Tags()
	return in.tagTrack(dir, t, pics)
}

// countRepaired records one file more of repair's build as written.
func (in *Intake) countRepaired(ctx context.Context, repair id.ID) error {
	return in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, _ int64) error {
		return catalog.CountRepairFile(ctx, tx, repair)
	})
}

// syncDir syncs directory name under root.
func syncDir(root *os.Root, name string) error {
	d, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("open %s to sync it: %w", name, err)
	}
	if err := errors.Join(d.Sync(), d.Close()); err != nil {
		return fmt.Errorf("sync %s: %w", name, err)
	}
	return nil
}

// swap writes b's rows, closes r's entry done, and last, inside the same
// write, renames the album's directory out to staging and the build into
// its place. When the build can't move in, it puts the old directory
// back. It reports the repair stuck when the directories no longer match
// the rows that rolled back: the old one could not go back, or the
// write failed with the build already in.
func (in *Intake) swap(ctx context.Context, lib *os.Root, r catalog.Repair, b *built, rename renameFunc) (stuck bool, err error) {
	home, old := path.Join(r.Root, r.Dir), repairOldDir(r.ID)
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
			moved, err = moveDir(rename, in.root, repairBuildDir(r.ID), lib, home)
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

// writeRepaired records in tx what the files of r's album hold once b is
// in their place: on the album, on each track, and on each upload file
// the library took them from.
func (in *Intake) writeRepaired(ctx context.Context, tx *store.Tx, r catalog.Repair, b *built) error {
	if err := catalog.RetagAlbum(ctx, tx, r.Album, r.Dir, b.album.CoverHash); err != nil {
		return err
	}
	for _, t := range b.tracks {
		if err := catalog.RetagTrack(ctx, tx, r.Album, t.track.ID, r.Dir+"/"+t.name, t.hash, t.size); err != nil {
			return err
		}
	}
	home := filepath.Join(in.cfg.Library, filepath.FromSlash(path.Join(r.Root, r.Dir)))
	for i, f := range b.files() {
		place := []byte(filepath.Join(home, filepath.FromSlash(f.name)))
		res, err := tx.Exec(ctx, `UPDATE submission_files SET built_path = ?, built_hash = ?, built_size = ?
			WHERE submission_id = ? AND built_path = ?`, place, f.hash, f.size, r.Submission, place)
		if err != nil {
			return fmt.Errorf("record a repaired file: %w", err)
		}
		found, err := store.Affected(res)
		if err != nil {
			return fmt.Errorf("record a repaired file: %w", err)
		}
		// Only a track must have come from an upload: an admin may have
		// put another file beside them.
		if !found && i < len(b.tracks) {
			return fmt.Errorf("record repaired %s: no upload file names it", f.name)
		}
	}
	return nil
}

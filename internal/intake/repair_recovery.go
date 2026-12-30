package intake

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// recoverRepairs settles each repair cut short (record 0097). One still
// building moved nothing, so it waits again. The open one is finished or
// undone. A failure is logged and holds up no admission, so it returns
// none, and an entry left open keeps other repairs from starting until a
// later pass settles it. Last, it removes the folders of closed repairs
// whose albums are in the library.
func (in *Intake) recoverRepairs(ctx context.Context) {
	if err := in.requeueBuilding(ctx); err != nil && ctx.Err() == nil {
		in.cfg.Log.Error("intake: a repair stopped while building can't be queued again", "cause", err.Error())
	}
	r, open, err := catalog.FindOpenRepair(ctx, in.cfg.Store)
	if err != nil {
		if ctx.Err() == nil {
			in.cfg.Log.Error("intake: the open repair can't be read", "cause", err.Error())
		}
		return
	}
	unsettled := ""
	if open {
		if err := in.settleRepair(ctx, r); err != nil {
			unsettled = r.ID.String()
			if ctx.Err() == nil {
				in.cfg.Log.Error("intake: a repair is unfinished", "repair", unsettled, "album", r.Album.String(), "cause", err.Error())
			}
		}
	}
	if err := in.cleanRepairs(ctx, unsettled); err != nil {
		in.cfg.Log.Warn("intake: old repair files remain", "cause", err.Error())
	}
}

// requeueBuilding returns each repair that stopped while building to the
// queue. It reads first, so a pass with none takes no write lock.
func (in *Intake) requeueBuilding(ctx context.Context) error {
	repairs, err := catalog.BuildingRepairs(ctx, in.cfg.Store)
	if err != nil || len(repairs) == 0 {
		return err
	}
	return in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		for _, repair := range repairs {
			if err := catalog.RequeueRepair(ctx, tx, repair, at); err != nil {
				return err
			}
		}
		return nil
	})
}

// cleanRepairs clears the folder of each closed repair. unsettled is the
// open repair's, which the pass has logged already.
func (in *Intake) cleanRepairs(ctx context.Context, unsettled string) error {
	entries, err := fs.ReadDir(in.root.FS(), repairsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("list the repairs' directory: %w", err)
	}
	var errs []error
	for _, e := range entries {
		if e.Name() != unsettled {
			errs = append(errs, in.cleanRepair(ctx, e.Name()))
		}
	}
	return errors.Join(errs...)
}

// cleanRepair removes the folder called name when its repair is closed and
// the repair's album is in the library. Any other may hold an album's only
// copy, since a restored database can be older or newer than the files
// beside it, so it is kept and logged.
func (in *Intake) cleanRepair(ctx context.Context, name string) error {
	folder := path.Join(repairsDir, name)
	closed := false
	repair, err := id.Parse(name)
	if err == nil {
		if closed, err = catalog.RepairClosed(ctx, in.cfg.Store, repair); err != nil {
			return fmt.Errorf("keep %s: %w", folder, err)
		}
	}
	if !closed {
		in.cfg.Log.Warn("intake: kept the folder of a repair that never finished", "folder", folder)
		return nil
	}
	if !in.albumPlaced(ctx, repair) {
		return nil
	}
	return in.root.RemoveAll(folder)
}

// albumPlaced reports whether the library holds the whole album of
// repair, so that the repair's files in staging aren't its only copy. The
// caller keeps them when it doesn't, or when that can't be read, and the
// log says so.
func (in *Intake) albumPlaced(ctx context.Context, repair id.ID) bool {
	folder := repairDir(repair)
	album, err := catalog.RepairPlace(ctx, in.cfg.Store, repair)
	if err != nil {
		in.cfg.Log.Warn("intake: kept the folder of a repair, whose album can't be read", "folder", folder, "cause", err.Error())
		return false
	}
	if err := in.checkPlaced(album.Tracks); err != nil {
		in.cfg.Log.Warn("intake: kept the folder of a repair, whose album isn't whole in the library", "folder", folder,
			"state", album.State, "place", filepath.Join(in.cfg.Library, album.Dir), "cause", err.Error())
		return false
	}
	return true
}

// checkPlaced confirms that the library holds a regular file, and not an
// empty one, at each of tracks, an album's paths under it. An album
// without a track has nothing to confirm it by, and fails.
func (in *Intake) checkPlaced(tracks []string) error {
	if len(tracks) == 0 {
		return errors.New("the database lists no track of the album")
	}
	lib, err := os.OpenRoot(in.cfg.Library)
	if err != nil {
		return fmt.Errorf("open the library: %w", err)
	}
	defer func() { _ = lib.Close() }()
	for _, track := range tracks {
		info, err := lib.Lstat(track)
		if err != nil {
			return fmt.Errorf("look for a track: %w", err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s isn't a regular file", track)
		}
		if info.Size() == 0 {
			return fmt.Errorf("%s is empty", track)
		}
	}
	return nil
}

// settleRepair finishes or undoes open repair r by where its album's old
// directory lies. That is read from staging, since the library's place
// for it may already hold the build. With the old directory never moved,
// r waits again. With it in staging, r's build goes in when it is as
// recorded and its place is free, and the old directory goes back when
// not. An error leaves r open.
func (in *Intake) settleRepair(ctx context.Context, r catalog.UnfinishedRepair) error {
	lib, err := os.OpenRoot(in.cfg.Library)
	if err != nil {
		return fmt.Errorf("open the library: %w", err)
	}
	defer func() { _ = lib.Close() }()
	movedOut, err := present(in.root, repairOldDir(r.ID))
	if err != nil {
		return err
	}
	if !movedOut {
		home, err := present(lib, path.Join(r.Root, r.Dir))
		if err != nil {
			return err
		}
		if !home {
			// The build may be the album's last copy, or the library's disk
			// may be away.
			return errors.New("the album is neither in the library nor in staging")
		}
		kept, err := present(in.root, repairDir(r.ID))
		if err != nil {
			return err
		}
		if kept {
			// An undo may have put it back and stopped before the sync.
			if err := syncMoved(in.root, repairOldDir(r.ID), lib, path.Join(r.Root, r.Dir)); err != nil {
				return err
			}
		}
		if err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
			return catalog.RequeueRepair(ctx, tx, r.ID, at)
		}); err != nil {
			return err
		}
		in.removeBuild(ctx, r.ID)
		return nil
	}

	// Dropping the artist's only other album removes the artist's directory
	// (see takeBack), and both ways to settle r open it.
	if err := makeParent(lib, path.Join(r.Root, r.Dir), syncDir); err != nil {
		return err
	}
	staged, err := present(in.root, repairBuildDir(r.ID))
	if err != nil {
		return err
	}
	place := path.Join(r.FinalRoot, r.Final)
	placed, err := present(lib, place)
	if err != nil {
		return err
	}
	held, err := catalog.DirHeld(ctx, in.cfg.Store, r.Collection, r.Album, r.Final)
	if err != nil {
		return err
	}
	root, dir := in.root, repairBuildDir(r.ID)
	switch {
	case held || staged && placed:
		return in.undoRepair(ctx, lib, r, false, fmt.Errorf("the build's place %s is taken", place))
	case !staged && !placed:
		return in.undoRepair(ctx, lib, r, false, errors.New("the build is lost"))
	case placed:
		root, dir = lib, place
	}
	b, err := in.fitBuild(ctx, root, dir, r)
	if errors.Is(err, errBuildUnfit) {
		return in.undoRepair(ctx, lib, r, placed, err)
	}
	if err != nil {
		return err
	}
	return in.finishRepair(ctx, lib, r, b, staged)
}

// fitBuild returns r's build, which lies at dir under root, and fails
// with errBuildUnfit when its files are not as recorded or when another
// album took its place since.
func (in *Intake) fitBuild(ctx context.Context, root *os.Root, dir string, r catalog.UnfinishedRepair) (*built, error) {
	b, err := in.recordedRepair(r)
	if err != nil {
		return nil, err
	}
	// An album admitted since the build opened may bar r, which would then
	// fail at every pass.
	if err := in.checkFree(ctx, r.Repair); errors.Is(err, errAlbumTaken) {
		return nil, fmt.Errorf("%w: %w", errBuildUnfit, err)
	} else if err != nil {
		return nil, err
	}
	stray, err := checkFiles(root, dir, b.allFiles())
	if err != nil {
		return nil, err
	}
	if stray != nil {
		return nil, fmt.Errorf("%w: its record holds no %s", errBuildUnfit, coverName)
	}
	return b, nil
}

// recordedRepair is r's build as its journal entry records it. A record
// without each of the album's tracks is unfit, and so is one without the
// cover r wrote. A move writes none and keeps any cover.jpg among the
// other files.
func (in *Intake) recordedRepair(r catalog.UnfinishedRepair) (*built, error) {
	b, err := in.repairedAlbum(r.Repair)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errBuildUnfit, err)
	}
	b.album.RelDir = r.Final
	if !r.Moves {
		b.album.CoverHash = r.BuiltCover
	}
	files := make(map[string]builtFile, len(r.Files))
	for _, f := range r.Files {
		name := string(f.Path)
		files[name] = builtFile{staged: path.Join(r.Root, r.Dir, name), name: name, hash: f.Hash, size: f.Size}
	}
	for i := range b.tracks {
		t := &b.tracks[i]
		f, ok := files[t.name]
		if !ok {
			return nil, fmt.Errorf("%w: its record holds no %s", errBuildUnfit, t.name)
		}
		delete(files, t.name)
		t.hash, t.size = f.hash, f.size
	}
	if r.BuiltCover != nil {
		cover, ok := files[coverName]
		if !ok {
			return nil, fmt.Errorf("%w: its record holds no %s", errBuildUnfit, coverName)
		}
		delete(files, coverName)
		b.cover = &cover
	}
	for _, f := range files {
		b.extras = append(b.extras, f)
	}
	return b, nil
}

// finishRepair writes the rows of r's album over b and closes r done,
// and moves b into the library last, inside that write, when it is still
// staged. The renames that ran before r was cut short are synced first,
// so the rows never commit over one that is not on disk.
func (in *Intake) finishRepair(ctx context.Context, lib *os.Root, r catalog.UnfinishedRepair, b *built, staged bool) error {
	if err := syncMoved(lib, path.Join(r.Root, r.Dir), in.root, repairOldDir(r.ID)); err != nil {
		return err
	}
	var err error
	if staged {
		err = makeParent(lib, b.home(), syncDir)
	} else {
		err = syncMoved(in.root, repairBuildDir(r.ID), lib, b.home())
	}
	if err != nil {
		return err
	}
	err = in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if err := in.writeRepaired(ctx, tx, r.Repair, b); err != nil {
			return err
		}
		if err := catalog.CloseRepair(ctx, tx, r.ID, true, at); err != nil {
			return err
		}
		if !staged {
			return nil
		}
		if _, err := moveDir(fsys.RenameNoReplace, in.root, repairBuildDir(r.ID), lib, b.home()); err != nil {
			return fmt.Errorf("move the repaired album in: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	in.cfg.Log.Info("intake: finished a repair cut short", "repair", r.ID.String(), "album", r.Album.String())
	return nil
}

// undoRepair puts the old directory of r's album back and closes r
// refused for cause. With removeNew set, the directory at the build's
// place is r's, and goes first. An artist's directory left empty there
// goes too.
func (in *Intake) undoRepair(ctx context.Context, lib *os.Root, r catalog.UnfinishedRepair, removeNew bool, cause error) error {
	place := path.Join(r.FinalRoot, r.Final)
	if removeNew {
		if err := lib.RemoveAll(place); err != nil {
			return fmt.Errorf("remove the unfit build: %w", err)
		}
		if err := syncDir(lib, path.Dir(place)); err != nil {
			return err
		}
	}
	if _, err := moveDir(fsys.RenameNoReplace, in.root, repairOldDir(r.ID), lib, path.Join(r.Root, r.Dir)); err != nil {
		return errors.Join(cause, fmt.Errorf("put the album back: %w", err))
	}
	removeEmptyParent(lib, place)
	return in.refuseRepair(ctx, r.Repair, cause)
}

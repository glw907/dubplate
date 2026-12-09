package intake

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"

	"github.com/tus/tusd/v2/pkg/handler"
)

// A tusStore wraps the tus filestore between tusd and the disk. tusd
// writes the text of any store error that is not a [handler.Error] into
// its 500's body, and the filestore's errors name the staging path, so
// the wrapper logs each such error and hands tusd errTusInternal in its
// place. It also serializes creates of one upload id and refuses one
// whose upload exists: the filestore creates with O_TRUNC, so a second
// create would empty an upload the first one filled. The lock is the
// store's, so one staging directory takes one tusStore.
type tusStore struct {
	store handler.DataStore
	log   *slog.Logger

	mu       sync.Mutex
	creating map[string]*idLock
}

// An idLock serializes the creates of one upload id. waiters counts
// the creates holding or waiting on it, so the last one out removes it.
type idLock struct {
	sync.Mutex
	waiters int
}

func newTusStore(store handler.DataStore, log *slog.Logger) *tusStore {
	return &tusStore{store: store, log: log, creating: map[string]*idLock{}}
}

// NewUpload implements [handler.DataStore].
func (s *tusStore) NewUpload(ctx context.Context, info handler.FileInfo) (handler.Upload, error) {
	unlock := s.lock(info.ID)
	defer unlock()
	switch _, err := s.store.GetUpload(ctx, info.ID); {
	case err == nil:
		return nil, errTusUploadExists
	case !errors.Is(err, handler.ErrNotFound):
		return nil, s.fault("read", info.ID, err)
	}
	upload, err := s.store.NewUpload(ctx, info)
	if err != nil {
		return nil, s.fault("create", info.ID, err)
	}
	return &tusUpload{upload: upload, store: s, id: info.ID}, nil
}

// GetUpload implements [handler.DataStore].
func (s *tusStore) GetUpload(ctx context.Context, upload string) (handler.Upload, error) {
	u, err := s.store.GetUpload(ctx, upload)
	if err != nil {
		return nil, s.fault("read", upload, err)
	}
	return &tusUpload{upload: u, store: s, id: upload}, nil
}

// lock takes the create lock for upload id and returns its release.
func (s *tusStore) lock(id string) (unlock func()) {
	s.mu.Lock()
	l := s.creating[id]
	if l == nil {
		l = &idLock{}
		s.creating[id] = l
	}
	l.waiters++
	s.mu.Unlock()

	l.Lock()
	return func() {
		l.Unlock()
		s.mu.Lock()
		if l.waiters--; l.waiters == 0 {
			delete(s.creating, id)
		}
		s.mu.Unlock()
	}
}

// fault returns err unchanged when it is a [handler.Error], whose text
// tusd composed and which names no path. Any other error is logged with
// the operation and upload, and answers errTusInternal.
func (s *tusStore) fault(op, upload string, err error) error {
	if _, ok := errors.AsType[handler.Error](err); ok {
		return err
	}
	s.log.Error("tus store failed", "op", op, "upload", upload, "error", err)
	return errTusInternal
}

// A tusUpload is one upload of a [tusStore], each of whose errors passes
// through the store's fault. It hides the filestore upload's optional
// interfaces (termination, concatenation, deferred length), which the
// mount leaves off; enabling one means forwarding it here.
type tusUpload struct {
	upload handler.Upload
	store  *tusStore
	id     string
}

func (u *tusUpload) WriteChunk(ctx context.Context, offset int64, src io.Reader) (int64, error) {
	n, err := u.upload.WriteChunk(ctx, offset, src)
	if err != nil {
		return n, u.store.fault("write", u.id, err)
	}
	return n, nil
}

func (u *tusUpload) GetInfo(ctx context.Context) (handler.FileInfo, error) {
	info, err := u.upload.GetInfo(ctx)
	if err != nil {
		return info, u.store.fault("read info", u.id, err)
	}
	return info, nil
}

func (u *tusUpload) GetReader(ctx context.Context) (io.ReadCloser, error) {
	r, err := u.upload.GetReader(ctx)
	if err != nil {
		return nil, u.store.fault("read", u.id, err)
	}
	return r, nil
}

func (u *tusUpload) FinishUpload(ctx context.Context) error {
	if err := u.upload.FinishUpload(ctx); err != nil {
		return u.store.fault("finish", u.id, err)
	}
	return nil
}

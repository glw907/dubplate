package pictures

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/glw907/dubplate/internal/ops"
)

// sizeCall is what one Sized call answered.
type sizeCall struct {
	data []byte
	err  error
}

// holdSizing gives the test's synctest bubble a sizing slot and queue of
// its own, takes the slot, and returns the function that frees it.
func holdSizing(t *testing.T) (free func()) {
	t.Helper()
	slot, waiters := sizeSlot, sizeWaiters
	t.Cleanup(func() {
		// The test's context has ended, so every call still waiting
		// returns, and it must release the channels it took.
		synctest.Wait()
		sizeSlot, sizeWaiters = slot, waiters
	})
	sizeSlot = make(chan struct{}, cap(slot))
	sizeWaiters = make(chan struct{}, cap(waiters))
	sizeSlot <- struct{}{}
	return func() { <-sizeSlot }
}

// putPicture stores data as s's file for hash. It removes any file
// already there rather than writing over it, so a call that opened that
// one early goes on reading the old bytes.
func putPicture(t *testing.T, s *Store, hash, data []byte) {
	t.Helper()
	if err := os.Remove(s.path(hex.EncodeToString(hash))); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err := s.writeFile(normalized{hash: [sha256.Size]byte(hash), jpeg: data}); err != nil {
		t.Fatal(err)
	}
}

// startSizing starts n calls to Sized at a side of 100, and returns once
// each has answered or waits. The channel holds every answer.
func startSizing(ctx context.Context, s *Store, hash []byte, n int) <-chan sizeCall {
	calls := make(chan sizeCall, n)
	for range n {
		go func() {
			data, err := s.Sized(ctx, hash, 100)
			calls <- sizeCall{data, err}
		}()
	}
	synctest.Wait()
	return calls
}

func wantBusy(t *testing.T, who string, err error) {
	t.Helper()
	opsErr, ok := errors.AsType[*ops.Error](err)
	if !ok || opsErr.Code != ops.CodeUnavailable || opsErr.Detail != ops.DetailBusy {
		t.Errorf("%s answers error %v, want unavailable with busy", who, err)
	}
}

// TestSizingQueueBound proves 64 calls wait for a held sizing slot, the
// next answers busy, no waiter reads its file before it has the slot,
// and a waiter gives up after 20 s. Fixture state: a stored 150 x 100
// picture, which a 100 x 150 one replaces while the calls wait, so a
// call that read early answers the first one's shape; the other cases'
// calls name no stored file.
func TestSizingQueueBound(t *testing.T) {
	first, second := encodeJPEG(t, gradient(150, 100)), encodeJPEG(t, gradient(100, 150))
	hash := sha256Of(first)

	t.Run("waiters up to the bound", func(t *testing.T) {
		s := &Store{dir: t.TempDir()}
		putPicture(t, s, hash, first)
		synctest.Test(t, func(t *testing.T) {
			free := holdSizing(t)
			calls := startSizing(t.Context(), s, hash, 64)
			if got := len(calls); got != 0 {
				t.Fatalf("%d of 64 calls answered while the slot was held, the first with error %v; want all to wait", got, (<-calls).err)
			}
			over := startSizing(t.Context(), s, hash, 1)
			if len(over) != 1 {
				t.Error("the 65th call waits, want it to answer busy at once")
			} else {
				wantBusy(t, "the 65th call", (<-over).err)
			}
			if data, err := s.Sized(t.Context(), hash, 0); err != nil || !bytes.Equal(data, first) {
				t.Errorf("Sized() with no side answers %d bytes, error %v; want the stored %d with no wait", len(data), err, len(first))
			}

			putPicture(t, s, hash, second)
			free()
			early := 0
			for range 64 {
				c := <-calls
				if c.err != nil {
					t.Fatalf("a waiter answered error %v once the slot was free", c.err)
				}
				cfg, err := jpeg.DecodeConfig(bytes.NewReader(c.data))
				if err != nil {
					t.Fatalf("a waiter's answer is no JPEG: %v", err)
				}
				if got := image.Pt(cfg.Width, cfg.Height); got != image.Pt(67, 100) {
					early++
				}
			}
			if early != 0 {
				t.Errorf("%d of 64 waiters read their file before they had the slot", early)
			}
		})
	})

	t.Run("a canceled waiter gives up its place", func(t *testing.T) {
		s := &Store{dir: t.TempDir()}
		synctest.Test(t, func(t *testing.T) {
			free := holdSizing(t)
			waiting := startSizing(t.Context(), s, hash, 63)
			ctx, cancel := context.WithCancel(t.Context())
			gone := startSizing(ctx, s, hash, 1)
			cancel()
			if err := (<-gone).err; !errors.Is(err, context.Canceled) {
				t.Errorf("the canceled waiter answered %v, want context.Canceled", err)
			}
			next := startSizing(t.Context(), s, hash, 1)
			if len(next) != 0 {
				t.Errorf("a call after the cancel answered %v, want it to take the freed place", (<-next).err)
			}
			free()
			for range 63 {
				if err := (<-waiting).err; err != nil {
					t.Errorf("a waiter answered error %v once the slot was free", err)
				}
			}
			synctest.Wait()
			if len(sizeSlot) != 0 || len(sizeWaiters) != 0 {
				t.Errorf("slot holds %d and queue %d after every call ended, want 0 and 0", len(sizeSlot), len(sizeWaiters))
			}
		})
	})

	t.Run("a waiter gives up after 20 s", func(t *testing.T) {
		s := &Store{dir: t.TempDir()}
		synctest.Test(t, func(t *testing.T) {
			free := holdSizing(t)
			start := time.Now()
			_, err := s.Sized(t.Context(), hash, 100)
			wantBusy(t, "the waiter", err)
			if waited := time.Since(start); waited != 20*time.Second {
				t.Errorf("the waiter gave up after %v, want 20s", waited)
			}
			free()
			if len(sizeWaiters) != 0 {
				t.Error("the waiter kept its place after it gave up")
			}
		})
	})
}

// TestFitSide proves a size keeps its shape and brings its longer side,
// across or down, to at most side, and never grows.
func TestFitSide(t *testing.T) {
	tests := []struct {
		name         string
		w, h, side   int
		wantW, wantH int
	}{
		{"landscape", 600, 400, 300, 300, 200},
		{"portrait", 400, 600, 300, 200, 300},
		{"square", 1500, 1500, 64, 64, 64},
		{"a sliver keeps a pixel", 1500, 2, 30, 30, 1},
		{"already within side", 200, 100, 300, 200, 100},
		{"no side", 600, 400, 0, 600, 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, h := fitSide(tt.w, tt.h, tt.side)
			if w != tt.wantW || h != tt.wantH {
				t.Errorf("fitSide(%d, %d, %d) = %d x %d, want %d x %d", tt.w, tt.h, tt.side, w, h, tt.wantW, tt.wantH)
			}
		})
	}
}

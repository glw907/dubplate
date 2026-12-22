package share

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
)

// shareStoreToken derives a share's token under a key of 32 bytes of
// seed, the shape of record 0093's derivation, so two seeds stand for a
// key and its replacement.
func shareStoreToken(seed byte) func(id.ID) [16]byte {
	key := make([]byte, 32)
	for i := range key {
		key[i] = seed
	}
	return func(share id.ID) [16]byte {
		mac := hmac.New(sha256.New, key)
		mac.Write(share[:])
		return [16]byte(mac.Sum(nil))
	}
}

// TestShareLinkDerived proves a share's link is derived rather than
// stored: the token Create answers resolves on the route, List answers
// the same token, and under a replaced key List leaves the share out
// while its old link still serves. Fixture state: bo's share of one song,
// made under the first key.
func TestShareLinkDerived(t *testing.T) {
	f := newRouteFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	resolves := func() int {
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/dubplate/share/"+f.share.Token, nil))
		return w.Code
	}

	if got := resolves(); got != http.StatusOK {
		t.Fatalf("Create's token on the route = %d, want 200", got)
	}
	list, err := f.svc.List(ctx, "bo")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].ID != f.share.ID || list[0].Token != f.share.Token {
		t.Fatalf("List = %+v, want the one share with token %s", list, f.share.Token)
	}

	replaced := New(Config{Store: f.h, Now: time.Now, Token: shareStoreToken(2)})
	list, err = replaced.List(ctx, "bo")
	if err != nil {
		t.Fatalf("List under a second key: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("List under a second key = %+v, want no share", list)
	}
	if got := resolves(); got != http.StatusOK {
		t.Errorf("the first token after the key changed = %d, want 200", got)
	}

	none := New(Config{Store: f.h, Now: time.Now})
	if list, err := none.List(ctx, "bo"); err != nil || len(list) != 0 {
		t.Errorf("List with no key = %+v, %v; want no share", list, err)
	}
	if _, err := none.Create(context.Background(), "bo", []string{f.track.String()}, "", time.Time{}); err == nil {
		t.Error("Create with no key made a share")
	}
}

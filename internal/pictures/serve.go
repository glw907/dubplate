package pictures

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/identity"
)

// A Viewer is the member a request's session verified as, and whether
// they are an admin.
type Viewer struct {
	UserID identity.UserID
	Admin  bool
}

type viewerKey struct{}

// WithViewer returns ctx carrying v, for [Store.Handler] to read.
func WithViewer(ctx context.Context, v Viewer) context.Context {
	return context.WithValue(ctx, viewerKey{}, v)
}

// Handler answers GET and HEAD for prefix + "/pictures/<sha256>.jpg"
// with a stored picture's bytes, the hash in lowercase hex, unless it is
// the cover of albums none of which the viewer can see, and for
// prefix + "/pictures/candidates/<candidate_id>.jpg" with a candidate's,
// to the member whose search found it alone. Any other name, a hash with
// no row, a hidden cover, and a candidate that is gone or another
// member's answer one 404, never cached, since the same name may answer
// another member; any other method answers 405. The handler verifies no
// session: its caller mounts it behind one and passes the [Viewer]
// through [WithViewer].
func (s *Store) Handler(prefix string) http.Handler {
	base := prefix + "/" + leafName + "/"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, base)
		if cid, isCandidate := strings.CutPrefix(rest, "candidates/"); ok && isCandidate {
			s.serveCandidate(w, r, cid)
			return
		}
		name, jpg := strings.CutSuffix(rest, ".jpg")
		hash, err := hex.DecodeString(name)
		// Only the lowercase spelling names a picture, so each has one
		// URL and one ETag.
		if !ok || !jpg || err != nil || len(hash) != sha256.Size || name != strings.ToLower(name) {
			notFound(w, r)
			return
		}
		// A picture kept as an artist's photo is every member's to see,
		// whatever album also carries it.
		var photo, hidden bool
		err = s.h.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM artist_photos r WHERE r.picture_id = p.id)
			FROM pictures p WHERE p.hash = ?`, hash).Scan(&photo)
		if errors.Is(err, sql.ErrNoRows) {
			notFound(w, r)
			return
		}
		if err == nil && !photo {
			hidden, err = s.hidden(r.Context(), hash)
		}
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		if hidden {
			notFound(w, r)
			return
		}
		f, err := os.Open(s.path(hex.EncodeToString(hash)))
		if err != nil {
			notFound(w, r)
			return
		}
		defer func() { _ = f.Close() }()
		setImageHeaders(w, "private, max-age=31536000, immutable", name)
		http.ServeContent(w, r, "", time.Time{}, f)
	})
}

// notFound answers the route's one 404. It turns on who asks, so nothing
// between the server and a member may keep it.
func notFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	http.NotFound(w, r)
}

// hidden reports whether the picture whose hash is hash is the cover of
// albums that all sit in collections ctx's viewer cannot see. An admin
// is held to the same rule, and a request with no viewer sees the group
// collections alone.
func (s *Store) hidden(ctx context.Context, hash []byte) (bool, error) {
	v, _ := ctx.Value(viewerKey{}).(Viewer)
	viewer, err := catalog.ViewerOf(ctx, s.h, v.UserID)
	if err != nil {
		return false, err
	}
	return catalog.CoverHidden(ctx, s.h, viewer, hash)
}

// setImageHeaders sets the headers every picture answer carries, a
// stored picture's or a candidate's, with cache as its Cache-Control and
// tag as its ETag.
func setImageHeaders(w http.ResponseWriter, cache, tag string) {
	h := w.Header()
	h.Set("Content-Type", "image/jpeg")
	h.Set("Cache-Control", cache)
	h.Set("ETag", `"`+tag+`"`)
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
}

// serveCandidate answers the candidate named rest, "<candidate_id>.jpg",
// to the member whose search found it, while they may still change the
// row it was found for: an admin demoted since the search no longer
// sees one found for another member's row.
func (s *Store) serveCandidate(w http.ResponseWriter, r *http.Request, rest string) {
	cid, jpg := strings.CutSuffix(rest, ".jpg")
	v, signed := r.Context().Value(viewerKey{}).(Viewer)
	if !jpg || !signed || v.UserID.IsZero() {
		notFound(w, r)
		return
	}
	c, ok := candidatesOf(s).get(cid, v.UserID)
	if !ok {
		notFound(w, r)
		return
	}
	table := "artist_photos"
	if c.target.cover {
		table = "covers"
	}
	var owner *identity.UserID
	err := s.h.QueryRow(r.Context(), `SELECT user_id FROM `+table+` WHERE id = ?`, c.target.row).Scan(&owner)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		notFound(w, r)
		return
	case err != nil:
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	case !canChange(v.Admin, v.UserID, owner):
		notFound(w, r)
		return
	}
	setImageHeaders(w, "no-store", cid)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(c.pic.jpeg))
}

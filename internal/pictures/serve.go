package pictures

import (
	"database/sql"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"
)

// Handler answers GET and HEAD for prefix + "/pictures/<sha256>.jpg"
// with a stored picture's bytes, the hash in lowercase hex. Any other
// name, and a hash with no row, answers 404; any other method answers
// 405. The handler checks no session: its caller mounts it behind one.
func (s *Store) Handler(prefix string) http.Handler {
	base := prefix + "/" + leafName + "/"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, base)
		name, jpg := strings.CutSuffix(rest, ".jpg")
		if !ok || !jpg || !isHash(name) {
			http.NotFound(w, r)
			return
		}
		var one int
		err := s.h.QueryRow(r.Context(), `SELECT 1 FROM pictures WHERE hash = unhex(?)`, name).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		f, err := os.Open(s.path(name))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer func() { _ = f.Close() }()
		h := w.Header()
		h.Set("Content-Type", "image/jpeg")
		h.Set("Cache-Control", "private, max-age=31536000, immutable")
		h.Set("ETag", `"`+name+`"`)
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		http.ServeContent(w, r, "", time.Time{}, f)
	})
}

// isHash reports whether s is a SHA-256 in lowercase hex.
func isHash(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

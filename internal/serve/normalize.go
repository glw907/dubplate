package serve

import (
	"net/http"
	"net/url"
	"strings"
)

// maxPathBytes bounds the request path rule 5 admits, inclusive and
// measured on the bytes the client sent: room for a deep catalog path
// under the prefix, while an oversized path never reaches the prefix
// match.
const maxPathBytes = 2048

// normalize returns a layer that refuses every request breaking one of
// eight path rules and hands every other request to next untouched.
// prefix is the owned prefix rule 8 compares against. The layer is a
// gate, never a rewriter: an admitted request reaches next with the
// path it arrived on, byte for byte, and no route or prefix decision
// sees a refused one.
//
// normalize wraps the mux and is never registered on it, since
// [http.ServeMux] cleans a path and redirects before any route runs.
//
// The eight rules:
//
//  1. No percent-encoding: r.URL.EscapedPath() must equal r.URL.Path.
//     RawPath is never the basis, since net/url leaves it empty for a
//     path needing no escaping. The rule refuses %2F, %5C, and %2E%2E,
//     and a benign encoded byte such as /%E2%98%83 too, by policy: every
//     route is a literal path, and admitting some encodings means
//     choosing which at the one place a wrong choice is invisible.
//  2. No "." or ".." segment, refused rather than cleaned, since a
//     handler behind the shell may clean differently.
//  3. No doubled separator. A single trailing separator is admitted, so
//     "/dubplate/x/" passes and "/dubplate//x" is refused.
//  4. No backslash, which a handler's router may read as a separator.
//     net/url escapes one today, so rule 1 refuses it first; this rule
//     holds should that change.
//  5. No path past maxPathBytes.
//  6. No path that fails to begin with a separator. A CONNECT request
//     has an empty path, which every other rule passes vacuously. An
//     absolute-form target arrives with its path and routes normally.
//  7. No semicolon in any segment. Some routers and servlet containers
//     read one as the start of path parameters and route on what comes
//     before it, so a front and a handler would disagree on the path.
//  8. No owned prefix spelled in another case. A path whose leading
//     segments equal the prefix only under case folding names dubplate
//     to a case-insensitive front and nothing to the shell's mux.
//
// Rule 5 answers 414 and every other rule 400, so a client cannot tell
// which smuggling rule refused it.
func normalize(prefix string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if status, refused := pathRefusal(r.URL, prefix); refused {
				refuse(w, r, status)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// pathRefusal reports the status u is refused with, and whether it is
// refused at all. Rule 6 runs first, since an empty path passes every
// later rule, and the length bound before the content rules, so an
// oversized path gets its own status.
func pathRefusal(u *url.URL, prefix string) (int, bool) {
	escaped := u.EscapedPath()

	if !strings.HasPrefix(u.Path, "/") {
		return http.StatusBadRequest, true
	}
	if len(escaped) > maxPathBytes {
		return http.StatusRequestURITooLong, true
	}
	if escaped != u.Path {
		return http.StatusBadRequest, true
	}
	if strings.ContainsAny(u.Path, `\;`) {
		return http.StatusBadRequest, true
	}
	if foldedPrefix(u.Path, prefix) {
		return http.StatusBadRequest, true
	}

	if dot, doubled := segmentFault(u.Path); dot || doubled {
		return http.StatusBadRequest, true
	}
	return 0, false
}

// segmentFault reports the first segment fault in path, which begins
// with a separator: a "." or ".." segment, or a doubled separator.
func segmentFault(path string) (dot, doubled bool) {
	segments := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i, segment := range segments {
		switch segment {
		case ".", "..":
			return true, false
		case "":
			if i != len(segments)-1 {
				return false, true
			}
		}
	}
	return false, false
}

// foldedPrefix reports whether path begins with prefix, on a segment
// boundary, under case folding and not byte for byte.
func foldedPrefix(path, prefix string) bool {
	if len(path) < len(prefix) {
		return false
	}
	head, rest := path[:len(prefix)], path[len(prefix):]
	if rest != "" && rest[0] != '/' {
		return false
	}
	return head != prefix && strings.EqualFold(head, prefix)
}

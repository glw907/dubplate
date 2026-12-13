// Package tokens keeps the picture sources' tokens: one file a source in
// the tokens leaf of the server's state directory, mode 0600 in a 0700
// leaf, written only after the source's service accepts the values. A
// token lives in no settings row, store snapshot, or backup, and no
// error this package returns carries one, so a caller may log or answer
// any of them as is.
package tokens

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/atomicfile"
)

// The refusals a save can meet. None names the source or a value, since
// either may be text a caller typed into the wrong field.
var (
	// ErrUnknownSource is a source outside the closed set.
	ErrUnknownSource = errors.New("no source by that name takes a token")

	// ErrInvalidValues is a value the source does not name, a missing
	// one, or one of the wrong shape.
	ErrInvalidValues = errors.New("the values do not have the source's shape")

	// ErrRefused is the service answering that the values are wrong.
	ErrRefused = errors.New("the service refused the values")

	// ErrUnavailable is a service that gave no clear answer: no
	// response, a throttle, a server error, or a redirect.
	ErrUnavailable = errors.New("the service did not answer")
)

// errNoLeaf is a store made from an empty state directory.
var errNoLeaf = errors.New("no state directory names the tokens leaf")

// errNotRegular is a token path that holds a link, a directory, or
// anything else but a plain file.
var errNotRegular = errors.New("the token path is not a regular file")

// FileMode is the only mode a token file may hold: the server's alone.
const FileMode = 0o600

// checkTimeout bounds one check with a service, so a save waits at most
// this long before it answers unavailable.
const checkTimeout = 10 * time.Second

// userAgent names the server to a service, which Discogs requires of
// every request.
const userAgent = "dubplate-server"

// A source is one service that takes a token: the values it names, each
// with its shape, and the request that asks the service whether a set
// of values is good. The request's address is fixed here and never
// comes from a caller.
type source struct {
	values  map[string]*regexp.Regexp
	request func(ctx context.Context, values map[string]string) (*http.Request, error)
}

// sources is the closed set.
var sources = map[string]source{
	"discogs": {
		values: map[string]*regexp.Regexp{"token": regexp.MustCompile(`^[A-Za-z0-9]{40}$`)},
		request: func(ctx context.Context, values map[string]string) (*http.Request, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.discogs.com/oauth/identity", nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("Authorization", "Discogs token="+values["token"])
			return req, nil
		},
	},
	// Spotify grants a client-credentials token only to a good pair, so
	// asking for one is the check.
	"spotify": {
		values: map[string]*regexp.Regexp{
			"client_id":     regexp.MustCompile(`^[0-9A-Fa-f]{32}$`),
			"client_secret": regexp.MustCompile(`^[0-9A-Fa-f]{32}$`),
		},
		request: func(ctx context.Context, values map[string]string) (*http.Request, error) {
			return SpotifyGrant(ctx, values["client_id"], values["client_secret"])
		},
	},
}

// SpotifyGrant returns the request that asks Spotify's account service
// for a client-credentials token for the client id and secret: the save
// check sends it, and so does the picture source that uses the grant.
func SpotifyGrant(ctx context.Context, id, secret string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://accounts.spotify.com/api/token",
		strings.NewReader("grant_type=client_credentials"))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(id, secret)
	return req, nil
}

// Sources returns the sources that take a token, sorted.
func Sources() []string {
	return slices.Sorted(maps.Keys(sources))
}

// A Store is the tokens leaf of one state directory.
type Store struct {
	dir string

	// write is atomicfile.WriteStream. A test stops it partway to
	// stand for a crash before the rename.
	write func(path string, perm os.FileMode, fill func(io.Writer) error) error
}

// Leaf returns the tokens leaf under stateDir. It touches nothing on
// disk until a write. An empty stateDir gives a store that refuses every
// read and write, rather than one rooted in the working
// directory.
func Leaf(stateDir string) Store {
	if stateDir == "" {
		return Store{}
	}
	return Store{dir: filepath.Join(stateDir, "tokens"), write: atomicfile.WriteStream}
}

// Check asks source's service whether values are good, without saving
// them. It refuses a source outside the closed set and values of the
// wrong shape before it sends anything, and follows no redirect.
func (s Store) Check(ctx context.Context, name string, values map[string]string) error {
	src, err := shaped(name, values)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	req, err := src.request(ctx, values)
	if err != nil {
		return fmt.Errorf("build the check: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	// A nil Transport sends through http.DefaultTransport.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		// The transport's error can quote the request, header and all,
		// so it never reaches the caller.
		return ErrUnavailable
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusBadRequest, resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		return ErrRefused
	default:
		return fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
}

// Write saves values as source's file, replacing any held before, and
// a failed write leaves the old file whole. It does not ask the service:
// a caller runs [Store.Check] first and writes only on its yes, with
// whatever guard of its own sits between the two.
func (s Store) Write(name string, values map[string]string) error {
	if _, err := shaped(name, values); err != nil {
		return err
	}
	if s.dir == "" {
		return errNoLeaf
	}
	data, err := json.Marshal(values)
	if err != nil {
		return fmt.Errorf("encode the values: %w", err)
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("create the tokens leaf: %w", err)
	}
	// A copy an earlier crash stranded may hold the token this write
	// replaces, so it goes before the new one lands.
	if _, err := s.sweep(name); err != nil {
		return err
	}
	return s.write(filepath.Join(s.dir, name), FileMode, func(w io.Writer) error {
		_, err := w.Write(append(data, '\n'))
		return err
	})
}

// Clear removes source's file, then any temp file a crash left before
// its rename, which may hold a token too. It removes the live file
// first, so a stray it can't remove never keeps the token being
// revoked. Clearing a source with none is no error.
func (s Store) Clear(name string) error {
	if err := s.known(name); err != nil {
		return err
	}
	err := os.Remove(filepath.Join(s.dir, name))
	removed := err == nil
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return fmt.Errorf("remove the token file: %w", err)
	}
	swept, sweepErr := s.sweep(name)
	if removed || swept {
		if err := atomicfile.SyncDir(s.dir); err != nil {
			return errors.Join(sweepErr, err)
		}
	}
	return sweepErr
}

// sweep removes each temp file atomicfile names after source's file,
// <name>.tmp-*, that a crash stranded before its rename, and reports
// whether it removed any. It lists the leaf rather than globbing a path,
// so nothing in the state directory's own name is read as a pattern.
func (s Store) sweep(name string) (bool, error) {
	entries, err := os.ReadDir(s.dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("list the tokens leaf: %w", err)
	}
	var removed bool
	var errs []error
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), name+".tmp-") {
			continue
		}
		if err := os.Remove(filepath.Join(s.dir, e.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("remove a stranded temp file: %w", err))
			continue
		}
		removed = true
	}
	return removed, errors.Join(errs...)
}

// Mode returns the permission bits of source's file and reports whether
// it has one. It refuses anything but a regular file, a symbolic link
// included, since only a file this package wrote is the server's own.
func (s Store) Mode(name string) (os.FileMode, bool, error) {
	if err := s.known(name); err != nil {
		return 0, false, err
	}
	info, err := os.Lstat(filepath.Join(s.dir, name))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return 0, false, nil
	case err != nil:
		return 0, false, fmt.Errorf("read the token file: %w", err)
	case !info.Mode().IsRegular():
		return 0, false, errNotRegular
	}
	return info.Mode().Perm(), true, nil
}

// maxFileBytes bounds a token file's read; a real one is under 200
// bytes.
const maxFileBytes = 4 << 10

// errMalformed is a token file that holds no values of its source's
// shape. It quotes nothing of the file.
var errMalformed = errors.New("the token file does not hold the source's values")

// Values returns source's saved values and reports whether it has a
// file. It refuses anything but a regular file, and a file that does not
// name exactly the source's values, each of its shape, so a caller sends
// only values a save could have written. No error quotes the file.
func (s Store) Values(name string) (map[string]string, bool, error) {
	if err := s.known(name); err != nil {
		return nil, false, err
	}
	path := filepath.Join(s.dir, name)
	before, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, fmt.Errorf("read the token file: %w", err)
	case !before.Mode().IsRegular():
		return nil, false, errNotRegular
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, false, fmt.Errorf("open the token file: %w", err)
	}
	defer func() { _ = f.Close() }()
	// The file opened must be the one checked, so a link swapped in
	// between the two is refused.
	if after, err := f.Stat(); err != nil || !os.SameFile(before, after) {
		return nil, false, errNotRegular
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		return nil, false, fmt.Errorf("read the token file: %w", err)
	}
	var values map[string]string
	if len(data) > maxFileBytes || json.Unmarshal(data, &values) != nil {
		return nil, true, errMalformed
	}
	if _, err := shaped(name, values); err != nil {
		return nil, true, errMalformed
	}
	return values, true, nil
}

// known refuses a source outside the closed set and a store with no
// leaf, the two guards every file operation shares.
func (s Store) known(name string) error {
	if _, ok := sources[name]; !ok {
		return ErrUnknownSource
	}
	if s.dir == "" {
		return errNoLeaf
	}
	return nil
}

// shaped returns name's source when it is in the closed set and values
// names exactly its values, each of its shape.
func shaped(name string, values map[string]string) (source, error) {
	src, ok := sources[name]
	if !ok {
		return source{}, ErrUnknownSource
	}
	if len(values) != len(src.values) {
		return source{}, ErrInvalidValues
	}
	for key, shape := range src.values {
		v, ok := values[key]
		if !ok || !shape.MatchString(v) {
			return source{}, ErrInvalidValues
		}
	}
	return src, nil
}

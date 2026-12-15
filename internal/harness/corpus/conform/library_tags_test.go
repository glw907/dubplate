//go:build library

package conform

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/atomicfile"
	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/engine/tagio"
)

var (
	musicDir    = flag.String("music", "", "the music library whose tags the mapping is checked against")
	albumsLimit = flag.Int("albums", 20, "how many album folders to check")
)

// libraryUserAgent names the check to MusicBrainz with no personal
// contact in it.
const libraryUserAgent = "dubplate-library-check/0 ( offline-tag-check )"

// mbidPattern is a MusicBrainz id, the only release id the check looks up.
var mbidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// libraryAlbum is one album folder: a directory that directly holds FLAC
// files, each file's tags, and the release id they agree on.
type libraryAlbum struct {
	dir     string
	release string
	files   []string
	tags    []map[string]any
}

// TestLibraryTagsAgree compares the mapping with the tags beets wrote in
// a real library. For the first -albums album folders, in sorted order,
// whose files agree on a release id, it looks the release up once
// through the paced client, keeps the body in the user cache, maps it
// under the library's settings, and compares each of appliedKeys with
// each file's tags. It opens every file read-only and writes only the
// cache.
func TestLibraryTagsAgree(t *testing.T) {
	if *musicDir == "" {
		t.Skip("no -music library given")
	}
	if _, err := os.Stat(*musicDir); err != nil {
		t.Skipf("the -music library is not here: %v", err)
	}
	albums, err := libraryAlbums(*musicDir, *albumsLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(albums) < *albumsLimit {
		t.Fatalf("found %d album folders that agree on a release id, want %d", len(albums), *albumsLimit)
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(cacheDir, "dubplate", "library-tags")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	proxy := httptest.NewServer(cachingProxy(t, cache))
	t.Cleanup(proxy.Close)
	client, err := musicbrainz.NewClient(musicbrainz.ClientConfig{
		BaseURL: proxy.URL, UserAgent: libraryUserAgent, Now: time.Now, Interval: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	tun := matcher.DefaultTunables()
	tun.Transliterate = testTransliterate

	equal := make(map[string]int)
	differ := make(map[string]int)
	var diffs []string
	for n, a := range albums {
		t.Logf("album %d: %s (release %s, %d files)", n+1, a.dir, a.release, len(a.files))
		_, lookup, err := client.AlbumForID(context.Background(), a.release, tun)
		if err != nil {
			t.Errorf("%s: look up %s: %v", a.dir, a.release, err)
			continue
		}
		raw, err := cachedRelease(cache, a.release)
		if err != nil {
			t.Errorf("%s: %v", a.dir, err)
			continue
		}
		album, err := jsonFields(lookup.Applied)
		if err != nil {
			t.Fatal(err)
		}
		delete(album, "tracks")
		for i, file := range a.files {
			tags := a.tags[i]
			j, m, k := trackFor(lookup.Applied, raw, tags)
			if j < 0 {
				t.Errorf("%s: no release track carries the file's mb_releasetrackid %v", file, tags["mb_releasetrackid"])
				continue
			}
			track, err := jsonFields(lookup.Applied.Tracks[j])
			if err != nil {
				t.Fatal(err)
			}
			got := maps.Clone(album)
			maps.Copy(got, track)
			for _, key := range appliedKeys {
				if sameTag(tags[key], got[key]) {
					equal[key]++
					continue
				}
				differ[key]++
				path, value := responseValue(raw, key, m, k)
				diffs = append(diffs, fmt.Sprintf("%s: %s: file %s, mapping %s, response %s = %s",
					file, key, show(tags[key]), show(got[key]), path, show(value)))
			}
		}
	}
	for _, key := range appliedKeys {
		t.Logf("%-20s equal %4d  differ %4d", key, equal[key], differ[key])
	}
	for _, d := range diffs {
		t.Log(d)
	}
	t.Logf("%d differences", len(diffs))
}

// libraryAlbums walks root in lexical order and returns the first limit
// album folders whose FLAC files all carry one release id.
func libraryAlbums(root string, limit int) ([]libraryAlbum, error) {
	var albums []libraryAlbum
	errDone := errors.New("done")
	err := filepath.WalkDir(root, func(dir string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		a, ok, err := libraryAlbumAt(dir)
		if err != nil {
			return err
		}
		if ok {
			rel, _ := filepath.Rel(root, dir)
			a.dir = rel
			albums = append(albums, a)
			if len(albums) == limit {
				return errDone
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, errDone) {
		return nil, fmt.Errorf("walk %s: %w", root, err)
	}
	return albums, nil
}

// libraryAlbumAt reads the FLAC files directly in dir and reports whether
// they agree on one release id.
func libraryAlbumAt(dir string) (libraryAlbum, bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return libraryAlbum{}, false, err
	}
	var a libraryAlbum
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".flac") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		c, err := tagio.Parse(path)
		if err != nil {
			return libraryAlbum{}, false, err
		}
		tags, err := jsonFields(c.Tags())
		if err != nil {
			return libraryAlbum{}, false, err
		}
		id, _ := tags["mb_albumid"].(string)
		if !mbidPattern.MatchString(id) || (a.release != "" && id != a.release) {
			return libraryAlbum{}, false, nil
		}
		a.release = id
		a.files = append(a.files, path)
		a.tags = append(a.tags, tags)
	}
	return a, len(a.files) > 0, nil
}

// cachingProxy serves each release lookup from cache, and on a miss asks
// MusicBrainz, which it reaches through its own transport rather than
// the one TestMain fences to loopback, and keeps the body.
func cachingProxy(t *testing.T, cache string) http.Handler {
	live := &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}, Timeout: time.Minute}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := strings.CutPrefix(r.URL.Path, "/ws/2/release/")
		if !ok || !mbidPattern.MatchString(id) {
			http.NotFound(w, r)
			return
		}
		path := filepath.Join(cache, id+".json")
		if body, err := os.ReadFile(path); err == nil {
			_, _ = w.Write(body)
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "https://musicbrainz.org"+r.URL.RequestURI(), nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		req.Header.Set("User-Agent", r.Header.Get("User-Agent"))
		req.Header.Set("Accept", "application/json")
		resp, err := live.Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer func() { _ = resp.Body.Close() }()
		const maxBody = 64 << 20
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
		if err != nil || len(body) > maxBody {
			http.Error(w, fmt.Sprintf("read the response of %s: %v, %d bytes", id, err, len(body)), http.StatusBadGateway)
			return
		}
		if resp.StatusCode == http.StatusOK {
			if err := atomicfile.WriteFile(path, body, 0o644); err != nil {
				t.Errorf("keep %s: %v", path, err)
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(body)
	})
}

// cachedRelease is the kept body of release id, decoded.
func cachedRelease(cache, id string) (map[string]any, error) {
	body, err := os.ReadFile(filepath.Join(cache, id+".json"))
	if err != nil {
		return nil, fmt.Errorf("read the kept response: %w", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode the kept response: %w", err)
	}
	return raw, nil
}

// trackFor finds the release track a file's mb_releasetrackid names: its
// index in the applied tracks and its medium and track index in the raw
// response, or -1 for each when none does.
func trackFor(applied *musicbrainz.AppliedRelease, raw map[string]any, tags map[string]any) (j, m, k int) {
	id, _ := tags["mb_releasetrackid"].(string)
	j = slices.IndexFunc(applied.Tracks, func(t musicbrainz.AppliedTrack) bool { return id != "" && t.MBReleaseTrackID == id })
	media, _ := raw["media"].([]any)
	for mi, med := range media {
		tracks, _ := med.(map[string]any)["tracks"].([]any)
		for ti, tr := range tracks {
			if tr.(map[string]any)["id"] == id {
				return j, mi, ti
			}
		}
	}
	return j, -1, -1
}

// responsePaths is where in a release response each key's value comes
// from, with M and T standing for the file's medium and track.
var responsePaths = map[string]string{
	"album": "title", "albumartist": "artist-credit[*].artist.name", "albumartists": "artist-credit[*].artist.name",
	"albumartist_sort": "artist-credit[*].artist.sort-name", "albumartists_sort": "artist-credit[*].artist.sort-name",
	"albumartist_credit": "artist-credit[*].name", "albumartists_credit": "artist-credit[*].name",
	"mb_albumartistid": "artist-credit[*].artist.id", "mb_albumartistids": "artist-credit[*].artist.id",
	"albumdisambig": "disambiguation", "albumstatus": "status", "albumtype": "release-group.primary-type",
	"albumtypes": "release-group.secondary-types", "asin": "asin", "barcode": "barcode",
	"catalognum": "label-info[0].catalog-number", "label": "label-info[0].label.name",
	"comp": "artist-credit[0].artist.id", "country": "country", "year": "release-group.first-release-date",
	"month": "release-group.first-release-date", "day": "release-group.first-release-date",
	"original_year": "release-group.first-release-date", "original_month": "release-group.first-release-date",
	"original_day": "release-group.first-release-date", "disctotal": "media[*].position",
	"language": "text-representation.language", "script": "text-representation.script", "mb_albumid": "id",
	"mb_releasegroupid": "release-group.id",
	"title":             "media[M].tracks[T].title", "artist": "media[M].tracks[T].artist-credit[*].artist.name",
	"artists":        "media[M].tracks[T].artist-credit[*].artist.name",
	"artist_sort":    "media[M].tracks[T].artist-credit[*].artist.sort-name",
	"artists_sort":   "media[M].tracks[T].artist-credit[*].artist.sort-name",
	"artist_credit":  "media[M].tracks[T].artist-credit[*].name",
	"artists_credit": "media[M].tracks[T].artist-credit[*].name",
	"mb_artistid":    "media[M].tracks[T].artist-credit[*].artist.id",
	"mb_artistids":   "media[M].tracks[T].artist-credit[*].artist.id",
	"mb_trackid":     "media[M].tracks[T].recording.id", "mb_releasetrackid": "media[M].tracks[T].id",
	"disc": "media[M].position", "disctitle": "media[M].title", "media": "media[M].format",
	"track": "media[M].tracks[T].position", "tracktotal": "media[M].track-count",
	"arrangers":     "media[M].tracks[T].recording.relations[type=arranger].artist.name",
	"remixers":      "media[M].tracks[T].recording.relations[type=remixer].artist.name",
	"mb_workid":     "media[M].tracks[T].recording.relations[target-type=work].work.id",
	"composers":     "media[M].tracks[T].recording.relations[type=performance].work.relations[type=composer].artist.name",
	"composer_sort": "media[M].tracks[T].recording.relations[type=performance].work.relations[type=composer].artist.sort-name",
	"lyricists":     "media[M].tracks[T].recording.relations[type=performance].work.relations[type=lyricist].artist.name",
	"isrc":          "media[M].tracks[T].recording.isrcs",
}

// responseValue is key's path in the response, with the file's medium m
// and track k filled in, and the value there.
func responseValue(raw map[string]any, key string, m, k int) (string, any) {
	path := strings.NewReplacer("[M]", "["+strconv.Itoa(m)+"]", "[T]", "["+strconv.Itoa(k)+"]").Replace(responsePaths[key])
	return path, walk(raw, strings.Split(path, "."))
}

// walk follows a dotted path of keys, each with an optional [i] or [*]
// index or a [key=value] filter, through a decoded JSON value.
func walk(v any, steps []string) any {
	if len(steps) == 0 {
		return v
	}
	name, index, indexed := strings.Cut(steps[0], "[")
	obj, _ := v.(map[string]any)
	next := obj[name]
	if !indexed {
		return walk(next, steps[1:])
	}
	list, _ := next.([]any)
	index = strings.TrimSuffix(index, "]")
	if key, want, filtered := strings.Cut(index, "="); filtered || index == "*" {
		out := []any{}
		for _, e := range list {
			if m, _ := e.(map[string]any); !filtered || m[key] == want {
				out = append(out, walk(e, steps[1:]))
			}
		}
		return out
	}
	i, err := strconv.Atoi(index)
	if err != nil || i < 0 || i >= len(list) {
		return nil
	}
	return walk(list[i], steps[1:])
}

// sameTag reports whether a file's tag and the mapping's value agree,
// reading an absent tag as the cleared value admission writes.
func sameTag(file, mapping any) bool {
	if isEmpty(file) && isEmpty(mapping) {
		return true
	}
	return sameValue(file, mapping)
}

func show(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

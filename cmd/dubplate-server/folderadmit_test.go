package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/unidecode/unidecodetest"
	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
)

// The releases the stand-in MusicBrainz serves, and the user agent of
// the server's client, which every request the stand-in sees must carry.
const (
	folderReleaseA = "aaaaaaaa-1111-4aaa-8aaa-aaaaaaaaaaaa"
	folderReleaseB = "bbbbbbbb-2222-4bbb-8bbb-bbbbbbbbbbbb"
	folderReleaseW = "cccccccc-3333-4ccc-8ccc-cccccccccccc"
	folderReleaseG = "dddddddd-4444-4ddd-8ddd-dddddddddddd"
	serverAgent    = "dubplate-folder-test/0 ( server )"
	folderMember   = "runner@example.invalid"
)

// mbStandIn is a MusicBrainz WS/2 stand-in on loopback: it serves each
// release by id, answers every search with search, and records each
// request's user agent.
type mbStandIn struct {
	srv      *httptest.Server
	releases map[string]string
	search   []string

	mu     sync.Mutex
	agents []string
}

func newMBStandIn(t *testing.T) *mbStandIn {
	t.Helper()
	m := &mbStandIn{
		releases: map[string]string{
			folderReleaseA: releaseBody(folderReleaseA, "First Album", "One", "Two"),
			folderReleaseB: releaseBody(folderReleaseB, "Second Album", "Three", "Four"),
			folderReleaseW: releaseBody(folderReleaseW, "Weak Album", "Five", "Six"),
			folderReleaseG: releaseBody(folderReleaseG, "Gap Album", "Seven", "Eight", "Nine"),
		},
		search: []string{folderReleaseW},
	}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.agents = append(m.agents, r.UserAgent())
		m.mu.Unlock()
		if r.URL.Path == "/ws/2/release" {
			ids := make([]string, len(m.search))
			for i, s := range m.search {
				ids[i] = fmt.Sprintf(`{"id": %q}`, s)
			}
			_, _ = fmt.Fprintf(w, `{"releases": [%s]}`, strings.Join(ids, ", "))
			return
		}
		body, ok := m.releases[strings.TrimPrefix(r.URL.Path, "/ws/2/release/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *mbStandIn) seen() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.agents)
}

// releaseBody is a minimal WS/2 release by Probe Artist titled album, one
// track a title on one medium.
func releaseBody(releaseID, album string, titles ...string) string {
	const artist = "Probe Artist"
	credit := fmt.Sprintf(`[{"name": %q, "joinphrase": "", "artist": {"id": "artist-1", "name": %q, "sort-name": %q}}]`,
		artist, artist, artist)
	tracks := make([]string, len(titles))
	for i, title := range titles {
		tracks[i] = fmt.Sprintf(`{"id": "%s-t%d", "position": %d, "number": "%d", "title": %q, "artist-credit": [],
			"recording": {"id": "%s-r%d", "title": %q, "video": false, "artist-credit": %s}}`,
			releaseID, i+1, i+1, i+1, title, releaseID, i+1, title, credit)
	}
	return fmt.Sprintf(`{"id": %q, "title": %q, "status": "Official", "artist-credit": %s,
		"media": [{"position": 1, "title": "", "track-count": %d, "tracks": [%s]}],
		"release-group": {"id": "rg-%s", "title": %q}, "relations": []}`,
		releaseID, album, credit, len(titles), strings.Join(tracks, ", "), releaseID, album)
}

// encodeTrack is a clean 16-bit, 44.1 kHz stereo FLAC of seeded PCM
// carrying tags.
func encodeTrack(t *testing.T, seed uint64, tags [][2]string) []byte {
	t.Helper()
	const block, blocks = 1024, 4
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	pcm := [2][]int32{make([]int32, blocks*block), make([]int32, blocks*block)}
	for ch := range pcm {
		for i := range pcm[ch] {
			pcm[ch][i] = rng.Int32N(1<<16) - 1<<15
		}
	}
	path := filepath.Join(t.TempDir(), "track.flac")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	info := &meta.StreamInfo{BlockSizeMin: block, BlockSizeMax: block, SampleRate: 44100, NChannels: 2, BitsPerSample: 16}
	enc, err := flac.NewEncoder(f, info, &meta.Block{Type: meta.TypeVorbisComment, Length: 1,
		Body: &meta.VorbisComment{Vendor: "folder-test", Tags: tags}})
	if err != nil {
		t.Fatal(err)
	}
	enc.EnablePredictionAnalysis(false)
	for b := range blocks {
		fr := &frame.Frame{HasFixedBlockSize: true, BlockSize: block, SampleRate: 44100,
			Channels: frame.ChannelsLR, BitsPerSample: 16}
		for ch := range pcm {
			fr.Subframes = append(fr.Subframes, &frame.Subframe{Pred: frame.PredVerbatim, NSamples: block,
				Samples: pcm[ch][b*block : (b+1)*block]})
		}
		if err := enc.WriteFrame(fr); err != nil {
			t.Fatal(err)
		}
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// albumSpec is one album directory a fixture folder holds: its tracks,
// numbered from their place unless numbers names them, with the tags
// every track shares.
type albumSpec struct {
	dir     string
	seed    uint64
	titles  []string
	numbers []int
	tags    [][2]string
}

// writeAlbum writes a's tracks under folder, with a cover.txt extra.
func writeAlbum(t *testing.T, folder string, a albumSpec) {
	t.Helper()
	dir := filepath.Join(folder, a.dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, title := range a.titles {
		n := i + 1
		if a.numbers != nil {
			n = a.numbers[i]
		}
		tags := append([][2]string{{"TRACKNUMBER", strconv.Itoa(n)}, {"TITLE", title}}, a.tags...)
		name := filepath.Join(dir, fmt.Sprintf("%02d %s.flac", n, title))
		if err := os.WriteFile(name, encodeTrack(t, a.seed+uint64(i), tags), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ripped at home\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// taggedFor is the tags an album whose files name release carries.
func taggedFor(release, album string) [][2]string {
	return [][2]string{{"ARTIST", "Probe Artist"}, {"ALBUM", album}, {"MUSICBRAINZ_ALBUMID", release}}
}

var (
	firstAlbum  = albumSpec{dir: "Probe Artist/First Album", seed: 10, titles: []string{"One", "Two"}, tags: taggedFor(folderReleaseA, "First Album")}
	secondAlbum = albumSpec{dir: "Probe Artist/Second Album", seed: 20, titles: []string{"Three", "Four"}, tags: taggedFor(folderReleaseB, "Second Album")}
	// weakAlbum names no release and another artist and album, so the
	// release a search finds scores far from it.
	weakAlbum = albumSpec{dir: "Unknown/Weak", seed: 30, titles: []string{"Five", "Six"},
		tags: [][2]string{{"ARTIST", "Someone Else"}, {"ALBUM", "Another Record"}}}
	// gapAlbum holds tracks 1 and 3 of a three-track release and says so.
	gapAlbum = albumSpec{dir: "Probe Artist/Gap Album", seed: 40, titles: []string{"Seven", "Nine"}, numbers: []int{1, 3},
		tags: append(taggedFor(folderReleaseG, "Gap Album"), [2]string{"TRACKTOTAL", "3"})}
)

// folderServer is a running server's intake over its own store handle,
// matching through a stand-in MusicBrainz, as serve builds it.
type folderServer struct {
	environ []string
	h       *store.Handle
	mb      *mbStandIn
	library string
	staging string
	// stop stops intake and releases its lease, once; the store stays
	// open until the test ends.
	stop func()
}

// envValue is name's value in environ, or empty.
func envValue(environ []string, name string) string {
	for _, e := range environ {
		if v, ok := strings.CutPrefix(e, name+"="); ok {
			return v
		}
	}
	return ""
}

// startFolderServer starts intake for environ, with one admin who owns
// the collections and the member runs are given, folderMember.
func startFolderServer(t *testing.T, environ []string) *folderServer {
	t.Helper()
	ctx := t.Context()
	reg := productionRegistry()
	cfg, err := config.Load(environ, reg)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	h, err := openServeStore(ctx, environ, reg, cfg, discardTestLogger())
	if err != nil {
		t.Fatalf("open the store: %v", err)
	}
	if err := applySettingsSeed(ctx, h, reg, environ, discardTestLogger()); err != nil {
		t.Fatal(err)
	}
	insertFolderMembers(t, h)
	allowlist, err := intake.Allowlist(environ)
	if err != nil {
		t.Fatal(err)
	}
	table, err := unidecodetest.TableFromCachedWheel()
	if err != nil {
		t.Fatal(err)
	}
	tun := matcher.DefaultTunables()
	tun.Quiet = true
	tun.Transliterate = table.Lookup
	mb := newMBStandIn(t)
	client, err := musicbrainz.NewClient(musicbrainz.ClientConfig{BaseURL: mb.srv.URL, UserAgent: serverAgent,
		Now: time.Now, Interval: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	send := func(context.Context, string, string, string) error { return nil }
	in, err := newIntake(ctx, h, cfg, settings.NewAccessor(h, reg), allowlist, member.NewRoster(h, nil, nil, nil), send,
		intake.Probe{Client: client, Tunables: tun, Deadline: 30 * time.Second}, nil, nil, discardTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	if err := in.Start(ctx); err != nil {
		t.Fatalf("start intake: %v", err)
	}
	stop := sync.OnceFunc(func() {
		if err := in.Close(); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(func() {
		stop()
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	return &folderServer{environ: environ, h: h, mb: mb, library: cfg.LibraryRoot, staging: cfg.WallValue(intake.StagingKey),
		stop: stop}
}

// insertFolderMembers adds the admin who owns the collections and the
// member runs name, the second with a one-byte quota override.
func insertFolderMembers(t *testing.T, h *store.Handle) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err := h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		for i, address := range []string{"admin@example.invalid", folderMember} {
			u := id.New()
			if _, err := tx.Exec(ctx, `INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, u, address, "Member "+strconv.Itoa(i), "member"+strconv.Itoa(i), i == 0, i+1, i+1); err != nil {
				return err
			}
			if address == folderMember {
				if _, err := tx.Exec(ctx, `INSERT INTO member_overrides (user_id, quota_bytes, updated_at) VALUES (?, 1, 1)`, u); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("insert members: %v", err)
	}
}

// folderEnviron is a serve environment with its own state directory and
// music volume.
func folderEnviron(t *testing.T, extra ...string) []string {
	t.Helper()
	environ := serveAuthEnviron(t)
	for i := 0; i+1 < len(extra); i += 2 {
		environ = replaceKey(environ, extra[i], extra[i+1])
	}
	return environ
}

// runFolderAdmitCmd runs the folder-admit verb over environ with args
// and returns its stdout, its stderr, and its exit status.
func runFolderAdmitCmd(t *testing.T, environ []string, args ...string) (string, string, int) {
	t.Helper()
	root := newRootCmd(environ, productionRegistry())
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(append([]string{"folder-admit"}, args...))
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	err := root.ExecuteContext(ctx)
	code := 0
	if err != nil {
		code = 1
		if ee, ok := err.(*exitError); ok {
			code = ee.code
		}
		stderr.WriteString(err.Error() + "\n")
	}
	return stdout.String(), stderr.String(), code
}

// reportLines are out's lines, sorted, since a run hands two albums over
// at once and reports each as it ends.
func reportLines(out string) []string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	slices.Sort(lines)
	return lines
}

// folderHash is a SHA-256 over every entry under dir: its path, mode,
// size, modification time, and bytes.
func folderHash(t *testing.T, dir string) string {
	t.Helper()
	h := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(h, "%s %v %d %d\n", path, info.Mode(), info.Size(), info.ModTime().UnixNano())
		if d.Type().IsRegular() {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			h.Write(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// rowCount counts the rows query selects through h.
func rowCount(t *testing.T, h *store.Handle, query string, args ...any) int {
	t.Helper()
	var n int
	if err := h.QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// TestFolderAdmitTwice runs folder-admit twice over one folder of two
// albums whose files name their releases. Fixture state: a running
// server with an empty library. The first run admits both, the second
// reports both already present and admits none, and the folder hashes
// the same before the first run and after the second: a run never
// writes in the folder it reads (record 0074).
//
// Mutation: HandOver moves each file out of the folder rather than
// copying it (the folder's hash changes, and the second run finds no
// album).
func TestFolderAdmitTwice(t *testing.T) {
	s := startFolderServer(t, folderEnviron(t))
	folder := t.TempDir()
	writeAlbum(t, folder, firstAlbum)
	writeAlbum(t, folder, secondAlbum)
	before := folderHash(t, folder)

	start := time.Now()
	out, errOut, code := runFolderAdmitCmd(t, s.environ, "--member", folderMember, folder)
	if code != 0 {
		t.Fatalf("first run: exit %d, stderr %q", code, errOut)
	}
	took := time.Since(start)
	t.Logf("the first run took %v for 2 albums, %v an album", took.Round(time.Millisecond), (took / 2).Round(time.Millisecond))
	want := []string{
		"admitted: " + filepath.Join(folder, "Probe Artist/First Album"),
		"admitted: " + filepath.Join(folder, "Probe Artist/Second Album"),
	}
	if got := reportLines(out); !slices.Equal(got, want) {
		t.Errorf("first run reported\n%q\nwant\n%q", got, want)
	}
	if n := rowCount(t, s.h, `SELECT count(*) FROM albums WHERE source = 'folder_admit' AND origin_dir IS NOT NULL`); n != 2 {
		t.Errorf("%d folder-admitted albums, want 2", n)
	}

	out, errOut, code = runFolderAdmitCmd(t, s.environ, "--member", folderMember, folder)
	if code != 0 {
		t.Fatalf("second run: exit %d, stderr %q", code, errOut)
	}
	want = []string{
		"already present: " + filepath.Join(folder, "Probe Artist/First Album"),
		"already present: " + filepath.Join(folder, "Probe Artist/Second Album"),
	}
	if got := reportLines(out); !slices.Equal(got, want) {
		t.Errorf("second run reported\n%q\nwant\n%q", got, want)
	}
	if n := rowCount(t, s.h, `SELECT count(*) FROM albums`); n != 2 {
		t.Errorf("%d albums after the second run, want 2", n)
	}
	if after := folderHash(t, folder); after != before {
		t.Errorf("the folder's hash moved from %s to %s", before, after)
	}
}

// TestFolderAdmitIntoTheLibrary runs folder-admit over one matched album
// against intake as newIntake builds it for serve. Fixture state: a
// running server with an empty library. The run reports the album
// admitted, its submission ends admitted, and its two tracks are FLAC
// files under the library root the environment names.
//
// Mutation: newIntake passes intake no library root (the run waits on an
// accepted album until its deadline, and nothing reaches the library).
func TestFolderAdmitIntoTheLibrary(t *testing.T) {
	s := startFolderServer(t, folderEnviron(t))
	folder := t.TempDir()
	writeAlbum(t, folder, firstAlbum)

	out, errOut, code := runFolderAdmitCmd(t, s.environ, "--member", folderMember, folder)
	if code != 0 {
		t.Fatalf("run: exit %d, stderr %q", code, errOut)
	}
	want := []string{"admitted: " + filepath.Join(folder, "Probe Artist/First Album")}
	if got := reportLines(out); !slices.Equal(got, want) {
		t.Errorf("the run reported\n%q\nwant\n%q", got, want)
	}
	if n := rowCount(t, s.h, `SELECT count(*) FROM submissions WHERE source = 'folder_admit' AND state = 'admitted'`); n != 1 {
		t.Errorf("%d admitted folder-admit submissions, want 1", n)
	}
	library := envValue(s.environ, "DUBPLATE_LIBRARY_ROOT")
	var flacs []string
	err := filepath.WalkDir(library, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && strings.HasSuffix(path, ".flac") {
			flacs = append(flacs, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(flacs) != 2 {
		t.Errorf("the library %s holds %d FLAC files, want 2: %q", library, len(flacs), flacs)
	}
}

// TestFolderAdmitMakesNoRequest proves the command asks MusicBrainz
// nothing: over a run that matches by id and by search, every request
// the stand-in saw carries the server's client's user agent (record
// 0074).
func TestFolderAdmitMakesNoRequest(t *testing.T) {
	s := startFolderServer(t, folderEnviron(t))
	folder := t.TempDir()
	writeAlbum(t, folder, firstAlbum)
	writeAlbum(t, folder, weakAlbum)
	if _, errOut, code := runFolderAdmitCmd(t, s.environ, "--member", folderMember, folder); code != 0 {
		t.Fatalf("run: exit %d, stderr %q", code, errOut)
	}
	seen := s.mb.seen()
	if len(seen) < 2 {
		t.Fatalf("the stand-in saw %d requests, want the lookup and the search at least", len(seen))
	}
	for i, agent := range seen {
		if agent != serverAgent {
			t.Errorf("request %d came from %q, want the server's client, %q", i, agent, serverAgent)
		}
	}
}

// folderHelperEnv names the state directory a helper process holds the
// intake lease over, standing in for a server's process.
const folderHelperEnv = "FOLDER_ADMIT_TEST_LEASE_HOLDER"

// TestFolderAdmitLeaseHolder is the helper process
// TestFolderAdmitNeedsTheServer starts: it holds the intake lease of the
// store under the state directory its environment names, says so, and
// waits to be killed. Run any other way, it does nothing.
func TestFolderAdmitLeaseHolder(t *testing.T) {
	stateDir := os.Getenv(folderHelperEnv)
	if stateDir == "" {
		return
	}
	h, err := store.OpenWrite(t.Context(), stateDir, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.TakeKindLease("intake"); err != nil {
		t.Fatal(err)
	}
	fmt.Println("held")
	time.Sleep(time.Hour)
}

// TestFolderAdmitNeedsTheServer: with no server, and with one whose
// process was killed, the command exits nonzero, writes no row, and
// stages no file (record 0074). Fixture state: a migrated store with its
// members, one album in the folder.
//
// Mutation: the command skips its lease check (it hands the album over
// and writes a submission).
func TestFolderAdmitNeedsTheServer(t *testing.T) {
	environ := folderEnviron(t)
	s := startFolderServer(t, environ)
	// The server stops; its store stays.
	s.stop()
	folder := t.TempDir()
	writeAlbum(t, folder, firstAlbum)

	refused := func(t *testing.T, name string) {
		t.Helper()
		_, errOut, code := runFolderAdmitCmd(t, environ, "--member", folderMember, folder)
		if code == 0 {
			t.Errorf("%s: exit 0, want a refusal", name)
		}
		if !strings.Contains(errOut, "no server is running") {
			t.Errorf("%s: stderr %q does not say no server is running", name, errOut)
		}
		if n := rowCount(t, s.h, `SELECT count(*) FROM submissions`); n != 0 {
			t.Errorf("%s: %d submissions, want none", name, n)
		}
		entries, err := os.ReadDir(filepath.Join(s.staging, "tus"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Errorf("%s: staging holds %d uploads, want none", name, len(entries))
		}
	}
	refused(t, "no server")

	child := exec.Command(os.Args[0], "-test.run=^TestFolderAdmitLeaseHolder$")
	child.Env = append(os.Environ(), folderHelperEnv+"="+envValue(environ, "DUBPLATE_STATE_DIR"))
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 5)
	if _, err := stdout.Read(buf); err != nil || string(buf[:4]) != "held" {
		t.Fatalf("the helper did not take the lease: %q, %v", buf, err)
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	refused(t, "a killed server")
}

// stagedUploads lists the files under staging's upload directory.
func stagedUploads(t *testing.T, staging string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(staging, "tus"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// TestFolderAdmitReport proves what a run leaves out is listed, one
// literal line an album. Fixture state: a running server whose library
// takes an album with tracks missing, and the run's member with a
// one-byte quota override. The first run's folder holds a directory of
// MP3s; an album whose files name their release, admitted past the
// member's override; an album with track 2 of 3 missing, left out though
// acceptance is on; and an album with no confident match, listed with its
// closest release. A second run admits that album by --release. A dry run
// lists what it would hand over and leaves the store and staging as they
// were. With the group's quota at one byte, an album is left out over it,
// and staging is left as it was.
//
// Mutation: the probe accepts an incomplete run album when the setting
// is on (the gap album is admitted).
// Mutation: a run's create meets the member override (the first album
// is left out over_quota).
func TestFolderAdmitReport(t *testing.T) {
	s := startFolderServer(t, folderEnviron(t, "DUBPLATE_INTAKE_ACCEPT_INCOMPLETE", "true"))
	folder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(folder, "MP3s"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "MP3s", "01 Song.mp3"), []byte("ID3"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeAlbum(t, folder, firstAlbum)
	writeAlbum(t, folder, gapAlbum)
	writeAlbum(t, folder, weakAlbum)

	out, errOut, code := runFolderAdmitCmd(t, s.environ, "--member", folderMember, folder)
	if code != 0 {
		t.Fatalf("run: exit %d, stderr %q", code, errOut)
	}
	want := []string{
		"admitted: " + folder + "/Probe Artist/First Album",
		"left out: " + folder + "/MP3s: holds audio that is not FLAC",
		"left out: " + folder + "/Probe Artist/Gap Album: incomplete_album",
		"left out: " + folder + "/Unknown/Weak: no confident match; closest: " + folderReleaseW + " (Probe Artist, Weak Album)",
	}
	if got := reportLines(out); !slices.Equal(got, want) {
		t.Errorf("run reported\n%q\nwant\n%q", got, want)
	}
	if !strings.Contains(errOut, "1 admitted, 0 already present, 3 left out") {
		t.Errorf("stderr %q does not give the run's counts", errOut)
	}

	weak := filepath.Join(folder, "Unknown/Weak")
	out, errOut, code = runFolderAdmitCmd(t, s.environ, "--member", folderMember, "--release", folderReleaseW, weak)
	if code != 0 {
		t.Fatalf("--release run: exit %d, stderr %q", code, errOut)
	}
	if got, want := reportLines(out), []string{"admitted: " + weak}; !slices.Equal(got, want) {
		t.Errorf("--release run reported %q, want %q", got, want)
	}
	if n := rowCount(t, s.h, `SELECT count(*) FROM albums WHERE mb_release_id = ?`, folderReleaseW); n != 1 {
		t.Errorf("%d albums of the named release, want 1", n)
	}

	fresh := t.TempDir()
	writeAlbum(t, fresh, secondAlbum)
	subsBefore := rowCount(t, s.h, `SELECT count(*) FROM submissions`)
	jobsBefore := rowCount(t, s.h, `SELECT count(*) FROM jobs`)
	stagedBefore := stagedUploads(t, s.staging)
	out, errOut, code = runFolderAdmitCmd(t, s.environ, "--member", folderMember, "--dry-run", fresh)
	if code != 0 {
		t.Fatalf("dry run: exit %d, stderr %q", code, errOut)
	}
	if got, want := reportLines(out), []string{"would hand over: " + fresh + "/Probe Artist/Second Album: 3 files"}; !slices.Equal(got, want) {
		t.Errorf("dry run reported %q, want %q", got, want)
	}
	if n := rowCount(t, s.h, `SELECT count(*) FROM submissions`); n != subsBefore {
		t.Errorf("the dry run moved the submissions from %d to %d", subsBefore, n)
	}
	if n := rowCount(t, s.h, `SELECT count(*) FROM jobs`); n != jobsBefore {
		t.Errorf("the dry run moved the jobs from %d to %d", jobsBefore, n)
	}
	if got := stagedUploads(t, s.staging); !slices.Equal(got, stagedBefore) {
		t.Errorf("the dry run moved staging from %q to %q", stagedBefore, got)
	}

	writeAdminRows(t, s.h, map[string]string{"DUBPLATE_INTAKE_GROUP_QUOTA_BYTES": "1"})
	stagedBefore = stagedUploads(t, s.staging)
	out, errOut, code = runFolderAdmitCmd(t, s.environ, "--member", folderMember, fresh)
	if code != 0 {
		t.Fatalf("quota run: exit %d, stderr %q", code, errOut)
	}
	if got, want := reportLines(out), []string{"left out: " + fresh + "/Probe Artist/Second Album: over_quota"}; !slices.Equal(got, want) {
		t.Errorf("quota run reported %q, want %q", got, want)
	}
	if got := stagedUploads(t, s.staging); !slices.Equal(got, stagedBefore) {
		t.Errorf("the refused album moved staging from %q to %q", stagedBefore, got)
	}
}

// TestFolderReportStripsControls proves a report line drops a terminal
// escape, a newline, bidi overrides and isolates, and a line separator
// from a directory's name and a reason, so neither can forge a line.
//
// Mutation: line keeps format characters (the U+202E and U+2066 rows
// keep them).
func TestFolderReportStripsControls(t *testing.T) {
	tests := []struct {
		name, dir, why, want string
	}{
		{"an escape", "a\x1b[2Kb", "", "admitted: /m/a[2Kb\n"},
		{"a newline", "a\nadmitted: x", "", "admitted: /m/aadmitted: x\n"},
		{"a bidi override", "a\u202eb", "", "admitted: /m/ab\n"},
		{"a bidi isolate", "a", "c\u2066d", "admitted: /m/a: cd\n"},
		{"a line separator", "a\u2028b", "", "admitted: /m/ab\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			r := &folderReport{w: &out, folder: "/m"}
			r.line("admitted", tt.dir, tt.why)
			if out.String() != tt.want {
				t.Errorf("line = %q, want %q", out.String(), tt.want)
			}
		})
	}
}

// TestFolderToReadRefusesServedDirectories proves a run refuses a
// folder that overlaps the library or staging, by path or through a
// symbolic link, and resolves one outside both. Fixture state: a base
// directory holding library/, staging/, incoming/, a link to staging,
// and a link to an album directory inside the library.
//
// Mutations: the folder's own links go unresolved (the link to staging
// passes); the check leaves out a folder holding a served directory
// (the base passes); staging leaves the list (both staging rows pass).
func TestFolderToReadRefusesServedDirectories(t *testing.T) {
	base := t.TempDir()
	library := filepath.Join(base, "library")
	staging := filepath.Join(base, "staging")
	for _, dir := range []string{filepath.Join(library, "Artist", "Album"), staging, filepath.Join(base, "incoming")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(staging, filepath.Join(base, "to-staging")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(library, "Artist", "Album"), filepath.Join(base, "to-album")); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, folder string
		refused      bool
	}{
		{"inside the library", "library/Artist", true},
		{"the library itself", "library", true},
		{"inside staging", "staging", true},
		{"holding the library", ".", true},
		{"a link to staging", "to-staging", true},
		{"a link into the library", "to-album", true},
		{"outside both", "incoming", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := folderToRead(filepath.Join(base, tt.folder), library, staging)
			switch {
			case tt.refused && err == nil:
				t.Errorf("folderToRead = %q, want a refusal", got)
			case tt.refused && !strings.Contains(err.Error(), "overlaps the server's directory"):
				t.Errorf("folderToRead error = %v, want the overlap refusal", err)
			case !tt.refused && err != nil:
				t.Errorf("folderToRead error = %v, want none", err)
			case !tt.refused && (!filepath.IsAbs(got) || filepath.Base(got) != "incoming"):
				t.Errorf("folderToRead = %q, want the absolute incoming path", got)
			}
		})
	}
}

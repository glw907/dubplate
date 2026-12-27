package intake

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// An extraFile is a file sent beside an album's tracks.
type extraFile struct{ name, data string }

// extraFiles are the extras a full rip carries: every kind record 0095
// keeps and every kind it drops, one picture bearing the name admission
// writes the album's own cover under.
var extraFiles = []extraFile{
	{"folder.jpg", "\xff\xd8\xff\xe0 folder"},
	{"scans/back.PNG", "\x89PNG\r\n\x1a\n back"},
	{"cover.jpg", "\xff\xd8\xff\xe0 the member's cover"},
	{"rip.log", "Exact Audio Copy"},
	{"booklet.pdf", "%PDF-1.4 booklet"},
	{"album.cue", "FILE \"album.flac\" WAVE"},
	{"notes.txt", "notes"},
	{"info.nfo", "info"},
}

// wantExtras is where each kept one of extraFiles lands in its album's
// directory, with its bytes.
var wantExtras = map[string]string{
	"Artwork/folder.jpg":     "\xff\xd8\xff\xe0 folder",
	"Artwork/scans/back.PNG": "\x89PNG\r\n\x1a\n back",
	"Artwork/cover.jpg":      "\xff\xd8\xff\xe0 the member's cover",
	"rip.log":                "Exact Audio Copy",
	"booklet.pdf":            "%PDF-1.4 booklet",
}

// acceptedWithExtras checks in an unlisted album of two tracks with
// extras beside them, failing the test unless it lands accepted.
func (f *admitFixture) acceptedWithExtras(t *testing.T, m identity.UserID, extras []extraFile) id.ID {
	t.Helper()
	data := meteredAlbum(t)
	audio := len(data)
	for _, x := range extras {
		data = append(data, []byte(x.data))
	}
	req := enteredAlbum([]string{"Mysterons", "Sour Times"}, data...)
	for i, x := range extras {
		req.manifest.Files[audio+i].Path = x.name
	}
	return f.accepted(t, m, req, data...).id
}

// readBoth returns what get_submission and list_submissions answer the
// member about submission sub.
func (f *admitFixture) readBoth(t *testing.T, m identity.UserID, sub id.ID) (ops.GetSubmissionResponse, ops.SubmissionSummary) {
	t.Helper()
	svc := f.in.Service()
	one, err := svc.GetSubmission(deadline(t), actorOf(m), ops.GetSubmissionRequest{SubmissionID: sub})
	if err != nil {
		t.Fatalf("get_submission: %v", err)
	}
	list, err := svc.ListSubmissions(deadline(t), actorOf(m), ops.ListSubmissionsRequest{})
	if err != nil {
		t.Fatalf("list_submissions: %v", err)
	}
	i := slices.IndexFunc(list.Submissions, func(s ops.SubmissionSummary) bool { return s.SubmissionID == sub })
	if i < 0 {
		t.Fatalf("list_submissions leaves out %s", sub)
	}
	return one, list.Submissions[i]
}

// assertExtras checks the directory admitted submission sub's album
// landed in: exactly tracks, the kept extras with their bytes, and a
// cover.jpg that holds picture.
func (f *admitFixture) assertExtras(t *testing.T, sub id.ID, tracks []string, picture []byte) {
	t.Helper()
	dir := f.albumDir(t, sub)
	var got []string
	if err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		got = append(got, filepath.ToSlash(rel))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	want := append([]string{
		"Artwork/cover.jpg", "Artwork/folder.jpg", "Artwork/scans/back.PNG", "booklet.pdf", "cover.jpg", "rip.log",
	}, tracks...)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the album holds %q, want %q", got, want)
	}
	for name, data := range wantExtras {
		if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name))); err != nil || string(b) != data {
			t.Errorf("%s = %q, %v; want the member's bytes %q", name, b, err, data)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "cover.jpg")); err != nil || !bytes.Equal(b, picture) {
		t.Errorf("cover.jpg = %d bytes, %v; want the library's picture", len(b), err)
	}
}

// TestExtrasLayout holds record 0095 for an upload and for an album a
// folder run hands over: its pictures land under Artwork/, its rip log
// and booklet stay at their own paths, every other extra is dropped, and
// the upload's owner is told which. Fixture state: an accepted album
// with every kind of extra, one of them a picture named cover.jpg, whose
// walk kept a picture for the library.
//
// Mutations: a cue sheet is kept (album.cue lands and goes unnamed); an
// image keeps its own path (folder.jpg lands beside the tracks); a run's
// extras skip the rule (its cue sheet lands and its pictures stay out of
// Artwork/).
func TestExtrasLayout(t *testing.T) {
	dropped := []string{"album.cue", "info.nfo", "notes.txt"}
	checkAnswers := func(t *testing.T, f *admitFixture, m identity.UserID, sub id.ID, want []string) {
		t.Helper()
		one, listed := f.readBoth(t, m, sub)
		if !slices.Equal(one.DroppedExtras, want) {
			t.Errorf("get_submission's dropped_extras = %q in state %s, want %q", one.DroppedExtras, one.State, want)
		}
		if !slices.Equal(listed.DroppedExtras, want) {
			t.Errorf("list_submissions' dropped_extras = %q in state %s, want %q", listed.DroppedExtras, listed.State, want)
		}
	}

	t.Run("upload", func(t *testing.T) {
		f := newAdmitFixture(t)
		m := member(t, f.h)
		shelf := newCoverShelf()
		f.in.cfg.Cover = shelf.read
		sub := f.acceptedWithExtras(t, m, extraFiles)
		cover, picture := keptPicture(t, 40)
		shelf.set(sub, cover)
		checkAnswers(t, f, m, sub, nil)

		if n := f.admitAll(t); n != 1 {
			t.Fatalf("admitter took %d submissions, want 1", n)
		}
		f.assertExtras(t, sub, []string{"01 Mysterons.flac", "02 Sour Times.flac"}, picture)
		checkAnswers(t, f, m, sub, dropped)
	})

	t.Run("folder run", func(t *testing.T) {
		c := loadMatchedCase(t, "media-baseline")
		f := newMatchedFixture(t, c.recordedCase)
		m := member(t, f.h)
		shelf := newCoverShelf()
		f.in.cfg.Cover = shelf.read
		tracks := matchedAlbumFiles(t, c.items, 1100, nil)
		folder := t.TempDir()
		album := FolderAlbum{Dir: "."}
		put := func(name string, data []byte) {
			full := filepath.Join(folder, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, data, 0o600); err != nil {
				t.Fatal(err)
			}
			album.Files = append(album.Files, FolderFile{Name: name, Size: int64(len(data))})
		}
		for i, file := range albumOf(tracks...).manifest.Files {
			put(file.Path, tracks[i])
		}
		for _, x := range extraFiles {
			put(x.name, []byte(x.data))
		}
		root, err := os.OpenRoot(folder)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = root.Close() }()
		sub, err := f.in.HandOver(deadline(t), root, FolderRun{Job: id.New(), Member: m, Folder: folder}, album)
		if err != nil {
			t.Fatalf("hand over: %v", err)
		}
		f.probeAs(t, sub, c.items, false)
		if got := stateOf(t, f.h, sub); got != "accepted" {
			t.Fatalf("fixture state %q (%s), want accepted", got, eventKinds(t, f.h, sub))
		}
		cover, picture := keptPicture(t, 80)
		shelf.set(sub, cover)
		checkAnswers(t, f.admitFixture, m, sub, nil)

		if n := f.admitAll(t); n != 1 {
			t.Fatalf("admitter took %d submissions, want 1", n)
		}
		f.assertExtras(t, sub, []string{
			"1-01 Tideline.flac", "1-02 Salt Air.flac", "1-03 North Wind.flac",
			"2-01 Quiet Harbor.flac", "2-02 Grey Water.flac", "2-03 Homebound.flac",
		}, picture)
		checkAnswers(t, f.admitFixture, m, sub, dropped)
	})
}

// TestExtrasWithOnePlaceAreNumbered proves two extras whose paths the
// layout makes one both reach the library, the second numbered. Fixture
// state: an accepted album with two pictures and two rip logs whose
// names differ only by a space before the extension, which no portable
// name keeps.
//
// Mutation: a taken name is written over (one of each pair is lost).
func TestExtrasWithOnePlaceAreNumbered(t *testing.T) {
	f := newAdmitFixture(t)
	sub := f.acceptedWithExtras(t, member(t, f.h), []extraFile{
		{"front .jpg", "\xff\xd8\xff\xe0 one"}, {"front.jpg", "\xff\xd8\xff\xe0 two"},
		{"rip .log", "log one"}, {"rip.log", "log two"},
	})
	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d submissions, want 1", n)
	}
	for name, want := range map[string]string{
		"Artwork/front.jpg": "\xff\xd8\xff\xe0 one", "Artwork/front (2).jpg": "\xff\xd8\xff\xe0 two",
		"rip.log": "log one", "rip (2).log": "log two",
	} {
		if got, err := os.ReadFile(filepath.Join(f.albumDir(t, sub), filepath.FromSlash(name))); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
}

// TestExtrasUnderATakenDirectoryAreNumbered proves an extra whose
// directory has the name of a file already built still reaches the
// library, in a numbered directory that its neighbours share. Fixture
// state: an accepted album with a picture that moves onto the name of a
// directory under the member's Artwork/, and rip logs in directories
// named as the album's cover and its first track are.
//
// Mutation: a directory is made without numbering (the album is never
// admitted).
func TestExtrasUnderATakenDirectoryAreNumbered(t *testing.T) {
	f := newAdmitFixture(t)
	sub := f.acceptedWithExtras(t, member(t, f.h), []extraFile{
		{"1.jpg", "\xff\xd8\xff\xe0 one"},
		{"Artwork/1.jpg/a.log", "log a"}, {"Artwork/1.jpg/b.log", "log b"},
		{"01 Mysterons.flac/rip.log", "log of a track"},
	})
	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d submissions, want 1", n)
	}
	for name, want := range map[string]string{
		"Artwork/1.jpg": "\xff\xd8\xff\xe0 one", "Artwork/1.jpg (2)/a.log": "log a", "Artwork/1.jpg (2)/b.log": "log b",
		"01 Mysterons.flac (2)/rip.log": "log of a track",
	} {
		if got, err := os.ReadFile(filepath.Join(f.albumDir(t, sub), filepath.FromSlash(name))); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
	if got := stateOf(t, f.h, sub); got != "admitted" {
		t.Errorf("state %q, want admitted", got)
	}
}

// TestLongExtrasAreNumbered proves a number fits in a name that is
// already as long as a disk takes, so no such name keeps an album out of
// the library. Fixture state: an accepted album with 101 rip logs whose
// names differ only past the length limit, a picture built after the
// directory that has its name, and one built before.
//
// Mutation: a number is added to the whole name (the album is never
// admitted).
func TestLongExtrasAreNumbered(t *testing.T) {
	a, b, one := strings.Repeat("a", 251), strings.Repeat("b", 251), strings.Repeat("1", 251)
	extras := []extraFile{
		{b + ".jpg", "\xff\xd8\xff\xe0 b"}, {"Artwork/" + b + ".jpg/x.log", "log b"},
		{one + ".jpg", "\xff\xd8\xff\xe0 one"}, {"Artwork/" + one + ".jpg/x.log", "log one"},
	}
	for n := 1; n <= 101; n++ {
		extras = append(extras, extraFile{fmt.Sprintf("%s%03d.log", a, n), fmt.Sprintf("log %d", n)})
	}
	f := newAdmitFixture(t)
	sub := f.acceptedWithExtras(t, member(t, f.h), extras)
	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d submissions, want 1", n)
	}
	for name, want := range map[string]string{
		a + ".log":                        "log 1",
		a[:247] + " (2).log":              "log 2",
		a[:245] + " (101).log":            "log 101",
		"Artwork/" + b + ".jpg/x.log":     "log b",
		"Artwork/" + b[:247] + " (2).jpg": "\xff\xd8\xff\xe0 b",
		"Artwork/" + one + ".jpg":         "\xff\xd8\xff\xe0 one",
		"Artwork/" + one + " (2)/x.log":   "log one",
	} {
		if got, err := os.ReadFile(filepath.Join(f.albumDir(t, sub), filepath.FromSlash(name))); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
	if got := stateOf(t, f.h, sub); got != "admitted" {
		t.Errorf("state %q, want admitted", got)
	}
}

// TestDeepExtraDirectoryIsMadeInOneWalk proves the time to make an
// extra's directory grows with its depth and no faster, since a ZIP
// accepted before ZIPs were held to the depth limit can name one
// thousands of levels down, and one admitter serves every member.
// Fixture state: an empty build directory and a path 8,000 levels deep,
// which takes well under a second in one walk.
//
// Mutation: each level is made from the root (this takes most of a
// minute).
func TestDeepExtraDirectoryIsMadeInOneWalk(t *testing.T) {
	f := newAdmitFixture(t)
	if err := f.in.root.MkdirAll("admit/deep", 0o750); err != nil {
		t.Fatal(err)
	}
	rel := strings.Repeat("d/", 7999) + "d"
	start := time.Now()
	at, got, err := f.in.makeExtraDir("admit/deep", rel)
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = at.Close() }()
	if got != rel {
		t.Errorf("made a path of %d bytes, want the %d bytes asked for", len(got), len(rel))
	}
	if took > 10*time.Second {
		t.Errorf("took %s, want under 10s", took)
	}
}

// TestDeepClashingExtrasAreAdmittedQuickly proves extras whose names
// clash under a deep directory cost one walk each, however many numbers
// each one tries, since one admitter serves every member. A ZIP accepted
// before ZIPs were held to the depth limit can lie this deep. Fixture
// state: a raised depth limit, and an accepted ZIP album with 120 rip
// logs in a directory 4,000 levels deep, whose names differ only by
// spaces that no portable name keeps.
//
// Mutation: each number is tried from the build directory (this takes
// over a minute).
func TestDeepClashingExtrasAreAdmittedQuickly(t *testing.T) {
	const logs = 120
	tracks := meteredAlbum(t)
	members := []zipMember{{"01.flac", tracks[0]}, {"02.flac", tracks[1]}}
	deep := strings.Repeat("d/", 4000)
	for n := 1; n <= logs; n++ {
		// Admission takes them in path order, the most spaces first.
		members = append(members, zipMember{deep + "rip" + strings.Repeat(" ", logs-n) + ".log", fmt.Appendf(nil, "log %d", n)})
	}
	archive := zipOfMembers(t, members...)
	req := zipped(gate.UnitAlbum, archive)
	req.route = routeUnlisted
	year := 1994
	req.entered = entered{artist: "Portishead", album: "Dummy", year: &year}
	f := newAdmitFixture(t)
	f.in.cfg.Settings.limits = func(context.Context) (limits, error) {
		lim := testLimits()
		lim.policy.MaxPathDepth = 5000
		return lim, nil
	}
	sub := f.accepted(t, member(t, f.h), req, archive).id

	start := time.Now()
	// No short deadline here, so a slow admission reports its time.
	if n, _, err := f.in.admitPass(t.Context()); err != nil || n != 1 {
		t.Fatalf("admitter took %d submissions, %v; want 1", n, err)
	}
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("admission took %s, want under 20s", took)
	}
	if got := stateOf(t, f.h, sub); got != "admitted" {
		t.Fatalf("state %q, want admitted", got)
	}
	// The kernel takes no path this long, so the files are read through a
	// root, which opens one level at a time.
	album, err := os.OpenRoot(f.albumDir(t, sub))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = album.Close() }()
	dir, err := album.Open(strings.TrimSuffix(deep, "/"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dir.Close() }()
	if names, err := dir.Readdirnames(-1); err != nil || len(names) != logs {
		t.Errorf("the deep directory holds %d files, %v; want %d", len(names), err, logs)
	}
	for name, want := range map[string]string{"rip.log": "log 1", "rip (2).log": "log 2", "rip (120).log": "log 120"} {
		if got, err := album.ReadFile(deep + name); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
}

// TestDroppedExtrasAreCapped proves an upload answers only the first of
// the names it left out, with the count of them all, so a member cannot
// make the server hold every name a crafted upload carried. Fixture
// state: admitted albums whose dropped extras stand at each limit and
// one past it, and one whose first name alone is past the byte limit.
//
// Mutations: the list has no count limit ("one name too many" answers
// 101); it has no byte limit ("one byte too many" answers both names);
// the count is of the names answered (every cut list reads as whole).
func TestDroppedExtrasAreCapped(t *testing.T) {
	numbered := func(n int) []string {
		var names []string
		for i := range n {
			names = append(names, fmt.Sprintf("%03d.txt", i))
		}
		return names
	}
	half := strings.Repeat("a", 2044) + ".txt"
	tests := []struct {
		name    string
		dropped []string
		want    int // how many of dropped, from the first, are answered
	}{
		{"as many names as fit", numbered(100), 100},
		{"one name too many", numbered(101), 100},
		{"as many bytes as fit", []string{half, "b" + half[1:]}, 2},
		{"one byte too many", []string{half, "b" + half}, 1},
		{"a first name past the limit", []string{strings.Repeat("a", 5000) + ".txt", "b.txt"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAdmitFixture(t)
			m := member(t, f.h)
			var extras []extraFile
			for _, name := range tt.dropped {
				extras = append(extras, extraFile{name, "notes"})
			}
			sub := f.acceptedWithExtras(t, m, extras)
			if n := f.admitAll(t); n != 1 {
				t.Fatalf("admitter took %d submissions, want 1", n)
			}
			one, listed := f.readBoth(t, m, sub)
			for op, answer := range map[string]any{"get_submission": one, "list_submissions": listed} {
				wire, err := json.Marshal(answer)
				if err != nil {
					t.Fatal(err)
				}
				var got struct {
					Extras []string `json:"dropped_extras"`
					Count  int      `json:"dropped_count"`
				}
				if err := json.Unmarshal(wire, &got); err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(got.Extras, tt.dropped[:tt.want]) {
					t.Errorf("%s answers %d names, want the first %d", op, len(got.Extras), tt.want)
				}
				if got.Count != len(tt.dropped) {
					t.Errorf("%s's dropped_count = %d, want %d", op, got.Count, len(tt.dropped))
				}
			}
		})
	}
}

// TestListReadsOnlyTheNamesItAnswers proves list_submissions leaves the
// names it cuts in the database, since it reads every upload a member
// has. Fixture state: an admitted album with 200 dropped extras of
// 16,000 bytes each, 3.2 MB of names.
//
// Mutation: every name is read and the list is cut afterwards (the call
// allocates over 3 MB).
func TestListReadsOnlyTheNamesItAnswers(t *testing.T) {
	var extras []extraFile
	for i := range 200 {
		extras = append(extras, extraFile{fmt.Sprintf("%03d", i) + strings.Repeat("a", 15993) + ".txt", "notes"})
	}
	f := newAdmitFixture(t)
	m := member(t, f.h)
	f.acceptedWithExtras(t, m, extras)
	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d submissions, want 1", n)
	}
	svc := f.in.Service()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	list, err := svc.ListSubmissions(deadline(t), actorOf(m), ops.ListSubmissionsRequest{})
	runtime.ReadMemStats(&after)
	if err != nil || len(list.Submissions) != 1 {
		t.Fatalf("list_submissions = %d submissions, %v; want 1", len(list.Submissions), err)
	}
	if got := after.TotalAlloc - before.TotalAlloc; got > 1<<20 {
		t.Errorf("list_submissions allocated %d bytes, want at most %d", got, 1<<20)
	}
}

// TestDeepZIPIsRejected proves the limit on a path's depth holds for an
// uploaded ZIP's members, for either kind of upload. Fixture state: a
// checking ZIP whose rip log lies nine levels down, under a limit of
// eight.
//
// Mutation: the ZIP walk skips the depth check (each upload is
// accepted).
func TestDeepZIPIsRejected(t *testing.T) {
	for _, unit := range []gate.Unit{gate.UnitAlbum, gate.UnitTrack} {
		t.Run(string(unit), func(t *testing.T) {
			tracks := meteredAlbum(t)
			archive := zipOfMembers(t, zipMember{"01.flac", tracks[0]}, zipMember{"02.flac", tracks[1]},
				zipMember{"1/2/3/4/5/6/7/8/rip.log", []byte("log")})
			f := newAdmitFixture(t)
			c := f.checkingWith(t, member(t, f.h), zipped(unit, archive), archive)
			f.in.check(deadline(t), c.id)
			if got := stateOf(t, f.h, c.id); got != "rejected" {
				t.Errorf("state %q, want rejected", got)
			}
			_, reason := lastEvent(t, f.h, c.id)
			if reason != "path_too_deep" {
				t.Errorf("reason %q, want path_too_deep", reason)
			}
		})
	}
}

// TestAddedFacts proves both operations tell a member what the library
// made of an upload: when it was added, the library that holds it, and
// its album, where one album is what it became. Fixture state: an
// unlisted album and a separate-tracks upload of two songs, each read
// while accepted and again once admitted; then the admitted album with
// its state set back to accepted by hand, so its album row stands beside
// a state that says the upload is not in the library.
//
// Mutation: an accepted upload answers from its album row (the album set
// back to accepted still answers added).
func TestAddedFacts(t *testing.T) {
	f := newAdmitFixture(t)
	m := member(t, f.h)
	check := func(sub id.ID, want *ops.SubmissionAdded) {
		t.Helper()
		one, listed := f.readBoth(t, m, sub)
		for op, got := range map[string]*ops.SubmissionAdded{"get_submission": one.Added, "list_submissions": listed.Added} {
			switch {
			case want == nil || got == nil:
				if got != want {
					t.Errorf("%s's added = %+v in state %s, want %+v", op, got, one.State, want)
				}
			case !got.AddedAt.Equal(want.AddedAt) || got.Library != want.Library:
				t.Errorf("%s's added = %+v, want %+v", op, *got, *want)
			case (got.AlbumID == nil) != (want.AlbumID == nil):
				t.Errorf("%s's album_id = %v, want %v", op, got.AlbumID, want.AlbumID)
			case got.AlbumID != nil && *got.AlbumID != *want.AlbumID:
				t.Errorf("%s's album_id = %s, want %s", op, *got.AlbumID, *want.AlbumID)
			}
		}
	}

	album := f.acceptedUnlisted(t, m, []string{"Mysterons", "Sour Times"}, cdTrack(1201, 1).encode(t), cdTrack(1202, 2).encode(t)).id
	check(album, nil)
	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d submissions, want the album", n)
	}
	tracks := f.acceptedTracks(t, m, []string{"Roads", "Biscuit"}, cdTrack(1203, 1).encode(t), cdTrack(1204, 2).encode(t)).id
	check(tracks, nil)
	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d submissions, want the tracks", n)
	}

	var albumID, unlisted id.ID
	if err := f.h.QueryRow(deadline(t), `SELECT id, collection_id FROM albums WHERE submission_id = ?`, album).Scan(&albumID, &unlisted); err != nil {
		t.Fatal(err)
	}
	library := ops.SubmissionLibrary{CollectionID: unlisted, Name: "Unlisted music"}
	check(album, &ops.SubmissionAdded{AddedAt: time.UnixMicro(1700000001000000), Library: library, AlbumID: &albumID})
	check(tracks, &ops.SubmissionAdded{AddedAt: time.UnixMicro(1700000002000000), Library: library})

	if err := f.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE submissions SET state = 'accepted' WHERE id = ?`, album)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	check(album, nil)
}

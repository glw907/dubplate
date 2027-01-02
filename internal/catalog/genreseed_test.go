package catalog

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/store"
)

// seedGenre is one row of genres, with the genre a style is under named
// and zero for a genre.
type seedGenre struct {
	id     int
	name   string
	key    string
	under  string
	ticked bool
}

// plainLetters spells out every accented letter the seed file holds, so
// that the test's keys come from no code under test.
var plainLetters = strings.NewReplacer("&", "and", "é", "e", "è", "e", "ó", "o", "ō", "o", "ï", "i", "á", "a", "à", "a",
	"ã", "a", "ā", "a", "ạ", "a", "ć", "c", "č", "c", "ç", "c", "ú", "u", "ū", "u", "ñ", "n", "\u0301", "")

var notInAKey = regexp.MustCompile(`[^a-z0-9ħ]+`)

func plainKey(name string) string {
	return notInAKey.ReplaceAllString(plainLetters.Replace(strings.ToLower(name)), "")
}

// readSeedFile returns the rows and the "key|id" pairs the seed file's
// lines give, the pairs sorted.
func readSeedFile(t *testing.T) (rows []seedGenre, pairs []string) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "docs", "research", "2026-12-31-genre-seed.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int{}
	for line := range strings.Lines(string(body)) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		switch f[0] {
		case "genre":
			rows = append(rows, seedGenre{id: len(rows) + 1, name: f[1], key: plainKey(f[1]), ticked: true})
		case "style":
			rows = append(rows, seedGenre{id: len(rows) + 1, name: f[1], key: plainKey(f[1]), under: f[2], ticked: f[3] == "1"})
		case "name":
			for target := range strings.SplitSeq(f[2], "|") {
				id, ok := ids[target]
				if !ok {
					t.Fatalf("%q leads to %q, which the file has not listed", f[1], target)
				}
				pairs = append(pairs, fmt.Sprintf("%s|%d", plainKey(f[1]), id))
			}
			continue
		default:
			continue
		}
		ids[f[1]] = len(rows)
		pairs = append(pairs, fmt.Sprintf("%s|%d", plainKey(f[1]), len(rows)))
	}
	slices.Sort(pairs)
	return rows, slices.Compact(pairs)
}

// readSeedRows returns the genres a store holds, in id order, and the
// "key|id" pairs of its genre names, sorted.
func readSeedRows(t *testing.T, h *store.Handle) (rows []seedGenre, pairs []string) {
	t.Helper()
	rows, err := store.QueryAll(deadline(t), h, func(r *sql.Rows) (g seedGenre, err error) {
		err = r.Scan(&g.id, &g.name, &g.key, &g.under, &g.ticked)
		return g, err
	}, `SELECT g.id, g.name, g.name_key, coalesce(u.name, ''), g.ticked
		FROM genres AS g LEFT JOIN genres AS u ON u.id = g.style_of_genre_id ORDER BY g.id`)
	if err != nil {
		t.Fatal(err)
	}
	pairs, err = store.QueryAll(deadline(t), h, func(r *sql.Rows) (pair string, err error) {
		err = r.Scan(&pair)
		return pair, err
	}, `SELECT name_key || '|' || genre_id FROM genre_names`)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(pairs)
	return rows, pairs
}

// TestGenreSeed proves a new store holds the whole genre list, first
// against literals and then against each line of the seed file. Fixture
// state: a store migrated from empty.
//
// Mutation: a key that leads to two rows keeps only its first.
func TestGenreSeed(t *testing.T) {
	h := openStore(t)
	rows, pairs := readSeedRows(t, h)
	if len(rows) != 767 {
		t.Fatalf("the store holds %d genres and styles, want 767", len(rows))
	}

	wantGenres := []string{
		"Blues", "Brass & Military", "Children's", "Classical", "Electronic", "Folk, World, & Country", "Funk / Soul",
		"Hip Hop", "Jazz", "Latin", "Non-Music", "Pop", "Reggae", "Rock", "Stage & Screen",
	}
	wantTicked := []string{
		"Electronic/Ambient", "Electronic/House", "Electronic/Techno",
		"Folk, World, & Country/African", "Folk, World, & Country/Country", "Folk, World, & Country/Folk",
		"Folk, World, & Country/Singer-Songwriter",
		"Funk / Soul/Contemporary R&B", "Funk / Soul/Funk", "Funk / Soul/Gospel", "Funk / Soul/Soul",
		"Non-Music/Comedy", "Reggae/Ska",
		"Rock/Alternative Rock", "Rock/Indie Rock", "Rock/Metal", "Rock/Punk",
		"Stage & Screen/Soundtrack",
	}
	var genres, ticked []string
	for i, g := range rows {
		if g.id != i+1 {
			t.Fatalf("row %d has id %d, want %d", i, g.id, i+1)
		}
		switch {
		case g.under == "":
			genres = append(genres, g.name)
		case !slices.Contains(wantGenres, g.under):
			t.Errorf("style %q is under %q, which is no genre", g.name, g.under)
		case g.ticked:
			ticked = append(ticked, g.under+"/"+g.name)
		}
	}
	if !slices.Equal(genres, wantGenres) {
		t.Errorf("the genres are %q, want %q", genres, wantGenres)
	}
	slices.Sort(ticked)
	if !slices.Equal(ticked, wantTicked) {
		t.Errorf("the ticked styles are %q, want %q", ticked, wantTicked)
	}
	for _, want := range []seedGenre{
		{id: 1, name: "Blues", key: "blues", ticked: true},
		{id: 15, name: "Stage & Screen", key: "stageandscreen", ticked: true},
		{id: 16, name: "Boogie Woogie", key: "boogiewoogie", under: "Blues"},
		{id: 767, name: "Video Game Music", key: "videogamemusic", under: "Stage & Screen"},
	} {
		if got := rows[want.id-1]; got != want {
			t.Errorf("row %d is %+v, want %+v", want.id, got, want)
		}
	}

	keys := map[string][]string{}
	for _, pair := range pairs {
		key, row, _ := strings.Cut(pair, "|")
		keys[key] = append(keys[key], row)
	}
	if len(pairs) != 1600 || len(keys) != 1520 {
		t.Errorf("the store holds %d name pairs over %d keys, want 1600 over 1520", len(pairs), len(keys))
	}
	if got, want := keys["heavymetal"], []string{"690", "704"}; !slices.Equal(got, want) {
		t.Errorf("heavy metal leads to %q, want %q", got, want)
	}

	fileRows, filePairs := readSeedFile(t)
	if len(fileRows) != len(rows) {
		t.Fatalf("the seed file lists %d genres and styles, and the store holds %d", len(fileRows), len(rows))
	}
	for i, want := range fileRows {
		if rows[i] != want {
			t.Errorf("row %d is %+v, and its line says %+v", i+1, rows[i], want)
		}
	}
	for _, pair := range filePairs {
		if _, ok := slices.BinarySearch(pairs, pair); !ok {
			t.Errorf("the store lacks the name pair %q", pair)
		}
	}
	for _, pair := range pairs {
		if _, ok := slices.BinarySearch(filePairs, pair); !ok {
			t.Errorf("the store holds the name pair %q, which no line gives", pair)
		}
	}
}

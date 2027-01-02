package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const seedFile = "../../docs/research/2026-12-31-genre-seed.tsv"

// TestMigrationCarriesTheSeed proves migration 0026 ends with exactly the
// lines the program prints for the seed file.
func TestMigrationCarriesTheSeed(t *testing.T) {
	migration, err := os.ReadFile("../../internal/store/migrations/0026_genres.sql")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := run(seedFile, &out); err != nil {
		t.Fatal(err)
	}
	_, seed, ok := strings.Cut(string(migration), "\nINSERT INTO ")
	if !ok {
		t.Fatal("the migration has no INSERT")
	}
	got, want := strings.Split("INSERT INTO "+seed, "\n"), strings.Split(out.String(), "\n")
	for i := range min(len(got), len(want)) {
		if got[i] != want[i] {
			t.Fatalf("seed line %d of the migration is %q, and the program prints %q", i+1, got[i], want[i])
		}
	}
	if len(got) != len(want) {
		t.Fatalf("the migration has %d seed lines, and the program prints %d", len(got), len(want))
	}
}

// TestRun holds the printed SQL to a literal: a quote is doubled, a style
// names its genre's id, and a pair two lines give is printed once.
func TestRun(t *testing.T) {
	out, err := runOn(t, "# a comment\ngenre\tChildren's\ngenre\tRock\nstyle\tR&B\tRock\t1\nname\trock\tRock|Children's\n")
	if err != nil {
		t.Fatal(err)
	}
	const want = `INSERT INTO genres (id, name, name_key, style_of_genre_id, ticked) VALUES
	(1, 'Children''s', 'childrens', NULL, 1),
	(2, 'Rock', 'rock', NULL, 1),
	(3, 'R&B', 'randb', 2, 1);

INSERT INTO genre_names (name_key, genre_id) VALUES
	('childrens', 1),
	('rock', 2),
	('randb', 3),
	('rock', 1);
`
	if out != want {
		t.Errorf("run printed\n%s\nwant\n%s", out, want)
	}
}

// TestRunRefuses proves a line the program cannot read stops it, named by
// its number.
func TestRunRefuses(t *testing.T) {
	for _, tt := range []struct{ name, seed, want string }{
		{"an unknown kind", "genre\tRock\nsong\tRock\n", `line 2: "song\tRock"`},
		{"a style with no tick", "genre\tRock\nstyle\tPunk\tRock\n", "line 2: "},
		{"a tick of 2", "genre\tRock\nstyle\tPunk\tRock\t2\n", "line 2: "},
		{"a style of no listed genre", "genre\tRock\nstyle\tPunk\tPop\t1\n", `line 2: no genre "Pop"`},
		{"a style of a style", "genre\tRock\nstyle\tPunk\tRock\t1\nstyle\tOi\tPunk\t1\n", `line 3: no genre "Punk"`},
		{"a name that leads nowhere", "genre\tRock\nname\tpunk\tPunk\n", `line 2: nothing is named "Punk"`},
		{"a name with no key", "genre\tRock\nname\t!!!\tRock\n", `line 2: "!!!" has no letter or digit`},
		{"an empty file", "# a comment\n", "no genre"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runOn(t, tt.seed)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("run = %v, want an error holding %q", err, tt.want)
			}
			if out != "" {
				t.Errorf("run printed %q before it refused", out)
			}
		})
	}
}

// runOn runs the program over a seed file of body.
func runOn(t *testing.T, body string) (string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seed.tsv")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	err := run(path, &out)
	return out.String(), err
}

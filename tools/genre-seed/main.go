// Command genre-seed prints the seed lines of migration 0026, the genre
// list a new store starts with, from the tab-separated file that lists it.
//
// Usage:
//
//	go run ./tools/genre-seed docs/research/2026-12-31-genre-seed.tsv
//
// The file's own comment lines explain its three kinds of line. The
// migration has shipped, so a change to the start data is a new migration.
package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/catalog"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: genre-seed <seed file>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run prints the seed lines for the file at path, or nothing when a line
// of it cannot be read.
func run(path string, out io.Writer) error {
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var s seed
	n := 0
	for line := range strings.Lines(string(body)) {
		n++
		if err := s.add(strings.TrimSuffix(line, "\n")); err != nil {
			return fmt.Errorf("%s line %d: %w", path, n, err)
		}
	}
	if len(s.rows) == 0 {
		return fmt.Errorf("%s lists no genre", path)
	}
	_, err = io.WriteString(out, s.sql())
	return err
}

// A genreRow is one row of genres. Its id is its place in the file, from 1.
type genreRow struct {
	name string
	// under is the id of the genre a style is under, and zero for a genre.
	under  int
	ticked string
}

// A namePair is one row of genre_names.
type namePair struct {
	key string
	id  int
}

type seed struct {
	rows  []genreRow
	pairs []namePair
}

// add reads one line of the file.
func (s *seed) add(line string) error {
	if strings.HasPrefix(line, "#") {
		return nil
	}
	f := strings.Split(line, "\t")
	switch {
	case f[0] == "genre" && len(f) == 2:
		return s.addRow(genreRow{name: f[1], ticked: "1"})
	case f[0] == "style" && len(f) == 4 && (f[3] == "0" || f[3] == "1"):
		under := s.id(f[2])
		if under == 0 || s.rows[under-1].under != 0 {
			return fmt.Errorf("no genre %q is listed before it", f[2])
		}
		return s.addRow(genreRow{name: f[1], under: under, ticked: f[3]})
	case f[0] == "name" && len(f) == 3:
		for target := range strings.SplitSeq(f[2], "|") {
			id := s.id(target)
			if id == 0 {
				return fmt.Errorf("nothing is named %q before it", target)
			}
			if err := s.addName(f[1], id); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("%q is no genre, style, or name line", line)
}

func (s *seed) addRow(r genreRow) error {
	s.rows = append(s.rows, r)
	return s.addName(r.name, len(s.rows))
}

// addName makes name lead to row id. The file spells some names more than
// one way, and each key leads to a row once.
func (s *seed) addName(name string, id int) error {
	pair := namePair{key: catalog.GenreKey(name), id: id}
	if pair.key == "" {
		return fmt.Errorf("%q has no letter or digit", name)
	}
	if !slices.Contains(s.pairs, pair) {
		s.pairs = append(s.pairs, pair)
	}
	return nil
}

// id returns the id of the genre or style called name, or zero.
func (s *seed) id(name string) int {
	return 1 + slices.IndexFunc(s.rows, func(r genreRow) bool { return r.name == name })
}

// sql returns the two INSERT statements that write the seed, one row a
// line.
func (s *seed) sql() string {
	var rows, pairs []string
	for i, r := range s.rows {
		under := "NULL"
		if r.under != 0 {
			under = fmt.Sprint(r.under)
		}
		rows = append(rows, fmt.Sprintf("\t(%d, %s, %s, %s, %s)", i+1, quote(r.name), quote(catalog.GenreKey(r.name)), under, r.ticked))
	}
	for _, p := range s.pairs {
		pairs = append(pairs, fmt.Sprintf("\t(%s, %d)", quote(p.key), p.id))
	}
	return "INSERT INTO genres (id, name, name_key, style_of_genre_id, ticked) VALUES\n" + strings.Join(rows, ",\n") +
		";\n\nINSERT INTO genre_names (name_key, genre_id) VALUES\n" + strings.Join(pairs, ",\n") + ";\n"
}

// quote returns s as an SQL string literal.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

package catalog

import (
	"context"
	"encoding/hex"
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// maxComponent is the most bytes one path component may hold: ext4's
// and exFAT's NAME_MAX.
const maxComponent = 255

// reservedNames are the DOS device names Windows refuses as a file's
// base name, with any extension, in any case.
var reservedNames = []string{
	"CON", "PRN", "AUX", "NUL",
	"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
	"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9",
}

// component turns name, outside text such as a member's entry or a
// tag, into one portable path component (hook 12). Each character FAT
// and exFAT forbid and each control character becomes "_", a trailing
// dot or space goes, a reserved DOS name gains a trailing "_", and the
// result holds at most limit bytes, cut at a character's start. What is
// left empty becomes "_". The result is never ".", "..", or a name
// holding a slash or NUL.
func component(name string, limit int) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 0x20 || r == 0x7f || r == utf8.RuneError || strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	s := truncate(b.String(), limit)
	s = strings.TrimRight(s, ". ")
	if s == "" {
		return "_"
	}
	base, rest, dotted := strings.Cut(s, ".")
	for _, r := range reservedNames {
		if strings.EqualFold(base, r) {
			if dotted {
				return truncate(base+"_."+rest, limit)
			}
			return base + "_"
		}
	}
	return s
}

// truncate cuts s to at most limit bytes without splitting a character.
func truncate(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// AlbumDir is the directory record 0095 gives an album under its
// collection's root: the album artist, then the album, each a portable
// component.
func AlbumDir(artist, album string) string {
	return component(artist, maxComponent) + "/" + component(album, maxComponent)
}

// TrackName is a track's file name under record 0095: its track number
// in two digits, led by its disc number on an album of more than one
// disc, then its title, then .flac, all within one component.
func TrackName(disc, track, discTotal int, title string) string {
	prefix := fmt.Sprintf("%02d ", track)
	if discTotal > 1 {
		prefix = strconv.Itoa(disc) + "-" + prefix
	}
	const ext = ".flac"
	return prefix + component(title, maxComponent-len(prefix)-len(ext)) + ext
}

// PlaceAlbum returns dir, or, when another album of collection coll has
// taken it, dir with a suffix from album's id, as in "Album [1a2b3c4d]",
// and then a number when that is taken too, as in "Album [1a2b3c4d] (2)".
// An album already in coll doesn't stand in its own way, so one that
// keeps its name keeps its directory.
// It reads in tx, and the unique index on (collection_id, rel_dir)
// refuses a directory another admission took since.
func PlaceAlbum(ctx context.Context, tx *store.Tx, coll id.ID, dir string, album id.ID) (string, error) {
	parent, last, _ := strings.Cut(dir, "/")
	suffix := " [" + hex.EncodeToString(album[:4]) + "]"
	return freeDir(ctx, tx, coll, album, dir, parent, truncate(last, maxComponent-len(suffix))+suffix)
}

// PlaceTracks returns the directory the one-track albums of
// separate-tracks upload sub share under collection coll's root:
// Tracks/ and the first 8 hex digits of sub's id, or all 32 when an
// album has taken the shorter one, then numbered as PlaceAlbum numbers
// one. It reads in tx.
func PlaceTracks(ctx context.Context, tx *store.Tx, coll, sub id.ID) (string, error) {
	// No album has the zero id, so every album counts.
	return freeDir(ctx, tx, coll, id.ID{}, "Tracks/"+hex.EncodeToString(sub[:4]), "Tracks", sub.String())
}

// freeDir returns the first directory of collection coll that no album
// but album has taken: first, then fallback under parent, then fallback
// numbered from 2 up.
func freeDir(ctx context.Context, tx *store.Tx, coll, album id.ID, first, parent, fallback string) (string, error) {
	dir := first
	for n := 1; ; n++ {
		taken, err := dirTaken(ctx, tx, coll, album, dir)
		if err != nil {
			return "", err
		}
		if !taken {
			return dir, nil
		}
		name := fallback
		if n > 1 {
			name = NumberedName(fallback, "", n)
		}
		dir = parent + "/" + name
	}
}

// dirTaken reports whether an album other than album lies at dir in
// collection coll, or will once the open repair is done. Only an open
// repair has settled where its album goes.
func dirTaken(ctx context.Context, tx *store.Tx, coll, album id.ID, dir string) (bool, error) {
	var taken bool
	// Any unit counts: a separate-tracks directory is taken as surely as
	// an album's, though only an album's has a unique index.
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM albums WHERE collection_id = ? AND rel_dir = ? AND id != ?)
		OR EXISTS (SELECT 1 FROM album_repairs r JOIN albums a ON a.id = r.album_id
			WHERE r.state = 'open' AND r.final_dir = ? AND a.id != ?
				AND coalesce(r.to_collection_id, a.collection_id) = ?)`,
		coll, []byte(dir), album, []byte(dir), album, coll).Scan(&taken)
	if err != nil {
		return false, fmt.Errorf("read whether %s is taken: %w", dir, err)
	}
	return taken, nil
}

// ExtraPlace is where record 0095 keeps an extra file a member sent at
// rel, under its album's directory: an image under Artwork/ at its own
// path, a rip log or a booklet at its own path, and every other file
// nowhere, with kept false. Each component is made portable apart from
// the file's extension, which stays as it was, so an extra the gate
// passed as no audio never lands with an audio file's.
func ExtraPlace(rel string) (place string, kept bool) {
	parts := strings.Split(rel, "/")
	last := len(parts) - 1
	ext := path.Ext(parts[last])
	var under string
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff":
		under = "Artwork/"
	case ".log", ".pdf":
	default:
		return "", false
	}
	for i, p := range parts[:last] {
		parts[i] = component(p, maxComponent)
	}
	parts[last] = component(strings.TrimSuffix(parts[last], ext), maxComponent-len(ext)) + ext
	return under + strings.Join(parts, "/"), true
}

// NumberedName is the component stem and ext make with number n between
// them, as in "front (2).jpg", for a name another file has taken. The
// stem is cut where the whole would be longer than a component may be.
func NumberedName(stem, ext string, n int) string {
	suffix := fmt.Sprintf(" (%d)", n) + ext
	return truncate(stem, maxComponent-len(suffix)) + suffix
}

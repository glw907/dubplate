// Package unidecode owns the Unidecode 1.4.0 transliteration table:
// its binary format, its pinned wheel and table checksums, a Go port
// of the extraction that turns the wheel into that format, and a
// lookup that reproduces Unidecode's replacement rules. Every table
// [Build] produces or [Parse] accepts is verified against a checksum
// pinned in this package's source. It also holds the server's side of
// the table: [Install] writes it into the state directory, and
// [DoctorRows] renders doctor's row for it.
package unidecode

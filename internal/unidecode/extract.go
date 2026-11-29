package unidecode

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"strings"
)

// sweepLo and sweepHi bound the digest Build computes over every
// codepoint Unicode defines, proving the built table's lookup against
// Unidecode's own output one codepoint at a time.
const (
	sweepLo = 0x000000
	sweepHi = 0x10ffff
)

// Build turns a Unidecode wheel into this package's table format,
// refusing at the first stage that disagrees with the pin: the
// wheel's own checksum, the zip structure, the set of data modules,
// each module's grammar, and finally the built table's own checksum.
// Nothing after a refused stage runs, so a caller never scores against
// a table this extraction only partly trusts.
func Build(wheel []byte) ([]byte, error) {
	if err := checkWheel(wheel); err != nil {
		return nil, err
	}

	blocks, err := extract(wheel)
	if err != nil {
		return nil, err
	}

	t := &Table{version: Version, sweepLo: sweepLo, sweepHi: sweepHi, blocks: blocks}
	t.digest = t.sweepDigest()

	encoded := t.encode()
	if err := checkTable(encoded); err != nil {
		return nil, err
	}
	return encoded, nil
}

// extract reads every entry of a wheel's zip archive to EOF, refusing
// at the first entry whose CRC or declared size disagrees with its
// bytes, so a defect anywhere in the archive is caught rather than
// skipped alongside the entries this package has no use for. Every
// unidecode/x???.py data module is lexed; a name that looks like a
// data module but does not match exactly x plus three lowercase hex
// digits and a .py suffix, or a section seen twice, is refused. So is
// any count other than dataModuleCount: a pinned wheel cannot ship an
// anomalous name, a duplicate section, or a different module count, so
// any of those is a defect in this extraction, not a file to skip.
func extract(wheel []byte) (map[uint16][]*string, error) {
	r, err := zip.NewReader(bytes.NewReader(wheel), int64(len(wheel)))
	if err != nil {
		return nil, fmt.Errorf("read wheel zip: %w", err)
	}

	blocks := make(map[uint16][]*string)
	matched := 0
	for _, f := range r.File {
		section, isModule, err := parseModuleName(f.Name)
		if err != nil {
			return nil, err
		}

		content, err := readEntry(f)
		if err != nil {
			return nil, err
		}
		if !isModule {
			continue
		}

		entries, err := parseModule(f.Name, content)
		if err != nil {
			return nil, err
		}
		if _, dup := blocks[section]; dup {
			return nil, fmt.Errorf("%s: duplicate data module for section %#04x", f.Name, section)
		}
		blocks[section] = entries
		matched++
	}
	if matched != dataModuleCount {
		return nil, fmt.Errorf("wheel carries %d data modules, want %d", matched, dataModuleCount)
	}
	return blocks, nil
}

// readEntry reads f to EOF, which is where archive/zip checks its CRC
// and declared size.
func readEntry(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", f.Name, err)
	}
	content, err := io.ReadAll(rc)
	closeErr := rc.Close()
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", f.Name, err)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close %s: %w", f.Name, closeErr)
	}
	return content, nil
}

// parseModuleName reports whether entryName lies under unidecode/x, the
// Go form of tools/unidecode-table/generate.py's module filter, and if
// so returns the section id that its name spells as x, three lowercase
// hex digits, and .py. Any other name under that prefix is refused.
func parseModuleName(entryName string) (section uint16, ok bool, err error) {
	const prefix = "unidecode/x"
	rest, found := strings.CutPrefix(entryName, prefix)
	if !found {
		return 0, false, nil
	}
	hex, found := strings.CutSuffix(rest, ".py")
	section, valid := parseSection(hex)
	if !found || !valid {
		return 0, false, fmt.Errorf("%s: refused as a data module name, want unidecode/x[0-9a-f]{3}.py", entryName)
	}
	return section, true, nil
}

// parseSection returns the value of hex when it is exactly three
// lowercase hex digits.
func parseSection(hex string) (uint16, bool) {
	if len(hex) != 3 {
		return 0, false
	}
	var section uint16
	for _, b := range []byte(hex) {
		switch {
		case '0' <= b && b <= '9':
			section = section<<4 | uint16(b-'0')
		case 'a' <= b && b <= 'f':
			section = section<<4 | uint16(b-'a'+10)
		default:
			return 0, false
		}
	}
	return section, true
}

// sweepDigest hashes t's own [Table.Lookup] over every codepoint in
// [sweepLo, sweepHi], in tools/unidecode-table/generate.py's
// sweep_digest encoding. It runs before the table's bytes exist, so it
// reads t's in-memory blocks directly rather than through Parse.
func (t *Table) sweepDigest() [32]byte {
	h := sha256.New()
	var cp [4]byte
	var length [4]byte
	for codepoint := uint32(sweepLo); codepoint <= sweepHi; codepoint++ {
		binary.BigEndian.PutUint32(cp[:], codepoint)
		h.Write(cp[:])
		repl, ok := t.Lookup(rune(codepoint))
		if !ok {
			h.Write([]byte{0x00})
			continue
		}
		h.Write([]byte{0x01})
		binary.BigEndian.PutUint32(length[:], uint32(len(repl)))
		h.Write(length[:])
		h.Write([]byte(repl))
	}
	var digest [32]byte
	copy(digest[:], h.Sum(nil))
	return digest
}

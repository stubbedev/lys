package dictionary

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// The dictd index's numbers are written in libmaa's base 64: its digits,
// most significant first.
const dictdDigits = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// maxDictdDigits is the most digits a 64-bit number takes.
const maxDictdDigits = 11

// The headwords dictd keeps its database's own information under: the
// short name, and the prefixes of every such entry, never looked up.
var (
	dictdShortNames   = []string{"00-database-short", "00databaseshort"}
	dictdInfoPrefixes = []string{"00-database", "00database"}
)

// dictdNumber is digits in dictd's base 64.
func dictdNumber(digits string) (uint64, error) {
	if digits == "" || len(digits) > maxDictdDigits {
		return 0, fmt.Errorf("%q is not a number of 1 to %d base 64 digits", digits, maxDictdDigits)
	}
	var n uint64
	for i := range len(digits) {
		d := strings.IndexByte(dictdDigits, digits[i])
		if d < 0 {
			return 0, fmt.Errorf("%q is not a base 64 digit in %q", digits[i], digits)
		}
		if n > (1<<64-1)>>6 {
			return 0, fmt.Errorf("%q overflows 64 bits", digits)
		}
		n = n<<6 | uint64(d)
	}
	return n, nil
}

// dictdLine is one index line: the headword, where its definition is,
// and the headword as written when the first is its normalised key.
type dictdLine struct {
	key     entry
	written string
}

// parseDictdLine reads a line of tab-separated fields: the headword,
// the offset and the length, and optionally the headword as written.
func parseDictdLine(line string) (dictdLine, error) {
	fields := strings.Split(line, "\t")
	if len(fields) != 3 && len(fields) != 4 {
		return dictdLine{}, fmt.Errorf("%d tab-separated fields, want 3 or 4", len(fields))
	}
	offset, err := dictdNumber(fields[1])
	if err != nil {
		return dictdLine{}, fmt.Errorf("the offset: %w", err)
	}
	size, err := dictdNumber(fields[2])
	if err != nil {
		return dictdLine{}, fmt.Errorf("the length: %w", err)
	}
	if size > maxDefinitionBytes {
		return dictdLine{}, fmt.Errorf("a definition of %d bytes, past the %d allowed", size, maxDefinitionBytes)
	}
	l := dictdLine{key: entry{headword: fields[0], offset: offset, size: uint32(size)}}
	if len(fields) == 4 {
		l.written = fields[3]
	}
	for _, w := range []string{l.key.headword, l.written} {
		if len(w) > maxHeadwordBytes {
			return dictdLine{}, fmt.Errorf("a headword of %d bytes, past the %d allowed", len(w), maxHeadwordBytes)
		}
	}
	if l.key.headword == "" {
		return dictdLine{}, errors.New("an empty headword")
	}
	return l, nil
}

// isDictdInfo reports a headword dictd keeps its own information under.
func isDictdInfo(headword string) bool {
	for _, p := range dictdInfoPrefixes {
		if strings.HasPrefix(headword, p) {
			return true
		}
	}
	return false
}

// openDictd reads s's index: every headword but dictd's own, each
// found by its key and as written.
func (b *Book) openDictd(s Source) error {
	raw, err := readFileCapped(s.Index, maxIndexBytes)
	if err != nil {
		return err
	}
	entries := newIndexBuilder(bytes.Count(raw, []byte{'\n'})+1, len(raw))
	n := 0
	for line := range strings.SplitSeq(string(raw), "\n") {
		n++
		if line == "" {
			continue
		}
		l, err := parseDictdLine(line)
		if err != nil {
			return fmt.Errorf("%s:%d: %w", s.Index, n, err)
		}
		if isDictdInfo(l.key.headword) {
			continue
		}
		if entries.len() == maxEntries {
			return fmt.Errorf("%s holds more than %d entries", s.Index, maxEntries)
		}
		shown := l.key
		if l.written != "" {
			shown.headword = l.written
		}
		entries.add(shown, l.key.headword)
	}
	b.index = entries.index()
	return b.openData()
}

// dictdShortName is the name s's 00-database-short entry gives, false
// when its index has none.
func dictdShortName(s Source) (string, bool, error) {
	f, err := os.Open(s.Index)
	if err != nil {
		return "", false, fmt.Errorf("open %s: %w", s.Index, err)
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 4096), 4*maxHeadwordBytes)
	for n := 1; sc.Scan(); n++ {
		head, _, _ := strings.Cut(sc.Text(), "\t")
		if !slices.Contains(dictdShortNames, head) {
			continue
		}
		l, err := parseDictdLine(sc.Text())
		if err != nil {
			return "", false, fmt.Errorf("%s:%d: %w", s.Index, n, err)
		}
		only := newIndexBuilder(1, len(l.key.headword))
		only.add(l.key, "")
		b := &Book{name: s.Name, format: FormatDictd, data: s.Data, index: only.index()}
		if err := b.openData(); err != nil {
			return "", false, err
		}
		f, err := b.openCurrent()
		if err != nil {
			return "", false, err
		}
		defer func() { _ = f.Close() }()
		raw, err := b.read(f, l.key)
		if err != nil {
			return "", false, err
		}
		name := shortNameText(string(raw))
		return name, name != "", nil
	}
	if err := sc.Err(); err != nil {
		return "", false, fmt.Errorf("read %s: %w", s.Index, err)
	}
	return "", false, nil
}

// shortNameText is the name a 00-database-short definition holds: the
// headword's line dropped when it leads, the blanks before the name and
// the line end after it, as dictd reads it.
func shortNameText(def string) string {
	for _, p := range dictdInfoPrefixes {
		if strings.HasPrefix(def, p) {
			_, rest, _ := strings.Cut(def, "\n")
			def = rest
			break
		}
	}
	return strings.TrimSpace(strings.ToValidUTF8(def, "�"))
}

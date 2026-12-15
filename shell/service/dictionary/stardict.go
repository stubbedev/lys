package dictionary

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// The first line of a StarDict .ifo file.
const infoMagic = "StarDict's dict ifo file"

// utf8BOM may lead an .ifo file.
const utf8BOM = "\uFEFF"

// The .ifo versions read, and the one that may hold 64-bit offsets.
const (
	version2   = "2.4.2"
	version3   = "3.0.0"
	offsets32  = 32
	offsets64  = 64
	sizeLength = 4
)

// info is what a StarDict .ifo file says of its dictionary.
type info struct {
	bookname    string
	wordCount   uint64
	idxFileSize uint64
	offsetBits  int
	types       string
}

// readInfo reads and validates the .ifo file at path.
func readInfo(path string) (info, error) {
	raw, err := readFileCapped(path, maxInfoBytes)
	if err != nil {
		return info{}, err
	}
	ifo, err := parseInfo(string(raw))
	if err != nil {
		return info{}, fmt.Errorf("%s: %w", path, err)
	}
	return ifo, nil
}

// parseInfo reads an .ifo file's text: its magic line, then key=value
// lines, the first of a key kept, as StarDict reads it.
func parseInfo(text string) (info, error) {
	lines := strings.Split(strings.TrimPrefix(text, utf8BOM), "\n")
	if strings.TrimRight(lines[0], "\r") != infoMagic {
		return info{}, fmt.Errorf("the first line is %q, want %q", lines[0], infoMagic)
	}
	values := map[string]string{}
	for n, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return info{}, fmt.Errorf("line %d, %q, has no '='", n+2, line)
		}
		k = strings.TrimSpace(k)
		if _, seen := values[k]; !seen {
			values[k] = strings.TrimSpace(v)
		}
	}
	required := func(k string) (string, error) {
		v, ok := values[k]
		if !ok || v == "" {
			return "", fmt.Errorf("no %s", k)
		}
		return v, nil
	}
	count := func(k string) (uint64, error) {
		v, err := required(k)
		if err != nil {
			return 0, err
		}
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil || n == 0 {
			return 0, fmt.Errorf("%s=%q is not a positive count", k, v)
		}
		return n, nil
	}
	var ifo info
	version, err := required("version")
	if err != nil {
		return info{}, err
	}
	if version != version2 && version != version3 {
		return info{}, fmt.Errorf("version %q, want %s or %s", version, version2, version3)
	}
	if ifo.bookname, err = required("bookname"); err != nil {
		return info{}, err
	}
	if ifo.wordCount, err = count("wordcount"); err != nil {
		return info{}, err
	}
	if ifo.idxFileSize, err = count("idxfilesize"); err != nil {
		return info{}, err
	}
	ifo.offsetBits = offsets32
	if v, ok := values["idxoffsetbits"]; ok {
		switch {
		case v == strconv.Itoa(offsets32):
		case v == strconv.Itoa(offsets64) && version == version3:
			ifo.offsetBits = offsets64
		default:
			return info{}, fmt.Errorf("idxoffsetbits=%q with version %s", v, version)
		}
	}
	ifo.types = values["sametypesequence"]
	for i := range len(ifo.types) {
		if !isLower(ifo.types[i]) && !isUpper(ifo.types[i]) {
			return info{}, fmt.Errorf("sametypesequence=%q holds %q, not a type letter", ifo.types, ifo.types[i])
		}
	}
	return ifo, nil
}

// openStarDict reads s's .ifo and its .idx, inflating an .idx.gz.
func (b *Book) openStarDict(s Source) error {
	ifo, err := readInfo(s.Info)
	if err != nil {
		return err
	}
	b.types = ifo.types
	if ifo.idxFileSize > maxIndexBytes {
		return fmt.Errorf("%s says its index is %d bytes, past the %d allowed", s.Info, ifo.idxFileSize, maxIndexBytes)
	}
	if ifo.wordCount > maxEntries {
		return fmt.Errorf("%s says it holds %d entries, past the %d allowed", s.Info, ifo.wordCount, maxEntries)
	}
	raw, err := readFileCapped(s.Index, maxIndexBytes)
	if err != nil {
		return err
	}
	if strings.HasSuffix(s.Index, extGzip) {
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return fmt.Errorf("inflate %s: %w", s.Index, err)
		}
		if raw, err = readCapped(zr, maxIndexBytes, s.Index+" inflated"); err != nil {
			return err
		}
	}
	if uint64(len(raw)) != ifo.idxFileSize {
		return fmt.Errorf("%s is %d bytes, %s says %d", s.Index, len(raw), s.Info, ifo.idxFileSize)
	}
	if b.entries, err = parseIdx(raw, ifo); err != nil {
		return fmt.Errorf("%s: %w", s.Index, err)
	}
	if err := b.openData(); err != nil {
		return err
	}
	b.index(nil)
	return nil
}

// parseIdx reads an .idx file's entries: a zero-terminated headword,
// its definition's offset, 32 or 64 bits, and its size, 32 bits, both
// big-endian; exactly the count the .ifo gives.
func parseIdx(raw []byte, ifo info) ([]entry, error) {
	offsetLen := ifo.offsetBits / 8
	entries := make([]entry, 0, ifo.wordCount)
	for len(raw) > 0 {
		n := len(entries) + 1
		end := bytes.IndexByte(raw[:min(len(raw), maxHeadwordBytes+1)], 0)
		if end < 0 {
			return nil, fmt.Errorf("entry %d: no headword of at most %d bytes", n, maxHeadwordBytes)
		}
		if end == 0 {
			return nil, fmt.Errorf("entry %d: an empty headword", n)
		}
		e := entry{headword: string(raw[:end])}
		raw = raw[end+1:]
		if len(raw) < offsetLen+sizeLength {
			return nil, fmt.Errorf("entry %d, %q: cut short", n, e.headword)
		}
		if offsetLen == 8 {
			e.offset = binary.BigEndian.Uint64(raw)
		} else {
			e.offset = uint64(binary.BigEndian.Uint32(raw))
		}
		e.size = binary.BigEndian.Uint32(raw[offsetLen:])
		raw = raw[offsetLen+sizeLength:]
		if e.size > maxDefinitionBytes {
			return nil, fmt.Errorf("entry %d, %q: a definition of %d bytes, past the %d allowed", n, e.headword, e.size, maxDefinitionBytes)
		}
		if uint64(n) > ifo.wordCount {
			return nil, fmt.Errorf("more entries than the wordcount %d", ifo.wordCount)
		}
		entries = append(entries, e)
	}
	if uint64(len(entries)) != ifo.wordCount {
		return nil, fmt.Errorf("%d entries, the wordcount says %d", len(entries), ifo.wordCount)
	}
	return entries, nil
}

func isLower(c byte) bool { return 'a' <= c && c <= 'z' }

func isUpper(c byte) bool { return 'A' <= c && c <= 'Z' }

// field is one typed part of a StarDict definition.
type field struct {
	kind byte
	data []byte
}

// starDictFields splits a definition into its typed fields: the types
// of types, each without its letter, the last without its terminator or
// size, when the .ifo gives a sequence; each led by its letter
// otherwise. A lower-case field ends at a zero byte, an upper-case one
// is led by its 32-bit big-endian size.
func starDictFields(raw []byte, types string) ([]field, error) {
	var out []field
	take := func(kind byte, last bool) error {
		var data []byte
		switch {
		case last:
			data, raw = raw, nil
		case isLower(kind):
			end := bytes.IndexByte(raw, 0)
			if end < 0 {
				return fmt.Errorf("a %q field with no terminating zero byte", kind)
			}
			data, raw = raw[:end], raw[end+1:]
		case isUpper(kind):
			if len(raw) < sizeLength {
				return fmt.Errorf("a %q field cut short of its size", kind)
			}
			n := binary.BigEndian.Uint32(raw)
			raw = raw[sizeLength:]
			if uint64(n) > uint64(len(raw)) {
				return fmt.Errorf("a %q field of %d bytes, %d left", kind, n, len(raw))
			}
			data, raw = raw[:n], raw[n:]
		default:
			return fmt.Errorf("a field of type %q, not a type letter", kind)
		}
		out = append(out, field{kind: kind, data: data})
		return nil
	}
	if types != "" {
		for i := range len(types) {
			if err := take(types[i], i == len(types)-1); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	for len(raw) > 0 {
		kind := raw[0]
		raw = raw[1:]
		if err := take(kind, false); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// starDictText is the plain text of a definition's fields that hold
// text, one after another; fields that hold none, pictures and sounds
// among them, are left out.
func starDictText(raw []byte, types string) (string, error) {
	fields, err := starDictFields(raw, types)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		text := strings.ToValidUTF8(string(f.data), "�")
		switch f.kind {
		case 'm', 'l', 'y', 'k', 'w':
		case 't':
			text = "/" + strings.TrimSpace(text) + "/"
		case 'h', 'g', 'x':
			text = stripMarkup(text)
		default:
			continue
		}
		if text = strings.TrimSpace(text); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n"), nil
}

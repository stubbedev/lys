// Command emojigen writes the launcher's emoji table from Unicode's own
// data: the emoji and their groups from emoji-test.txt (Unicode Emoji),
// their names and keywords from CLDR's English annotations, both under
// the Unicode License v3. The table has the shape GTK's emoji chooser
// reads, a(aussasasu): per emoji its code points (where a skin tone
// goes, U+1F3FB), its English name twice, its keywords twice, and its
// group.
//
//	go run ./internal/tools/emojigen <emoji-test.txt> <cldr>/common service/launcher/modes/emojidata
//
// It writes en.data.gz there.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/intconv"

	"github.com/stubbedev/lys/shell/internal/gvariant"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: emojigen <emoji-test.txt> <cldr>/common <out-dir>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2], os.Args[3]); err != nil {
		fmt.Fprintln(os.Stderr, "emojigen:", err)
		os.Exit(1)
	}
}

func run(test, cldr, out string) error {
	emojis, err := readTest(test)
	if err != nil {
		return err
	}
	names := map[string]annotation{}
	for _, f := range []string{"annotations/en.xml", "annotationsDerived/en.xml"} {
		if err := readAnnotations(filepath.Join(cldr, f), names); err != nil {
			return err
		}
	}
	data, err := table(emojis, names)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil { //nolint:gosec // a source directory
		return err
	}
	return writeGzip(filepath.Join(out, "en.data.gz"), data)
}

// emoji is a fully-qualified emoji of emoji-test.txt: its code points,
// its name there, and its group's index.
type emoji struct {
	codes []uint32
	name  string
	group uint32
}

// The skin tone modifiers, U+1F3FB to U+1F3FF, the lightest of which
// marks where a tone goes; and the variation selector.
const (
	lightTone         = 0x1f3fb
	darkTone          = 0x1f3ff
	variationSelector = 0xfe0f
)

// componentGroup is emoji-test.txt's group of skin tones and hair
// styles, parts of other emoji rather than emoji to pick.
const componentGroup = "Component"

// readTest reads emoji-test.txt's fully-qualified emoji in order, each
// with its group's index among the groups in the file's order.
func readTest(path string) ([]emoji, error) {
	f, err := os.Open(path) //nolint:gosec // the source the command line names
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []emoji
	group, groupName := -1, ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if name, ok := strings.CutPrefix(line, "# group: "); ok {
			group++
			groupName = strings.TrimSpace(name)
			continue
		}
		fields, comment, ok := strings.Cut(line, "#")
		codes, status, ok2 := strings.Cut(fields, ";")
		if !ok || !ok2 || strings.TrimSpace(status) != "fully-qualified" || groupName == componentGroup {
			continue
		}
		var e emoji
		for c := range strings.FieldsSeq(codes) {
			v, err := strconv.ParseUint(c, 16, 32)
			if err != nil {
				return nil, fmt.Errorf("%s: a code point %q: %w", path, c, err)
			}
			e.codes = append(e.codes, uint32(v))
		}
		parts := strings.Fields(comment)
		if len(parts) < 3 {
			return nil, fmt.Errorf("%s: no name in %q", path, line)
		}
		e.name = strings.Join(parts[2:], " ")
		e.group = intconv.Must[uint32](group)
		out = append(out, e)
	}
	return out, sc.Err()
}

// annotation is CLDR's English for an emoji: its name and keywords.
type annotation struct {
	name     string
	keywords []string
}

// readAnnotations adds a CLDR annotations file's emoji to into, keyed
// by the emoji without variation selectors.
func readAnnotations(path string, into map[string]annotation) error {
	data, err := os.ReadFile(path) //nolint:gosec // the source the command line names
	if err != nil {
		return err
	}
	var doc struct {
		Annotations []struct {
			CP   string `xml:"cp,attr"`
			Type string `xml:"type,attr"`
			Text string `xml:",chardata"`
		} `xml:"annotations>annotation"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil { //nolint:gosec // CLDR's own annotations, read by a generator
		return fmt.Errorf("%s: %w", path, err)
	}
	for _, a := range doc.Annotations {
		key := strings.ReplaceAll(a.CP, string(rune(variationSelector)), "")
		got := into[key]
		if a.Type == "tts" {
			got.name = strings.TrimSpace(a.Text)
		} else {
			for k := range strings.SplitSeq(a.Text, "|") {
				if k = strings.TrimSpace(k); k != "" && !slices.Contains(got.keywords, k) {
					got.keywords = append(got.keywords, k)
				}
			}
		}
		into[key] = got
	}
	return nil
}

// key is an emoji's code points as a string, without variation
// selectors or skin tones.
func key(codes []uint32) string {
	var b strings.Builder
	for _, c := range codes {
		if c != variationSelector && (c < lightTone || c > darkTone) {
			b.WriteRune(intconv.Must[rune](c))
		}
	}
	return b.String()
}

// toned reports whether codes carry a skin tone, and whether every tone
// they carry is the lightest.
func toned(codes []uint32) (has, light bool) {
	light = true
	for _, c := range codes {
		if c >= lightTone && c <= darkTone {
			has = true
			light = light && c == lightTone
		}
	}
	return has, has && light
}

// table is the emoji table: every emoji of no skin tone in order, as
// the code points of its lightest-toned form where it has one (a tone's
// place marked), else its own; its CLDR name (emoji-test.txt's where
// CLDR has none) and its CLDR keywords, the name's words among them.
func table(emojis []emoji, names map[string]annotation) ([]byte, error) {
	lightest := map[string][]uint32{}
	for _, e := range emojis {
		if has, light := toned(e.codes); has && light {
			if _, ok := lightest[key(e.codes)]; !ok {
				lightest[key(e.codes)] = e.codes
			}
		}
	}
	var rows []any
	for _, e := range emojis {
		if has, _ := toned(e.codes); has {
			continue
		}
		k := key(e.codes)
		codes := e.codes
		if l, ok := lightest[k]; ok {
			codes = l
		}
		a := names[k]
		name := a.name
		if name == "" {
			name = e.name
		}
		keywords := slices.Clone(a.keywords)
		for _, w := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r == ' ' || r == ':' || r == ',' }) {
			if !slices.Contains(keywords, w) {
				keywords = append(keywords, w)
			}
		}
		slices.Sort(keywords)
		row := gvariant.Tuple{toAny(codes), name, name, strsAny(keywords), strsAny(keywords), e.group}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, errors.New("no emoji")
	}
	return gvariant.Encode("a(aussasasu)", rows)
}

func toAny(codes []uint32) []any {
	out := make([]any, len(codes))
	for i, c := range codes {
		out[i] = c
	}
	return out
}

func strsAny(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

func writeGzip(path string, data []byte) error {
	var buf bytes.Buffer
	w, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644) //nolint:gosec // a checked-in data file
}

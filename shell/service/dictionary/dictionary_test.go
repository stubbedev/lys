package dictionary

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/xdg"
)

// testChunk is the dictzip chunk length of the fixtures: small, so a
// definition crosses chunks.
const testChunk = 64

// b64 is n in dictd's base 64, as dictfmt writes it.
func b64(n uint64) string {
	if n == 0 {
		return "A"
	}
	var out []byte
	for ; n > 0; n >>= 6 {
		out = append([]byte{dictdDigits[n&63]}, out...)
	}
	return string(out)
}

// dictzipped is data as dictzip writes it: a gzip header carrying the
// RA table and a file name, each chunk deflated on its own.
func dictzipped(t *testing.T, data []byte, chunk int) []byte {
	t.Helper()
	var packed [][]byte
	for start := 0; start < len(data); start += chunk {
		var buf bytes.Buffer
		w, err := flate.NewWriter(&buf, flate.BestCompression)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data[start:min(len(data), start+chunk)]); err != nil {
			t.Fatal(err)
		}
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
		packed = append(packed, buf.Bytes())
	}
	ra := binary.LittleEndian.AppendUint16(nil, raVersion)
	ra = binary.LittleEndian.AppendUint16(ra, uint16(chunk))
	ra = binary.LittleEndian.AppendUint16(ra, uint16(len(packed)))
	for _, p := range packed {
		ra = binary.LittleEndian.AppendUint16(ra, uint16(len(p)))
	}
	extra := append([]byte{'X', 'Y', 1, 0, 0}, raSI1, raSI2)
	extra = binary.LittleEndian.AppendUint16(extra, uint16(len(ra)))
	extra = append(extra, ra...)
	out := []byte{gzipID1, gzipID2, gzipDeflate, flagExtra | flagName | flagComment, 0, 0, 0, 0, 2, 3}
	out = binary.LittleEndian.AppendUint16(out, uint16(len(extra)))
	out = append(out, extra...)
	out = append(out, "words.dict\x00a comment\x00"...)
	for _, p := range packed {
		out = append(out, p...)
	}
	out = binary.LittleEndian.AppendUint32(out, crc32.ChecksumIEEE(data))
	return binary.LittleEndian.AppendUint32(out, uint32(len(data)))
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// dictdDef is a dictd entry of a fixture: its index key, its headword
// as written ("" for the key alone), and its definition.
type dictdDef struct{ key, written, text string }

// dictdFixture writes a dictd dictionary of defs into dir, its data
// dictzipped when zipped, and returns its source.
func dictdFixture(t *testing.T, dir, stem string, defs []dictdDef, zipped bool) Source {
	t.Helper()
	var data bytes.Buffer
	var index strings.Builder
	for _, d := range defs {
		start := data.Len()
		data.WriteString(d.text)
		index.WriteString(d.key + "\t" + b64(uint64(start)) + "\t" + b64(uint64(len(d.text))))
		if d.written != "" {
			index.WriteString("\t" + d.written)
		}
		index.WriteString("\n")
	}
	s := Source{Format: FormatDictd, Name: stem, Index: filepath.Join(dir, stem+".index"), Data: filepath.Join(dir, stem+".dict")}
	write(t, s.Index, []byte(index.String()))
	raw := data.Bytes()
	if zipped {
		s.Data += ".dz"
		raw = dictzipped(t, raw, testChunk)
	}
	write(t, s.Data, raw)
	return s
}

var englishDefs = []dictdDef{
	{key: "00-database-short", text: "00-database-short\n     The Test Dictionary (2026)\n"},
	{key: "00-database-url", text: "00-database-url\n     https://example.org\n"},
	{key: "apple", text: "apple\n  A round fruit that grows on trees, red, green or yellow, and crisp.\n\n"},
	{key: "apple", written: "Apple", text: "Apple\n  A company that makes computers.\n"},
	{key: "banana", text: "banana\n  A long curved fruit with a yellow skin.\n"},
	{key: "newyork", written: "New York", text: "New York\n  A city on the east coast of the United States.\n"},
	{key: "straße", text: "Straße\n  German for street.\n"},
}

func TestDictdLooksUpHeadwordsCaseAside(t *testing.T) {
	for _, zipped := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "dictzip"}[zipped], func(t *testing.T) {
			s := dictdFixture(t, t.TempDir(), "test", englishDefs, zipped)
			b, err := Open(s)
			if err != nil {
				t.Fatal(err)
			}
			got, err := b.Lookup("APPLE", 5)
			if err != nil {
				t.Fatal(err)
			}
			want := []Definition{
				{Dictionary: "test", Headword: "apple", Text: "apple\n  A round fruit that grows on trees, red, green or yellow, and crisp."},
				{Dictionary: "test", Headword: "Apple", Text: "Apple\n  A company that makes computers."},
			}
			if !slices.Equal(got, want) {
				t.Errorf("APPLE: %q, want %q", got, want)
			}
			if got, err := b.Lookup("apple", 1); err != nil || len(got) != 1 || got[0].Headword != "apple" {
				t.Errorf("apple, limit 1: %q, %v; want the first in index order", got, err)
			}
			for _, word := range []string{"new york", "NEWYORK", "STRASSE", "Straße"} {
				got, err := b.Lookup(word, 5)
				if err != nil {
					t.Fatal(err)
				}
				if strings.EqualFold(word, "STRASSE") {
					if len(got) != 0 {
						t.Errorf("%q found %q: simple folding does not expand ß", word, got)
					}
					continue
				}
				if len(got) != 1 {
					t.Errorf("%q: %q, want one definition", word, got)
				}
			}
		})
	}
}

func TestDictdFindsNothingForWordsItLacks(t *testing.T) {
	b, err := Open(dictdFixture(t, t.TempDir(), "test", englishDefs, true))
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"cherry", "", "appl", "00-database-short", "00-database-url"} {
		if got, err := b.Lookup(word, 5); err != nil || got != nil {
			t.Errorf("%q: %q, %v; want nothing", word, got, err)
		}
	}
	if _, err := b.Lookup("apple", 0); err == nil {
		t.Error("a limit of 0 was taken")
	}
}

func TestDictdIndexErrorsNameTheFileAndLine(t *testing.T) {
	dir := t.TempDir()
	s := dictdFixture(t, dir, "test", englishDefs, false)
	for name, line := range map[string]string{
		"bad digit":       "cherry\tA!\tB\n",
		"missing field":   "cherry\tA\n",
		"too many fields": "cherry\tA\tB\tC\tD\n",
		"empty offset":    "cherry\t\tB\n",
		"empty headword":  "\tA\tB\n",
		"oversize":        "cherry\tA\t" + b64(maxDefinitionBytes+1) + "\n",
		"long headword":   strings.Repeat("x", maxHeadwordBytes+1) + "\tA\tB\n",
		"overflow":        "cherry\t" + strings.Repeat("/", maxDictdDigits) + "\tB\n",
		"past the data":   "cherry\t" + b64(1<<20) + "\tB\n",
	} {
		t.Run(name, func(t *testing.T) {
			write(t, s.Index, []byte("apple\tA\tB\n"+line))
			_, err := Open(s)
			if err == nil {
				t.Fatal("the index opened")
			}
			if name != "past the data" && !strings.Contains(err.Error(), s.Index+":2:") {
				t.Errorf("%v, want it to name %s:2", err, s.Index)
			}
		})
	}
}

func TestDictzipWithoutRandomAccessIsRefused(t *testing.T) {
	dir := t.TempDir()
	s := dictdFixture(t, dir, "test", englishDefs, true)
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write([]byte("apple\n  A fruit.\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	write(t, s.Data, buf.Bytes())
	write(t, s.Index, []byte("apple\tA\tR\n"))
	if _, err := Open(s); err == nil || !strings.Contains(err.Error(), "not dictzip") {
		t.Errorf("a gzip file without RA: %v, want not dictzip", err)
	}
}

func TestDictzipReadsAcrossChunks(t *testing.T) {
	data := []byte(strings.Repeat("0123456789abcdef", 40))
	path := filepath.Join(t.TempDir(), "x.dict.dz")
	write(t, path, dictzipped(t, data, testChunk))
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	z, err := readDictzip(f, fi.Size())
	if err != nil {
		t.Fatal(err)
	}
	if z.total != uint64(len(data)) {
		t.Errorf("total %d, want %d", z.total, len(data))
	}
	for _, span := range [][2]int{{0, 1}, {60, 10}, {63, 130}, {600, 40}, {0, len(data)}} {
		got, err := z.read(f, uint64(span[0]), uint32(span[1]))
		if err != nil {
			t.Fatal(err)
		}
		if want := data[span[0] : span[0]+span[1]]; !bytes.Equal(got, want) {
			t.Errorf("%v: %q, want %q", span, got, want)
		}
	}
}

func TestALookupAfterTheDataLeftSaysItIsGone(t *testing.T) {
	s := dictdFixture(t, t.TempDir(), "test", englishDefs, true)
	b, err := Open(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(s.Data); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Lookup("apple", 1); !errors.Is(err, ErrGone) {
		t.Errorf("%v, want ErrGone", err)
	}
	if got, err := b.Lookup("cherry", 1); err != nil || got != nil {
		t.Errorf("a word the index lacks read the data: %q, %v", got, err)
	}
}

func TestALookupAfterTheDataChangedFails(t *testing.T) {
	s := dictdFixture(t, t.TempDir(), "test", englishDefs, false)
	b, err := Open(s)
	if err != nil {
		t.Fatal(err)
	}
	write(t, s.Data, []byte("shorter"))
	_, err = b.Lookup("apple", 1)
	if err == nil || errors.Is(err, ErrGone) || !strings.Contains(err.Error(), "changed") {
		t.Errorf("%v, want a changed data file named", err)
	}
}

// starDictEntry is a StarDict fixture entry: its headword and its
// definition's bytes as they lie in the .dict.
type starDictEntry struct {
	word string
	data []byte
}

// starDictOptions shape a StarDict fixture.
type starDictOptions struct {
	ifo          string
	types        string
	offsets64    bool
	idxGzipped   bool
	dataZipped   bool
	wordCountAdd int
}

func starDictFixture(t *testing.T, dir, stem string, entries []starDictEntry, o starDictOptions) Source {
	t.Helper()
	var data, idx bytes.Buffer
	for _, e := range entries {
		idx.WriteString(e.word + "\x00")
		if o.offsets64 {
			idx.Write(binary.BigEndian.AppendUint64(nil, uint64(data.Len())))
		} else {
			idx.Write(binary.BigEndian.AppendUint32(nil, uint32(data.Len())))
		}
		idx.Write(binary.BigEndian.AppendUint32(nil, uint32(len(e.data))))
		data.Write(e.data)
	}
	ifo := o.ifo
	if ifo == "" {
		version := "2.4.2"
		if o.offsets64 {
			version = "3.0.0"
		}
		ifo = "StarDict's dict ifo file\nversion=" + version + "\nbookname=Test Book\n" +
			"wordcount=" + strconv.Itoa(len(entries)+o.wordCountAdd) + "\nidxfilesize=" + strconv.Itoa(idx.Len()) + "\n"
		if o.offsets64 {
			ifo += "idxoffsetbits=64\n"
		}
		if o.types != "" {
			ifo += "sametypesequence=" + o.types + "\n"
		}
	}
	s := Source{Format: FormatStarDict, Name: "Test Book", Info: filepath.Join(dir, stem+".ifo"), Index: filepath.Join(dir, stem+".idx"), Data: filepath.Join(dir, stem+".dict")}
	write(t, s.Info, []byte(ifo))
	idxRaw := idx.Bytes()
	if o.idxGzipped {
		var buf bytes.Buffer
		w := gzip.NewWriter(&buf)
		if _, err := w.Write(idxRaw); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		s.Index += ".gz"
		idxRaw = buf.Bytes()
	}
	write(t, s.Index, idxRaw)
	dataRaw := data.Bytes()
	if o.dataZipped {
		s.Data += ".dz"
		dataRaw = dictzipped(t, dataRaw, testChunk)
	}
	write(t, s.Data, dataRaw)
	return s
}

func sized(kind byte, data string) []byte {
	out := append([]byte{kind}, binary.BigEndian.AppendUint32(nil, uint32(len(data)))...)
	return append(out, data...)
}

func TestStarDictReadsEachLayout(t *testing.T) {
	typed := []starDictEntry{
		{word: "a", data: []byte("tɑː\x00The first letter.")},
		{word: "Apple", data: []byte("ˈæp.əl\x00A round fruit, <b>crisp</b>.")},
		{word: "apple", data: []byte("ˈæp.əl\x00A company.")},
		{word: "zebra", data: []byte("ˈzeb.rə\x00" + strings.Repeat("A striped animal. ", 20))},
	}
	untyped := []starDictEntry{
		{word: "a", data: []byte("mThe first letter.\x00")},
		{word: "apple", data: slices.Concat([]byte("tˈæp.əl\x00"), sized('P', "\x89PNG...."), []byte("h<b>A</b> round fruit &amp; <i>crisp</i>.<br>Also a tree&#46;\x00"))},
		{word: "picture", data: sized('P', "\x89PNG....")},
	}
	for _, c := range []struct {
		name    string
		entries []starDictEntry
		o       starDictOptions
		word    string
		want    []string
	}{
		{"sametypesequence", typed, starDictOptions{types: "tm"}, "APPLE", []string{"/ˈæp.əl/\nA round fruit, <b>crisp</b>.", "/ˈæp.əl/\nA company."}},
		{"sametypesequence, 64-bit, gzipped, dictzip", typed, starDictOptions{types: "tm", offsets64: true, idxGzipped: true, dataZipped: true}, "zebra", []string{"/ˈzeb.rə/\n" + strings.TrimSpace(strings.Repeat("A striped animal. ", 20))}},
		{"typed fields", untyped, starDictOptions{}, "Apple", []string{"/ˈæp.əl/\nA round fruit & crisp.\nAlso a tree."}},
		{"typed fields, dictzip", untyped, starDictOptions{dataZipped: true}, "a", []string{"The first letter."}},
		{"a picture alone shows nothing", untyped, starDictOptions{}, "picture", nil},
		{"a word not there", untyped, starDictOptions{}, "cherry", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := starDictFixture(t, t.TempDir(), "book", c.entries, c.o)
			b, err := Open(s)
			if err != nil {
				t.Fatal(err)
			}
			got, err := b.Lookup(c.word, 5)
			if err != nil {
				t.Fatal(err)
			}
			var texts []string
			for _, d := range got {
				if d.Dictionary != "Test Book" {
					t.Errorf("dictionary %q", d.Dictionary)
				}
				texts = append(texts, d.Text)
			}
			if !slices.Equal(texts, c.want) {
				t.Errorf("%q: %q, want %q", c.word, texts, c.want)
			}
		})
	}
}

func TestStarDictRefusesBadFiles(t *testing.T) {
	entries := []starDictEntry{{word: "a", data: []byte("x")}}
	header := "StarDict's dict ifo file\nversion=2.4.2\nbookname=B\n"
	for name, o := range map[string]starDictOptions{
		"bad magic":            {ifo: "StarDict dictionary\nversion=2.4.2\nbookname=B\nwordcount=1\nidxfilesize=10\n"},
		"no wordcount":         {ifo: header + "idxfilesize=10\n"},
		"zero wordcount":       {ifo: header + "wordcount=0\nidxfilesize=10\n"},
		"no bookname":          {ifo: "StarDict's dict ifo file\nversion=2.4.2\nwordcount=1\nidxfilesize=10\n"},
		"bad version":          {ifo: "StarDict's dict ifo file\nversion=1.0\nbookname=B\nwordcount=1\nidxfilesize=10\n"},
		"64-bit in 2.4.2":      {ifo: header + "wordcount=1\nidxfilesize=14\nidxoffsetbits=64\n"},
		"wrong idxfilesize":    {ifo: header + "wordcount=1\nidxfilesize=11\n"},
		"wordcount too high":   {wordCountAdd: 1},
		"bad sametypesequence": {ifo: header + "wordcount=1\nidxfilesize=10\nsametypesequence=m1\n"},
		"a line without =":     {ifo: header + "wordcount=1\nidxfilesize=10\nnonsense\n"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Open(starDictFixture(t, t.TempDir(), "book", entries, o)); err == nil {
				t.Error("it opened")
			}
		})
	}
	for name, counts := range map[string][2]int{
		"wordcount":   {maxEntries + 1, 10},
		"idxfilesize": {1, maxIndexBytes + 1},
	} {
		t.Run(name+" past what is allowed", func(t *testing.T) {
			ifo := fmt.Sprintf("%swordcount=%d\nidxfilesize=%d\n", header, counts[0], counts[1])
			_, err := Open(starDictFixture(t, t.TempDir(), "book", entries, starDictOptions{ifo: ifo}))
			if err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "allowed") {
				t.Errorf("%v, want %s refused by its limit", err, name)
			}
		})
	}
	t.Run("oversize definition", func(t *testing.T) {
		s := starDictFixture(t, t.TempDir(), "book", entries, starDictOptions{})
		idx := append([]byte("a\x00"), binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 0), maxDefinitionBytes+1)...)
		write(t, s.Index, idx)
		if _, err := Open(s); err == nil || !strings.Contains(err.Error(), "past the") {
			t.Errorf("%v, want the size refused", err)
		}
	})
	t.Run("malformed field", func(t *testing.T) {
		b, err := Open(starDictFixture(t, t.TempDir(), "book", []starDictEntry{{word: "a", data: []byte("mno terminator")}}, starDictOptions{}))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.Lookup("a", 1); err == nil {
			t.Error("a field without its terminator was read")
		}
	})
}

func TestAnOpenBookIsAFewObjects(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const words = 20_000
	defs := make([]dictdDef, words)
	entries := make([]starDictEntry, words)
	for i := range words {
		word := "Headword" + strconv.Itoa(i)
		defs[i] = dictdDef{key: strings.ToLower(word), written: word, text: "x"}
		entries[i] = starDictEntry{word: word, data: []byte("x")}
	}
	for name, s := range map[string]Source{
		"dictd":    dictdFixture(t, t.TempDir(), "book", defs, false),
		"StarDict": starDictFixture(t, t.TempDir(), "book", entries, starDictOptions{}),
	} {
		held := testbuild.Held(func() *Book {
			b, err := Open(s)
			if err != nil {
				t.Fatal(err)
			}
			return b
		})
		if held.Mallocs > 32 || held.Bytes > 40*words {
			t.Errorf("%s: %d headwords are %d objects of %d B, want at most 32 of %d", name, words, held.Mallocs, held.Bytes, 40*words)
		}
	}
}

func TestStripMarkup(t *testing.T) {
	for in, want := range map[string]string{
		"<b>big</b> &amp; <i>bold</i><br>next&#233; &#x41;": "big & bold\nnexté A",
		"<p>one</p><p>two</p>":                              "one\ntwo",
		"a &unknown; b &lt;c&gt; &quot;d&apos;":             "a &unknown; b <c> \"d'",
		"<k>word</k>\n\n\n\n<dtrn>meaning</dtrn>":           "word\n\nmeaning",
		"tail &":                                "tail &",
		"<span foreground=\"red\">pango</span>": "pango",
		"unclosed <tag":                         "unclosed",
	} {
		if got := stripMarkup(in); got != want {
			t.Errorf("stripMarkup(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFindListsEachInstalledDictionary(t *testing.T) {
	root := t.TempDir()
	dictd := filepath.Join(root, "share", "dictd")
	stardict := filepath.Join(root, "share", "stardict", "dic")
	named := dictdFixture(t, dictd, "named", englishDefs, true)
	plain := dictdFixture(t, dictd, "plain", englishDefs[2:], false)
	book := starDictFixture(t, filepath.Join(stardict, "book-folder"), "book", []starDictEntry{{word: "a", data: []byte("x")}}, starDictOptions{types: "m"})
	write(t, filepath.Join(dictd, "orphan.index"), []byte("a\tA\tB\n"))
	write(t, filepath.Join(dictd, "readme.txt"), []byte("not a dictionary"))
	got, err := Find([]string{dictd, stardict, filepath.Join(root, "missing")})
	if err == nil || !strings.Contains(err.Error(), "orphan") {
		t.Errorf("%v, want the index without data named", err)
	}
	named.Name = "The Test Dictionary (2026)"
	want := []Source{book, named, plain}
	if !slices.Equal(got, want) {
		t.Errorf("found %+v, want %+v", got, want)
	}
	if got, err := Find([]string{filepath.Join(root, "missing")}); err != nil || got != nil {
		t.Errorf("a missing directory: %v, %v", got, err)
	}
}

func TestSearchDirsFollowTheDataDirectories(t *testing.T) {
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	got := SearchDirs(env(map[string]string{xdg.DataHomeEnv: "/home/u/.local/share", xdg.DataDirsEnv: "/nix/share:relative:/usr/share:/nix/share"}), "/home/u")
	want := []string{
		"/home/u/.local/share/dictd", "/home/u/.local/share/stardict/dic",
		"/nix/share/dictd", "/nix/share/stardict/dic",
		"/usr/share/dictd", "/usr/share/stardict/dic",
		"/home/u/.stardict/dic",
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	got = SearchDirs(env(map[string]string{"HOME": "/h"}), "relative")
	want = []string{"/h/.local/share/dictd", "/h/.local/share/stardict/dic", "/usr/local/share/dictd", "/usr/local/share/stardict/dic", "/usr/share/dictd", "/usr/share/stardict/dic"}
	if !slices.Equal(got, want) {
		t.Errorf("without a home: %q, want %q", got, want)
	}
}

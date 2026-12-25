package mime

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/desktop/mime/mimetest"
	"github.com/stubbedev/lys/lib/livedb"
	"github.com/stubbedev/lys/lib/mediatype"
)

type testRule struct {
	indent, offset, wordSize, rangeLen int
	value, mask                        string
}

func (r testRule) encode() string {
	var b strings.Builder
	if r.indent > 0 {
		b.WriteString(strconv.Itoa(r.indent))
	}
	b.WriteString(">" + strconv.Itoa(r.offset) + "=")
	b.Write(binary.BigEndian.AppendUint16(nil, uint16(len(r.value))))
	b.WriteString(r.value)
	if r.mask != "" {
		b.WriteString("&" + r.mask)
	}
	if r.wordSize > 0 {
		b.WriteString("~" + strconv.Itoa(r.wordSize))
	}
	if r.rangeLen > 0 {
		b.WriteString("+" + strconv.Itoa(r.rangeLen))
	}
	b.WriteString("\n")
	return b.String()
}

func magicFile(sections map[string][]testRule, order ...string) string {
	var b strings.Builder
	b.WriteString(magicHeader)
	for _, header := range order {
		b.WriteString("[" + header + "]\n")
		for _, r := range sections[header] {
			b.WriteString(r.encode())
		}
	}
	return b.String()
}

func writeDB(t *testing.T, files map[string]string) *Database {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "mime"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, "mime", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return Load([]string{dir})
}

func sniffFixture(t *testing.T) *Database {
	t.Helper()
	sections := map[string][]testRule{
		"50:image/png": {{value: "\x89PNG"}},
		"60:application/x-nested": {
			{value: "NEST"},
			{indent: 1, offset: 8, value: "kid"},
		},
		"40:application/x-masked": {{value: "\xF0", mask: "\xF0"}},
		"45:application/x-ranged": {{offset: 4, rangeLen: 8, value: "FAR"}},
		"55:application/x-word":   {{value: "\x01\x02\x03\x04", wordSize: 4}},
		"80:application/msword":   {{value: "\xD0\xCF\x11\xE0"}},
		"30:text/x-lowprio":       {{value: "\x89PN"}},
	}
	magic := magicFile(sections, "80:application/msword", "60:application/x-nested", "55:application/x-word", "50:image/png", "45:application/x-ranged", "40:application/x-masked", "30:text/x-lowprio")
	return writeDB(t, map[string]string{
		"globs2":     "50:image/png:*.png\n50:application/msword:*.doc\n50:text/x-doc:*.doc\n50:text/plain:*.txt\n",
		"subclasses": "application/x-word-subtype application/msword\n",
		"magic":      magic,
	})
}

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTypeOfFile(t *testing.T) {
	db := sniffFixture(t)
	dir := t.TempDir()
	cases := map[string]struct{ name, body string }{
		mediatype.PNG:          {"fake.png", "plain text, but one glob claims the name"},
		mediatype.Text:         {"notes", "hello\nworld\t\x1b[0m\n"},
		Unknown:                {"blob", "\x00\x01\x02binary"},
		"application/x-nested": {"nested", "NEST....kid"},
		"application/x-masked": {"masked", "\xF7rest"},
		"application/x-ranged": {"ranged", "........FAR"},
		mediatype.DOC:          {"word.doc", "\xD0\xCF\x11\xE0 ole"},
		"text/x-doc":           {"text.doc", "a doc that is text"},
	}
	for want, c := range cases {
		path := writeFile(t, dir, c.name, c.body)
		got, err := db.TypeOfFile(path)
		if err != nil || got != want {
			t.Errorf("TypeOfFile(%s) = %q %v, want %q", c.name, got, err, want)
		}
	}
	if got, err := db.TypeOfFile(writeFile(t, dir, "empty", "")); err != nil || got != mediatype.Text {
		t.Errorf("an empty file = %q %v, want %q", got, err, mediatype.Text)
	}
	if got, err := db.TypeOfFile(writeFile(t, dir, "png-magic", "\x89PNG\r\n")); err != nil || got != mediatype.PNG {
		t.Errorf("a nameless PNG = %q %v, want image/png: the higher-priority section wins", got, err)
	}
}

func TestTypeOfFileRejectsWhatMagicDoesNotMatch(t *testing.T) {
	db := sniffFixture(t)
	dir := t.TempDir()
	for name, body := range map[string]string{
		"nested-without-child": "NEST....xyz",
		"masked-low-nibble":    "\x0Frest",
		"ranged-too-far":       "............FAR",
		"short":                "NE",
	} {
		got, err := db.TypeOfFile(writeFile(t, dir, name, body))
		if err != nil {
			t.Fatal(err)
		}
		if got != mediatype.Text && got != Unknown {
			t.Errorf("%s = %q, want no magic match", name, got)
		}
	}
}

func TestTypeOfFileSwapsWordsOnLittleEndianHosts(t *testing.T) {
	db := sniffFixture(t)
	body := "\x01\x02\x03\x04"
	if littleEndian {
		body = "\x04\x03\x02\x01"
	}
	if got, err := db.TypeOfFile(writeFile(t, t.TempDir(), "word", body)); err != nil || got != "application/x-word" {
		t.Errorf("a host-order word = %q %v, want application/x-word", got, err)
	}
}

func TestTypeOfFileOfInodes(t *testing.T) {
	db := sniffFixture(t)
	dir := t.TempDir()
	if got, err := db.TypeOfFile(dir); err != nil || got != mediatype.Directory {
		t.Errorf("a directory = %q %v", got, err)
	}
	fifo := filepath.Join(dir, "pipe.png")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := db.TypeOfFile(fifo); err != nil || got != mediatype.Fifo {
		t.Errorf("a fifo named like a PNG = %q %v, want %q, never opened", got, err, mediatype.Fifo)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if got, err := db.TypeOfFile(link); err != nil || got != mediatype.Directory {
		t.Errorf("a symlink to a directory = %q %v", got, err)
	}
	missing := filepath.Join(dir, "missing")
	if _, err := db.TypeOfFile(missing); err == nil || !strings.Contains(err.Error(), missing) {
		t.Errorf("a missing file = %v, want an error naming it", err)
	}
}

func TestMalformedMagicFailsOnlyTheSniff(t *testing.T) {
	for name, magic := range map[string]string{
		"no header":      "[50:image/png]\n>0=\x00\x01x\n",
		"truncated":      magicHeader + "[50:image/png]\n>0=\x00\x09x\n",
		"rule first":     magicHeader + ">0=\x00\x01x\n",
		"no newline":     magicHeader + "[50:image/png]\n>0=\x00\x01xjunk\n",
		"bad priority":   magicHeader + "[high:image/png]\n>0=\x00\x01x\n",
		"zero range len": magicHeader + "[50:image/png]\n>0=\x00\x01x+0\n",
	} {
		db := writeDB(t, map[string]string{"globs2": "50:image/png:*.png\n", "magic": magic})
		dir := t.TempDir()
		if got, err := db.TypeOfFile(writeFile(t, dir, "a.png", "x")); err != nil || got != mediatype.PNG {
			t.Errorf("%s: a single glob = %q %v, needs no magic", name, got, err)
		}
		if _, err := db.TypeOfFile(writeFile(t, dir, "nameless", "x")); err == nil || !strings.Contains(err.Error(), "magic") {
			t.Errorf("%s: a sniff = %v, want the magic file's error", name, err)
		}
	}
}

func TestLineage(t *testing.T) {
	db := writeDB(t, map[string]string{
		"aliases":    "application/x-alias application/x-real\n",
		"subclasses": "application/x-real application/xml\napplication/xml text/plain\ntext/x-python text/x-script\ntext/x-script application/x-executable\n",
	})
	for mimeType, want := range map[string][]string{
		"application/x-alias": {"application/x-real", mediatype.XML, mediatype.Text},
		"text/x-python":       {"text/x-python", "text/x-script", "application/x-executable", mediatype.Text},
		"text/x-orphan":       {"text/x-orphan", mediatype.Text},
		mediatype.PNG:         {mediatype.PNG},
		mediatype.Text:        {mediatype.Text},
	} {
		if got := db.Lineage(mimeType); !slices.Equal(got, want) {
			t.Errorf("Lineage(%s) = %q, want %q", mimeType, got, want)
		}
	}
}

func TestAFontCollectionIsTypedByNameAndContentsWhateverSharedMimeInfoSays(t *testing.T) {
	const (
		chart = "application/vnd.oasis.opendocument.chart-template"
	)
	magic := magicFile(map[string][]testRule{
		"70:" + chart: {
			{value: "PK\x03\x04"},
			{indent: 1, offset: 30, value: "mimetype"},
			{indent: 2, offset: 38, value: chart},
		},
		"50:" + mediatype.ICO: {{value: "\x00\x00\x01\x00"}},
	}, "70:"+chart, "50:"+mediatype.ICO)
	db := Load([]string{mimetest.Dir(t, map[string]string{"magic": magic, "subclasses": chart + " application/zip\n"})})
	for _, name := range []string{"Fonts.otc", "Fonts.dfont", "Fonts.ttc", "FONTS.OTC"} {
		if got := db.TypeByName(name); got != mediatype.FontCollection {
			t.Errorf("TypeByName(%s) = %s, want %s", name, got, mediatype.FontCollection)
		}
	}
	dir := t.TempDir()
	for _, c := range []struct {
		name, data, want string
	}{
		{"Fonts.otc", "ttcf\x00\x01\x00\x00", mediatype.FontCollection},
		{"Fonts.dfont", "\x00\x00\x01\x00\x00\x00\x02\x00", mediatype.FontCollection},
		{"fonts", "ttcf\x00\x02\x00\x00", mediatype.FontCollection},
		{"chart.otc", "PK\x03\x04" + strings.Repeat("\x00", 26) + "mimetype" + chart, chart},
		{"picture.ico", "\x00\x00\x01\x00\x00\x00\x02\x00", mediatype.ICO},
		{"picture", "\x00\x00\x01\x00\x00\x00\x02\x00", mediatype.ICO},
	} {
		path := filepath.Join(dir, c.name)
		if err := os.WriteFile(path, []byte(c.data), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := db.TypeOfFile(path); err != nil || got != c.want {
			t.Errorf("TypeOfFile(%s) = %s, %v, want %s", c.name, got, err, c.want)
		}
	}
}

// A log or shared memory is named by no single glob, so its type is asked
// of its contents, which must not be opened while the database is.
func TestTypeOfFileOpensNoLiveDatabase(t *testing.T) {
	db := sniffFixture(t)
	path := writeFile(t, t.TempDir(), "history.db-shm", "text")
	release := livedb.Hold(strings.TrimSuffix(path, "-shm"))
	defer release()
	writeFile(t, filepath.Dir(path), "history.db", "text")
	if got, err := db.TypeOfFile(path); !errors.Is(err, livedb.ErrLive) {
		t.Errorf("type %q, %v, want the file refused", got, err)
	}
	release()
	if got, err := db.TypeOfFile(path); err != nil || got != mediatype.Text {
		t.Errorf("type %q, %v once the database closed, want %q", got, err, mediatype.Text)
	}
}

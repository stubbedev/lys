package preview

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
	"github.com/ulikunitz/xz/lzma"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/desktop/docrender"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	lysinter "github.com/stubbedev/lys/lib/inter"
	"github.com/stubbedev/lys/lib/livedb"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render/fonttest"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"
)

// The richer types show as their own renderers, and only those types:
// every archive lib/archive reads, a single compressed file among them,
// lists; an EPUB, though a zip, is a document and no archive, and so is
// a word processor's document classed under a zip.
func TestTheRicherTypesHaveTheirRenderers(t *testing.T) {
	db := testDB(t)
	for mimeType, want := range map[string]Renderer{
		mediatype.SVG: Image, "image/heif": Image, mediatype.JXL: Image, mediatype.AVIF: Image, mediatype.Markdown: Markdown, mediatype.CSV: Table, "text/tab-separated-values": Table,
		mediatype.Zip: Archive, mediatype.Tar: Archive, "application/x-compressed-tar": Archive,
		"application/x-bzip2-compressed-tar": Archive, "application/x-xz-compressed-tar": Archive, "application/x-lzma-compressed-tar": Archive,
		"application/x-zstd-compressed-tar": Archive, mediatype.SevenZip: Archive, mediatype.TTF: Font, mediatype.WOFF: Font, mediatype.WOFF2: Font, mediatype.FontCollection: Font,
		mediatype.JSON: Text, "application/x-desktop": Text,
		mediatype.XZ: Archive, mediatype.Gzip: Archive, "application/vnd.rar": Archive, "application/x-cpio": Archive,
		mediatype.EPUB: Thumbnail, mediatype.XLSX: Thumbnail,
	} {
		if got := RendererFor(db, mimeType); got != want {
			t.Errorf("RendererFor(%s) = %v, want %v", mimeType, got, want)
		}
	}
}

// showIn shows the file name, written with data in a new folder, in a
// view from h and lays it out.
func showIn(t *testing.T, h *harness, v *View, name string, data []byte) string {
	t.Helper()
	path := writeFile(t, filepath.Join(t.TempDir(), name), data)
	h.show(v, path)
	lay(v.Root())
	return path
}

// An SVG drawing is drawn to fill the picture box at its aspect, small
// as it says it is, its own size in the detail line; one lys does not
// draw shows its source instead.
func TestAnSVGDrawingShowsDrawn(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	showIn(t, h, v, "badge.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 12"><rect width="24" height="12" fill="#3366ff"/></svg>`))
	views := treetest.All[*widget.ImageView](v.Root())
	if v.Renderer() != Image || len(views) != 1 {
		t.Fatalf("badge.svg shows as %v with %d image views", v.Renderer(), len(views))
	}
	if b := views[0].Bounds(); b.W != 320 || b.H != 160 {
		t.Errorf("the 24x12 drawing shows at %dx%d, want it filling 320x160", b.W, b.H)
	}
	if img := v.shown.picture.img.Bounds(); img.Dx() != 640 || img.Dy() != 320 {
		t.Errorf("the drawing is drawn at %v, want twice the box for HiDPI", img)
	}
	if info := v.info.Text(); !strings.Contains(info, " · 24 × 12 · ") {
		t.Errorf("the drawing's detail line is %q, want its own size", info)
	}
	for name, src := range map[string]string{
		"sizeless.svg": `<svg xmlns="http://www.w3.org/2000/svg"><rect width="4" height="4"/></svg>`,
		"broken.svg":   `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><rect width="4"`,
	} {
		showIn(t, h, v, name, []byte(src))
		if v.Renderer() != Text || v.code.Text() != src {
			t.Errorf("%s shows as %v, want its source as text", name, v.Renderer())
		}
	}
	if held := h.src.Pictures.Held(); held != 0 {
		t.Errorf("the drawings no longer shown hold %d bytes", held)
	}
}

// A Markdown file shows in the document view, filling the text box
// from its top: its heading, paragraph, list and code as blocks. One
// that is not text shows its icon.
func TestAMarkdownFileShowsRendered(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	showIn(t, h, v, "README.md", []byte("# Notes\n\nA **strong** point.\n\n- one\n\n```\ncode\n```\n"))
	if v.Renderer() != Markdown || v.markdown.Document() == nil {
		t.Fatalf("README.md shows as %v", v.Renderer())
	}
	want := []uidoc.Block{
		uidoc.Heading{Level: 1, Text: uidoc.Inline{{Text: "Notes"}}},
		uidoc.Paragraph{Text: uidoc.Inline{{Text: "A "}, {Text: "strong", Style: uidoc.Strong}, {Text: " point."}}},
		uidoc.List{Tight: true, Items: []uidoc.Item{{Blocks: []uidoc.Block{uidoc.Paragraph{Text: uidoc.Inline{{Text: "one"}}}}}}},
		uidoc.Code{Text: "code\n"},
	}
	if got := v.markdown.Document().Blocks(); !reflect.DeepEqual(got, want) {
		t.Errorf("README.md shows\n%#v\nwant\n%#v", got, want)
	}
	if b := v.markdown.Scroll().Bounds(); b.W != 320 || b.H != 200 || v.markdown.Laid() == 0 {
		t.Errorf("the Markdown shows in %v, %d rows laid out, want the text box filled", b, v.markdown.Laid())
	}
	showIn(t, h, v, "blob.md", []byte("\x00\x01binary"))
	if v.Renderer() != Icon || v.markdown.Document() != nil {
		t.Errorf("a binary .md shows as %v", v.Renderer())
	}
}

// A cut Markdown head ends at its last whole block: the line cut short
// goes, and so does a last block the cut may have fallen inside (a
// paragraph or quote not closed by a blank line, an open fence, a list,
// a table); headings, closed fences and closed paragraphs stay. A head
// read whole keeps every block.
func TestAMarkdownHeadCutsOnABlock(t *testing.T) {
	heading := uidoc.Heading{Level: 1, Text: uidoc.Inline{{Text: "A"}}}
	for _, c := range []struct {
		name, src string
		cut       bool
		want      []uidoc.Block
	}{
		{"open paragraph", "# A\n\npara one\npara go", true, []uidoc.Block{heading}},
		{"paragraph past a whole line", "# A\n\npara one\n", true, []uidoc.Block{heading}},
		{"open quote", "# A\n> q\n> r", true, []uidoc.Block{heading}},
		{"closed paragraph", "para one\n\n# Hea", true, []uidoc.Block{uidoc.Paragraph{Text: uidoc.Inline{{Text: "para one"}}}}},
		{"open fence", "# A\n```\nline one\nline t", true, []uidoc.Block{heading}},
		{"closed fence", "```\nline one\n```\nnext li", true, []uidoc.Block{uidoc.Code{Text: "line one\n"}}},
		{"list", "# A\n\n- one\n- two\n\nmore", true, []uidoc.Block{heading}},
		{"table", "# A\n\n| a |\n| - |\n| 1 |\n| 2", true, []uidoc.Block{heading}},
		{"one line cut short", "# Heading cut sh", true, nil},
		{"whole", "# A\n\npara one\npara go", false, []uidoc.Block{heading, uidoc.Paragraph{Text: uidoc.Inline{{Text: "para one para go"}}}}},
	} {
		got, unknown := markdownBlocks(c.src, c.cut)
		if !reflect.DeepEqual(got, c.want) || len(unknown) != 0 {
			t.Errorf("%s: %q cut %v lays out as %#v (unknown %v), want %#v", c.name, c.src, c.cut, got, unknown, c.want)
		}
	}
}

// A Markdown file past TextBytes says, after its last block, that only
// its head shows, and ends on a whole block; one read whole says nothing
// of the kind.
func TestACutMarkdownFileSaysSo(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	more := shelllocale.T("preview-text-more", i18n.Str("size", ByteSize(TextBytes)))
	para := strings.Repeat("word ", 20)
	long := []byte("# Notes\n\n" + strings.Repeat(para+"\n\n", TextBytes/len(para)) + "LAST")
	showIn(t, h, v, "long.md", long)
	if v.Renderer() != Markdown {
		t.Fatalf("long.md shows as %v", v.Renderer())
	}
	blocks := v.markdown.Document().Blocks()
	if n := len(blocks); n < 2 || !reflect.DeepEqual(blocks[n-1], uidoc.Note{Text: more}) {
		t.Fatalf("a Markdown file cut at %d bytes does not end saying %q", TextBytes, more)
	}
	if last := blocks[len(blocks)-2]; !reflect.DeepEqual(last, uidoc.Paragraph{Text: uidoc.Inline{{Text: strings.TrimSpace(para)}}}) {
		t.Errorf("the cut file's last block is %#v, want a whole paragraph", last)
	}
	showIn(t, h, v, "short.md", []byte("# Notes\n\n"+para+"\n"))
	for _, b := range v.markdown.Document().Blocks() {
		if _, ok := b.(uidoc.Note); ok || v.Renderer() != Markdown {
			t.Errorf("a Markdown file read whole shows as %v, saying %#v", v.Renderer(), b)
		}
	}
}

// cells are the texts of a table's rows' cells, and of its header's.
func cells(t *testing.T, v *View) []string {
	t.Helper()
	if v.table == nil {
		t.Fatalf("%s shows no table", v.Path())
	}
	var out []string
	for _, l := range treetest.All[*widget.Label](v.table) {
		out = append(out, l.Text())
	}
	for i := range v.table.Rows() {
		out = append(out, v.table.Row(i)...)
	}
	if len(out) == 0 {
		t.Fatalf("%s shows no table rows", v.Path())
	}
	return out
}

// A CSV or TSV file shows as a table under its first row, quoted cells
// whole; one whose head is cut drops the row cut short; text that does
// not parse as a table shows as text.
func TestATableShowsItsRows(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	showIn(t, h, v, "people.csv", []byte("name,city\nAda,\"London, UK\"\nAlan,Wilmslow\n"))
	if v.Renderer() != Table {
		t.Fatalf("people.csv shows as %v", v.Renderer())
	}
	got := cells(t, v)
	for _, want := range []string{"name", "city", "Ada", "London, UK", "Alan", "Wilmslow"} {
		if !slices.Contains(got, want) {
			t.Errorf("the table shows %q, missing %q", got, want)
		}
	}
	if b := v.table.Bounds(); b.W != 320 || b.H != 200 {
		t.Errorf("the table is %v, want the text box", b)
	}
	if want := shelllocale.T("preview-table-rows", i18n.Int("count", 2), i18n.Str("shown", "2")); !strings.Contains(v.info.Text(), want) {
		t.Errorf("the table's detail line is %q, want %q", v.info.Text(), want)
	}
	showIn(t, h, v, "people.tsv", []byte("name\tcity\nAda\tLondon, UK\n"))
	if got := cells(t, v); v.Renderer() != Table || !slices.Contains(got, "London, UK") || !slices.Contains(got, "city") {
		t.Errorf("people.tsv shows as %v with %q", v.Renderer(), got)
	}

	long := bytes.Repeat([]byte("1,2\n"), TextBytes/4)
	long = append([]byte("a,b\n"), long...)
	long = append(long, "3,cut short and longer than the rest\n"...)
	showIn(t, h, v, "long.csv", long)
	if v.Renderer() != Table || !v.shown.table.more || len(v.shown.table.rows) != TextBytes/4-1 {
		t.Errorf("a cut table shows %d rows, more %v; want the rows read whole", len(v.shown.table.rows), v.shown.table.more)
	}
	if want := tableRows(v.shown.table); !strings.Contains(v.info.Text(), want) || !strings.Contains(want, "+") {
		t.Errorf("a cut table's detail line is %q, want its rows as a floor", v.info.Text())
	}
	showIn(t, h, v, "quote.csv", []byte("a,b\n\"x,y\n"))
	if v.Renderer() != Text || v.code.Text() != "a,b\n\"x,y\n" {
		t.Errorf("a table that does not parse shows as %v", v.Renderer())
	}
}

// A whole JSON file shows indented; one that does not parse, or is cut,
// shows as written.
func TestJSONShowsFormatted(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	showIn(t, h, v, "data.json", []byte(`{"a":[1,2],"b":{"c":true}}`))
	if want := "{\n  \"a\": [\n    1,\n    2\n  ],\n  \"b\": {\n    \"c\": true\n  }\n}"; v.Renderer() != Text || v.code.Text() != want {
		t.Errorf("data.json shows as %v:\n%s", v.Renderer(), v.code.Text())
	}
	showIn(t, h, v, "bad.json", []byte(`{"a":`))
	if v.code.Text() != `{"a":` {
		t.Errorf("JSON that does not parse shows as %q", v.code.Text())
	}
	cut := append([]byte(`{"a":"`), bytes.Repeat([]byte("x"), TextBytes)...)
	cut = append(cut, `"}`...)
	showIn(t, h, v, "cut.json", cut)
	if text := v.code.Text(); len(text) != TextBytes || strings.Contains(text, "\n") {
		t.Errorf("cut JSON shows %d bytes, want its head as written", len(text))
	}
	showIn(t, h, v, "app.desktop", []byte("[Desktop Entry]\nName=App\n"))
	if v.Renderer() != Text || v.code.Text() != "[Desktop Entry]\nName=App\n" {
		t.Errorf("a .desktop file, text by its type's parent, shows as %v", v.Renderer())
	}
}

// archiveFiles are what the archive fixtures hold.
var archiveFiles = []struct {
	name string
	body string
}{{"readme.txt", "hello world\n"}, {"src/main.go", "package main\n"}}

func zipOf(t *testing.T, n int) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for i := range n {
		f := archiveFiles[i%len(archiveFiles)]
		name := f.name
		if n > len(archiveFiles) {
			name = fmt.Sprintf("%d-%s", i, f.name)
		}
		fw, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: stamp})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func tarOf(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, f := range archiveFiles {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), ModTime: stamp}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// compressed is data written through the compressor open makes.
func compressed[W io.WriteCloser](t *testing.T, data []byte, open func(io.Writer) (W, error)) []byte {
	t.Helper()
	var b bytes.Buffer
	w, err := open(&b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// An archive lists what it holds, each entry's name, size and time, and
// counts its entries in the detail line: a zip, a 7z, a tar, gzip,
// bzip2, xz, LZMA or zstd compressed; past ArchiveEntries it lists that
// many and says there are more. A damaged archive says it cannot be
// shown.
func TestAnArchiveListsItsFiles(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	fixture := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	tarball := tarOf(t)
	for name, data := range map[string][]byte{
		"code.zip": zipOf(t, 2), "code.7z": fixture("listing.7z"), "code.tar": tarball,
		"code.tar.gz":   compressed(t, tarball, func(w io.Writer) (*gzip.Writer, error) { return gzip.NewWriter(w), nil }),
		"code.tar.bz2":  fixture("listing.tar.bz2"),
		"code.tar.xz":   compressed(t, tarball, xz.NewWriter),
		"code.tar.lzma": compressed(t, tarball, lzma.NewWriter),
		"code.tar.zst":  compressed(t, tarball, func(w io.Writer) (*zstd.Encoder, error) { return zstd.NewWriter(w) }),
	} {
		showIn(t, h, v, name, data)
		if v.Renderer() != Archive {
			t.Errorf("%s shows as %v", name, v.Renderer())
			continue
		}
		got := cells(t, v)
		for _, want := range []string{shelllocale.T("preview-archive-name"), "readme.txt", "src/main.go", ByteSize(12), Modified(stamp)} {
			if !slices.Contains(got, want) {
				t.Errorf("%s lists %q, missing %q", name, got, want)
			}
		}
		if info := v.info.Text(); !strings.Contains(info, folderItems(v.shown.folder)) || v.shown.folder.items < 2 {
			t.Errorf("%s's detail line is %q, want its entries counted", name, info)
		}
	}
	showIn(t, h, v, "readme.txt.gz", compressed(t, []byte("a readme"), func(w io.Writer) (*gzip.Writer, error) { return gzip.NewWriter(w), nil }))
	if got := cells(t, v); v.Renderer() != Archive || !slices.Contains(got, "readme.txt") || v.shown.folder.items != 1 {
		t.Errorf("a gzip-compressed file shows as %v listing %q, want its one file", v.Renderer(), got)
	}
	showIn(t, h, v, "many.zip", zipOf(t, ArchiveEntries+1))
	if st := v.shown.folder; v.Renderer() != Archive || st.items != ArchiveEntries || !st.itemsMore || !v.shown.table.more {
		t.Errorf("a zip past the cap lists %+v as %v", st, v.Renderer())
	}
	for name, data := range map[string][]byte{
		"broken.zip": []byte("PK\x03\x04 not really"), "broken.7z": []byte("7z\xbc\xaf\x27\x1c not really, though long enough"),
		"broken.tar.xz": []byte("\xfd7zXZ\x00 not really"), "broken.tar.zst": []byte("\x28\xb5\x2f\xfd not really"),
	} {
		showIn(t, h, v, name, data)
		if v.Renderer() != Failed || v.shown.failure != Undecodable {
			t.Errorf("a damaged %s shows as %v (%v)", name, v.Renderer(), v.shown.failure)
		}
	}
}

// woffOf wraps an OpenType font in WOFF 1, each table compressed.
func woffOf(t *testing.T, sfnt []byte) []byte {
	t.Helper()
	n := int(binary.BigEndian.Uint16(sfnt[4:]))
	var tables bytes.Buffer
	dir := make([]byte, 20*n)
	offset := 44 + 20*n
	for i := range n {
		rec := sfnt[12+16*i:]
		tag, sum, off, length := rec[0:4], rec[4:8], binary.BigEndian.Uint32(rec[8:]), binary.BigEndian.Uint32(rec[12:])
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		if _, err := zw.Write(sfnt[off : off+length]); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		data := z.Bytes()
		if len(data) >= int(length) {
			data = sfnt[off : off+length]
		}
		d := dir[20*i:]
		copy(d, tag)
		binary.BigEndian.PutUint32(d[4:], uint32(offset+tables.Len()))
		binary.BigEndian.PutUint32(d[8:], uint32(len(data)))
		binary.BigEndian.PutUint32(d[12:], length)
		copy(d[16:], sum)
		tables.Write(data)
		for tables.Len()%4 != 0 {
			tables.WriteByte(0)
		}
	}
	head := make([]byte, 44)
	copy(head, "wOFF")
	copy(head[4:], sfnt[0:4])
	binary.BigEndian.PutUint32(head[8:], uint32(offset+tables.Len()))
	binary.BigEndian.PutUint16(head[12:], uint16(n))
	binary.BigEndian.PutUint32(head[16:], uint32(len(sfnt)))
	return slices.Concat(head, dir, tables.Bytes())
}

// fontHarness is a harness whose fonts the test binary, installed as
// lys-docthumb, lays out and draws.
func fontHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.src.Documents = dochelper.Opener(dochelpertest.Installed(t))
	return h
}

// showFont shows the font data as a file called name in v, and has the
// view draw its first page; a font that does not show draws none.
func showFont(t *testing.T, h *harness, v *View, name string, data []byte) {
	t.Helper()
	showIn(t, h, v, name, data)
	if v.Renderer() != Font {
		return
	}
	h.until("the first page of "+name+" drawn", func() bool {
		lay(v.Root())
		return v.PageDrawn(0)
	})
}

// A font shows its specimen as the helper lays it out and draws it, as
// a TTF, a WOFF and a WOFF2: one page, the shell parsing none of it. A
// file called a font that does not begin as one shows its icon without
// the helper reading it, and one that begins as a font and is none its
// icon, saying the font is damaged. Without the helper a font shows
// its icon.
func TestAFontShowsItsSpecimen(t *testing.T) {
	h := fontHarness(t)
	v := h.view(nil)
	packed, err := os.ReadFile(filepath.Join("..", "..", "..", "lib", "woff2", "testdata", "inter.woff2"))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"Inter.ttf": lysinter.Regular, "Inter.woff": woffOf(t, lysinter.Regular), "Inter.woff2": packed} {
		showFont(t, h, v, name, data)
		if v.Renderer() != Font || v.Pages() != 1 || !v.PageDrawn(0) {
			t.Errorf("%s shows as %v of %d pages, drawn %v, want its one specimen page drawn", name, v.Renderer(), v.Pages(), v.PageDrawn(0))
		}
	}
	showFont(t, h, v, "fake.ttf", []byte("not a font at all"))
	if v.Renderer() != Icon || v.Pages() != 0 || v.message.Text() != "" {
		t.Errorf("a fake.ttf that does not begin as a font shows as %v saying %q", v.Renderer(), v.message.Text())
	}
	showFont(t, h, v, "fake.woff2", []byte("wOF2 not a font either, though it starts like one"))
	if want := shelllocale.T("preview-font-damaged"); v.Renderer() != Icon || v.Pages() != 0 || v.message.Text() != want {
		t.Errorf("a fake.woff2 shows as %v saying %q, want its icon saying %q", v.Renderer(), v.message.Text(), want)
	}
	h.src.Documents = nil
	showFont(t, h, v, "Inter.ttf", lysinter.Regular)
	if v.Renderer() != Icon {
		t.Errorf("without the helper a font shows as %v, want its icon", v.Renderer())
	}
}

// renderFont reads a font of lib/render's test fonts.
func renderFont(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "lib", "render", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// A font collection shows a page for every face it holds, and a
// variable font one for each of its named instances, its outline
// naming each style's page; a collection whose face lies past its end,
// or that holds no font, shows its icon saying the font is damaged.
func TestAFontShowsEachOfItsStyles(t *testing.T) {
	h := fontHarness(t)
	v := h.view(nil)
	quicksand := renderFont(t, "Quicksand-VF.ttf")
	ttc, err := fonttest.Collection(lysinter.Regular, renderFont(t, "Cantarell-Regular.ttf"), quicksand)
	if err != nil {
		t.Fatal(err)
	}
	var instances []string
	for _, name := range []string{"Light", "Regular", "Medium", "SemiBold", "Bold"} {
		instances = append(instances, "Quicksand "+name)
	}
	for name, tc := range map[string]struct {
		data []byte
		want []string
	}{
		"Quicksand.ttf": {quicksand, instances},
		"Fonts.ttc":     {ttc, append([]string{"Inter Regular", "Cantarell Regular"}, instances...)},
	} {
		showFont(t, h, v, name, tc.data)
		if v.Renderer() != Font {
			t.Fatalf("%s shows as %v", name, v.Renderer())
		}
		info := v.shown.document.info
		var titles []string
		for i, o := range info.Outline {
			titles = append(titles, o.Title)
			if o.Page != i {
				t.Errorf("%s's style %q leads to page %d, want %d", name, o.Title, o.Page+1, i+1)
			}
		}
		if v.Pages() != len(tc.want) || !slices.Equal(titles, tc.want) {
			t.Errorf("%s shows %d pages of the styles %q, want %q", name, v.Pages(), titles, tc.want)
		}
	}
	damaged := slices.Clone(ttc)
	binary.BigEndian.PutUint32(damaged[12:], uint32(len(ttc)))
	want := shelllocale.T("preview-font-damaged")
	for name, data := range map[string][]byte{"damaged.ttc": damaged, "empty.ttc": []byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x00")} {
		showFont(t, h, v, name, data)
		if v.Renderer() != Icon || v.Pages() != 0 || v.message.Text() != want {
			t.Errorf("%s shows as %v saying %q, want its icon saying %q", name, v.Renderer(), v.message.Text(), want)
		}
	}
}

// manyStyles is a collection of more than docrender.FontStyles styles:
// copies of Quicksand, each of five named instances.
func manyStyles(t *testing.T) []byte {
	t.Helper()
	quicksand := renderFont(t, "Quicksand-VF.ttf")
	copies := make([][]byte, docrender.FontStyles/5+1)
	for i := range copies {
		copies[i] = quicksand
	}
	ttc, err := fonttest.Collection(copies...)
	if err != nil {
		t.Fatal(err)
	}
	return ttc
}

// A font holding more than docrender.FontStyles styles shows the first
// docrender.FontStyles, which Page Down and Page Up scroll through a
// screen at a time, neither moving past its end.
func TestAFontShowsItsFirstStylesAlone(t *testing.T) {
	h := fontHarness(t)
	v := h.view(nil)
	showFont(t, h, v, "Many.ttc", manyStyles(t))
	if v.Renderer() != Font || v.Pages() != docrender.FontStyles {
		t.Fatalf("Many.ttc shows as %v of %d pages, want %d", v.Renderer(), v.Pages(), docrender.FontStyles)
	}
	offset := func() int { return v.pages.scroll.AxisRange(widget.Column).Offset }
	if v.Page(-1) || offset() != 0 {
		t.Errorf("Page Up at the top moved the specimen to %d", offset())
	}
	if !v.Page(1) {
		t.Fatal("Page Down did not move the specimen")
	}
	lay(v.Root())
	r := v.pages.scroll.AxisRange(widget.Column)
	if r.Offset != r.Page-pageOverlapPx {
		t.Errorf("Page Down moved the specimen to %d, want a screen of %d but %d", r.Offset, r.Page, pageOverlapPx)
	}
	if !v.Page(1) || !v.Page(-1) || !v.Page(-1) {
		t.Error("Page Down and Page Up did not move the specimen back")
	}
	lay(v.Root())
	if offset() != 0 {
		t.Errorf("paged back, the specimen lies at %d", offset())
	}
}

// A font whose parser crashes the helper, or hangs it, shows its icon
// saying the font could not be shown, or took too long, while this
// process, which parses none of it, goes on: the next font shows its
// specimen through a helper started again.
func TestAFontThatCrashesOrHangsTheParserShowsItsIcon(t *testing.T) {
	for _, tc := range []struct {
		fault   dochelpertest.Fault
		timeout time.Duration
		say     string
	}{
		{dochelpertest.Crash, dochelper.RequestTimeout, "preview-font-failed"},
		{dochelpertest.Hang, time.Second, "preview-font-timeout"},
	} {
		h := fontHarness(t)
		faulty := dochelper.Starter(dochelpertest.Faulty(t, tc.fault), dochelper.Serving{Memory: dochelper.ReadingMemory, Zone: time.UTC})
		sound := h.src.Documents
		h.src.Documents = func(doc dochelper.Opening) *dochelper.Client {
			return dochelper.NewClient(faulty, doc, tc.timeout, time.Now)
		}
		v := h.view(nil)
		showFont(t, h, v, "Hostile.ttf", lysinter.Regular)
		if want := shelllocale.T(tc.say); v.Renderer() != Icon || v.Pages() != 0 || v.message.Text() != want {
			t.Errorf("a font whose parser meets %s shows as %v saying %q, want its icon saying %q", tc.fault, v.Renderer(), v.message.Text(), want)
		}
		h.src.Documents = sound
		showFont(t, h, v, "Inter.ttf", lysinter.Regular)
		if v.Renderer() != Font || !v.PageDrawn(0) {
			t.Errorf("after a parser meeting %s the next font shows as %v, drawn %v", tc.fault, v.Renderer(), v.PageDrawn(0))
		}
	}
}

// A sound file plays, its cover (here the placeholder) showing.
func TestASoundFilePlays(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "ui", "media", "testdata", "tone.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	showIn(t, h, v, "tone.mp3", data)
	if v.Renderer() != Video || v.Stream() == nil || len(treetest.All[*widget.Video](v.Root())) != 1 {
		t.Errorf("tone.mp3 shows as %v", v.Renderer())
	}
	if slices.Contains(treetest.All[*widget.Label](v.Root()), v.message) {
		t.Errorf("tone.mp3, which names nothing, shows %q under its player", v.message.Text())
	}
	v.Close()
}

// A QuickTime file of uncompressed sound plays.
func TestAQuickTimePCMMOVPlays(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	clip := demuxtest.MOVAudio(demuxtest.Audio{Entry: "sowt", Coding: lpcm.S16LE, Rate: demuxtest.ToneRate, Channels: 1, Samples: demuxtest.Tone()})
	showIn(t, h, v, "tone.mov", clip)
	if v.Renderer() != Video || v.Stream() == nil || !v.Stream().HasAudio() || len(treetest.All[*widget.Video](v.Root())) != 1 {
		t.Errorf("tone.mov shows as %v with a stream of %v", v.Renderer(), v.Stream())
	}
	v.Close()
}

// A QuickTime file of IMA ADPCM sound plays.
func TestAQuickTimeIMA4MOVPlays(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	clip := demuxtest.MOVAudio(demuxtest.Audio{Entry: "ima4", Rate: demuxtest.ToneRate, Channels: 1, Samples: demuxtest.Tone()})
	showIn(t, h, v, "tone.mov", clip)
	if v.Renderer() != Video || v.Stream() == nil || !v.Stream().HasAudio() || len(treetest.All[*widget.Video](v.Root())) != 1 {
		t.Errorf("tone.mov shows as %v with a stream of %v", v.Renderer(), v.Stream())
	}
	v.Close()
}

// A QuickTime video codec lys cannot play says so instead of showing a
// blank, naming the codec in the failure it reports.
func TestAQuickTimeVideoCodecLysCannotPlaySaysWhy(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	for _, codec := range []string{"cvid", "SVQ3"} {
		logged.Reset()
		clip := demuxtest.MOV(demuxtest.Video{Codec: codec, Width: 32, Height: 16, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25})
		showIn(t, h, v, "clip.mov", clip)
		h.until("the failed "+codec, func() bool { return v.Renderer() == Failed })
		if v.Renderer() != Failed || v.message.Text() != message(Unsupported) {
			t.Errorf("%s shows as %v saying %q, want %q", codec, v.Renderer(), v.message.Text(), message(Unsupported))
		}
		if !strings.Contains(logged.String(), codec) {
			t.Errorf("%s failure %q does not name the codec", codec, logged.String())
		}
	}
	v.Close()
}

// A QuickTime sound file in AC-3 or E-AC-3 plays its sound: the stream
// opens Audible with real PCM and logs no silent fallback.
func TestQuickTimeAC3AndEAC3Play(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	for _, codec := range []string{"ac-3", "ec-3"} {
		logged.Reset()
		clip := demuxtest.MOVAudio(demuxtest.Audio{Entry: codec, Rate: 48000, Channels: 2, Packets: demuxtest.TonePackets(codec)})
		showIn(t, h, v, codec+".mov", clip)
		if v.Renderer() != Video || v.Stream() == nil || !v.Stream().HasAudio() {
			t.Errorf("%s shows as %v with stream %v, want playable video with sound", codec, v.Renderer(), v.Stream())
		}
		if strings.Contains(logged.String(), "plays without sound") {
			t.Errorf("%s logged a silent fallback: %q", codec, logged.String())
		}
		v.Close()
	}
}

// soundFile is a file of the media fixtures' tone, coded as coding in
// the container build writes, naming tags.
func soundFile(t *testing.T, build func(demuxtest.Sound) ([]byte, error), coding lpcm.Format, tags demux.Tags) []byte {
	t.Helper()
	data, err := build(demuxtest.Sound{Coding: coding, Rate: demuxtest.ToneRate, Channels: 1, Samples: demuxtest.Tone(), Tags: tags})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// A WAV, AIFF or CAF file plays, its title, artist and album, those it
// names, a line each under its player, and still there once the view
// fits it into another box.
func TestASoundFileShowsWhatItNames(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	for _, c := range []struct {
		name  string
		data  []byte
		lines string
	}{
		{"tone.wav", soundFile(t, demuxtest.WAV, lpcm.S16LE, demux.Tags{Title: "Tone", Artist: "Generator", Album: "Fixtures"}), "Tone\nGenerator\nFixtures"},
		{"tone.aiff", soundFile(t, demuxtest.AIFF, lpcm.S24BE, demux.Tags{Title: "Tone", Artist: "Generator"}), "Tone\nGenerator"},
		{"tone.caf", soundFile(t, demuxtest.CAF, lpcm.F32LE, demux.Tags{Album: "Fixtures"}), "Fixtures"},
	} {
		showIn(t, h, v, c.name, c.data)
		if v.Renderer() != Video || v.Stream() == nil || len(treetest.All[*widget.Video](v.Root())) != 1 {
			t.Fatalf("%s shows as %v", c.name, v.Renderer())
		}
		shown := func() bool { return slices.Contains(treetest.All[*widget.Label](v.Root()), v.message) }
		if !shown() || v.message.Text() != c.lines {
			t.Errorf("%s shows %q under its player (shown %v), want %q", c.name, v.message.Text(), shown(), c.lines)
		}
		v.Fit(image.Pt(200, 150), image.Pt(300, 200))
		lay(v.Root())
		if !shown() {
			t.Errorf("%s fitted into another box lost its tags", c.name)
		}
	}
	v.Close()
}

// A sound file in a container lys reads that is damaged, or whose codec
// it does not decode, shows its icon saying it cannot be read.
func TestADamagedSoundFileShowsItsIcon(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	wav := soundFile(t, demuxtest.WAV, lpcm.S16LE, demux.Tags{})
	ima4 := soundFile(t, demuxtest.CAF, lpcm.S16BE, demux.Tags{})
	copy(ima4[bytes.Index(ima4, []byte("lpcm")):], "ima4")
	for name, data := range map[string][]byte{"cut.wav": wav[:len(wav)/2], "ima4.caf": ima4} {
		showIn(t, h, v, name, data)
		if want := shelllocale.T("preview-failed-undecodable"); v.Renderer() != Failed || v.shown.failure != Undecodable || v.message.Text() != want {
			t.Errorf("%s shows as %v (%v) saying %q, want its icon saying %q", name, v.Renderer(), v.shown.failure, v.message.Text(), want)
		}
	}
}

func TestALiveDatabaseIsNotReadAsText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	if err := os.WriteFile(path, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	release := livedb.Hold(path)
	defer release()
	if _, err := readHead(path, TextBytes); !errors.Is(err, livedb.ErrLive) {
		t.Errorf("reading a live database: %v, want it refused", err)
	}
	release()
	if head, err := readHead(path, TextBytes); err != nil || string(head) != "text" {
		t.Errorf("read %q, %v once the database closed", head, err)
	}
}

func TestAnSVGDrawingsSizeIsItsViewBoxElseItsSides(t *testing.T) {
	for attrs, want := range map[string]image.Point{
		`viewBox="0 0 24 12"`:                            image.Pt(24, 12),
		`viewBox="0,0,24,12" width="100" height="100"`:   image.Pt(24, 12),
		"viewBox=\"0\t0\n23.2 12\"":                      image.Pt(24, 12),
		`width="48px" height="32"`:                       image.Pt(48, 32),
		`width="48" height="32" viewBox="0 0 wide tall"`: image.Pt(48, 32),
		`viewBox="0 0 0 0" width="48" height="32"`:       image.Pt(48, 32),
	} {
		if w, h, err := svgSize([]byte("<svg " + attrs + "/>")); err != nil || image.Pt(w, h) != want {
			t.Errorf("%s is %dx%d, %v; want %v", attrs, w, h, err, want)
		}
	}
	for attrs, cause := range map[string]string{
		"": `width ""`, `width="100%" height="10"`: "100%", `viewBox="0 0 wide tall"`: "wide", `width="-4" height="4"`: "-4", `width="NaN" height="4"`: "NaN",
	} {
		if w, h, err := svgSize([]byte("<svg " + attrs + "/>")); err == nil || !strings.Contains(err.Error(), cause) {
			t.Errorf("%q is %dx%d, %v; want an error naming %s", attrs, w, h, err, cause)
		}
	}
}

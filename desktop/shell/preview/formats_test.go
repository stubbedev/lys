package preview

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	lysinter "github.com/stubbedev/lys/lib/inter"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/render/fonttest"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/ulikunitz/xz"
	"github.com/ulikunitz/xz/lzma"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
)

// The richer types show as their own renderers, and only those types:
// every archive lib/archive reads, a single compressed file among them,
// lists; an EPUB, though a zip, is a document and no archive, and so is
// a word processor's document classed under a zip.
func TestTheRicherTypesHaveTheirRenderers(t *testing.T) {
	db := testDB(t)
	for mimeType, want := range map[string]Renderer{
		"image/svg+xml": Image, "image/heif": Image, "image/jxl": Image, "image/avif": Image, "text/markdown": Markdown, "text/csv": Table, "text/tab-separated-values": Table,
		"application/zip": Archive, "application/x-tar": Archive, "application/x-compressed-tar": Archive,
		"application/x-bzip2-compressed-tar": Archive, "application/x-xz-compressed-tar": Archive, "application/x-lzma-compressed-tar": Archive,
		"application/x-zstd-compressed-tar": Archive, "application/x-7z-compressed": Archive, "font/ttf": Font, "font/woff": Font, "font/woff2": Font, "font/collection": Font,
		"application/json": Text, "application/x-desktop": Text,
		"application/x-xz": Archive, "application/gzip": Archive, "application/vnd.rar": Archive, "application/x-cpio": Archive,
		"application/epub+zip": Thumbnail, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": Thumbnail,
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
	more := i18n.T("preview-text-more", i18n.Str("size", ByteSize(TextBytes)))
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
	if want := i18n.T("preview-table-rows", i18n.Int("count", 2), i18n.Str("shown", "2")); !strings.Contains(v.info.Text(), want) {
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
		for _, want := range []string{i18n.T("preview-archive-name"), "readme.txt", "src/main.go", ByteSize(12), Modified(stamp)} {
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

// A font shows its specimen, set in the font itself (Inter, where the
// view's text is in Go) under its family's name, as a TTF, a WOFF and a
// WOFF2; a file that is no font shows its icon.
func TestAFontShowsItsSpecimen(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	inter, err := render.LoadFont(lysinter.Regular)
	if err != nil {
		t.Fatal(err)
	}
	width := func(face render.Font, text string, px float64) int {
		return widget.NewLabel(face, px, text, 0).Measure(widget.Row, widget.Unknown).Nat
	}
	packed, err := os.ReadFile(filepath.Join("..", "..", "..", "lib", "woff2", "testdata", "inter.woff2"))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"Inter.ttf": lysinter.Regular, "Inter.woff": woffOf(t, lysinter.Regular), "Inter.woff2": packed} {
		showIn(t, h, v, name, data)
		if v.Renderer() != Font {
			t.Errorf("%s shows as %v", name, v.Renderer())
			continue
		}
		if got := len(v.specimen.Document().Blocks()); got != 1+len(specimenSizes)+len(specimenLines) {
			t.Fatalf("%s's specimen has %d lines", name, got)
		}
		labels := pagedLabels(t, v)
		sample := i18n.T("preview-font-sample")
		if len(labels["Inter"]) != 1 || len(labels[sample]) != len(specimenSizes) {
			t.Fatalf("%s's specimen shows %q as %d lines and its name as %d", name, sample, len(labels[sample]), len(labels["Inter"]))
		}
		line := specimenLines[1]
		if len(labels[line]) != 1 {
			t.Fatalf("%s shows %q as %d lines", name, line, len(labels[line]))
		}
		got := labels[line][0].Measure(widget.Row, widget.Unknown).Nat
		if got != width(inter, line, specimenLinePx) || got == width(treetest.Font(t), line, specimenLinePx) {
			t.Errorf("%s sets %q %d wide, want Inter's %d", name, line, got, width(inter, line, specimenLinePx))
		}
		large, small := labels[sample][0].Bounds().H, labels[sample][len(specimenSizes)-1].Bounds().H
		if large <= small {
			t.Errorf("%s's sample line is %d tall at its largest and %d at its smallest", name, large, small)
		}
	}
	for name, data := range map[string]string{"fake.ttf": "not a font at all", "fake.woff2": "wOF2 not a font either, though it starts like one"} {
		showIn(t, h, v, name, []byte(data))
		if v.Renderer() != Icon || v.specimen.Document() != nil {
			t.Errorf("a %s that is no font shows as %v", name, v.Renderer())
		}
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

// specimenStyle is one style a specimen shows: its heading, and the
// family and axis settings of the face its sample line is set in.
type specimenStyle struct {
	heading, family string
	variations      []render.Variation
}

// specimenStyles is the styles v's specimen shows, its closing line
// when it says some are left out, and the headings the view lays out
// paged through to its end.
func specimenStyles(t *testing.T, v *View) ([]specimenStyle, string, map[string][]*widget.RichLabel) {
	t.Helper()
	var styles []specimenStyle
	closing := ""
	blocks := v.specimen.Document().Blocks()
	sample := i18n.T("preview-font-sample")
	for i, b := range blocks {
		s, ok := b.(uidoc.Sample)
		if !ok || !s.Dim {
			continue
		}
		if i+1 == len(blocks) {
			closing = s.Text.Text()
			continue
		}
		next, ok := blocks[i+1].(uidoc.Sample)
		face, isFace := next.Face.(*render.Typeface)
		if !ok || !isFace || next.Text.Text() != sample || next.Px != specimenStylePx {
			t.Fatalf("the style %q is not followed by its sample line at %vpx", s.Text.Text(), specimenStylePx)
		}
		styles = append(styles, specimenStyle{s.Text.Text(), face.Family(), face.Variations()})
	}
	return styles, closing, pagedLabels(t, v)
}

func sameStyles(a, b []specimenStyle) bool {
	return slices.EqualFunc(a, b, func(x, y specimenStyle) bool {
		return x.heading == y.heading && x.family == y.family && slices.Equal(x.variations, y.variations)
	})
}

// A font collection shows every face it holds, each under its family
// and style and set in itself, and a variable font each of its named
// instances, set at its coordinates; a collection whose face lies past
// its end, or that holds no font, shows its icon.
func TestAFontShowsEachOfItsStyles(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	quicksand := renderFont(t, "Quicksand-VF.ttf")
	ttc, err := fonttest.Collection(lysinter.Regular, renderFont(t, "Cantarell-Regular.ttf"), quicksand)
	if err != nil {
		t.Fatal(err)
	}
	var instances []specimenStyle
	for i, name := range []string{"Light", "Regular", "Medium", "SemiBold", "Bold"} {
		instances = append(instances, specimenStyle{"Quicksand " + name, "Quicksand", []render.Variation{{Tag: "wght", Value: float32(300 + 100*i)}}})
	}
	for name, tc := range map[string]struct {
		data []byte
		want []specimenStyle
	}{
		"Quicksand.ttf": {quicksand, instances},
		"Fonts.ttc":     {ttc, append([]specimenStyle{{"Inter Regular", "Inter", nil}, {"Cantarell Regular", "Cantarell", nil}}, instances...)},
	} {
		showIn(t, h, v, name, tc.data)
		if v.Renderer() != Font {
			t.Fatalf("%s shows as %v", name, v.Renderer())
		}
		got, closing, labels := specimenStyles(t, v)
		if !sameStyles(got, tc.want) || closing != "" {
			t.Errorf("%s shows the styles %+v, closing %q; want %+v", name, got, closing, tc.want)
		}
		if n := len(v.specimen.Document().Blocks()); n != len(tc.want)*(2+len(specimenLines)) {
			t.Errorf("%s's specimen has %d lines for %d styles", name, n, len(tc.want))
		}
		for _, s := range tc.want {
			if len(labels[s.heading]) != 1 {
				t.Errorf("%s shows the heading %q %d times paged through", name, s.heading, len(labels[s.heading]))
			}
		}
	}
	damaged := slices.Clone(ttc)
	binary.BigEndian.PutUint32(damaged[12:], uint32(len(ttc)))
	for name, data := range map[string][]byte{"damaged.ttc": damaged, "empty.ttc": []byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x00")} {
		showIn(t, h, v, name, data)
		if v.Renderer() != Icon || v.specimen.Document() != nil {
			t.Errorf("%s shows as %v", name, v.Renderer())
		}
	}
}

// manyStyles is a collection of more than FontStyles styles: copies of
// Quicksand, each of five named instances.
func manyStyles(t *testing.T) []byte {
	t.Helper()
	quicksand := renderFont(t, "Quicksand-VF.ttf")
	copies := make([][]byte, FontStyles/5+1)
	for i := range copies {
		copies[i] = quicksand
	}
	ttc, err := fonttest.Collection(copies...)
	if err != nil {
		t.Fatal(err)
	}
	return ttc
}

// A font holding more than FontStyles styles shows the first
// FontStyles and says the rest are left out.
func TestAFontShowsItsFirstStylesAlone(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	showIn(t, h, v, "Many.ttc", manyStyles(t))
	if v.Renderer() != Font {
		t.Fatalf("Many.ttc shows as %v", v.Renderer())
	}
	got, closing, _ := specimenStyles(t, v)
	want := i18n.T("preview-font-styles-more", i18n.Str("shown", i18n.Shell().Integer(FontStyles)))
	if len(got) != FontStyles || closing != want {
		t.Errorf("Many.ttc shows %d styles closing %q; want %d closing %q", len(got), closing, FontStyles, want)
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
	v.Close()
}

// pagedLabels are the specimen's lines the view shows, paged to its end:
// every label it showed of a line the specimen holds, by the line's text.
func pagedLabels(t *testing.T, v *View) map[string][]*widget.RichLabel {
	t.Helper()
	specimen := map[string]bool{}
	for _, b := range v.specimen.Document().Blocks() {
		if s, ok := b.(uidoc.Sample); ok {
			specimen[s.Text.Text()] = true
		}
	}
	out := map[string][]*widget.RichLabel{}
	collect := func() {
		for _, l := range treetest.All[*widget.RichLabel](v.specimen.Widget()) {
			shown := false
			for _, had := range out[l.Text()] {
				shown = shown || had == l
			}
			if specimen[l.Text()] && !shown {
				out[l.Text()] = append(out[l.Text()], l)
			}
		}
	}
	collect()
	for range 20 {
		if !v.specimen.PageDown() {
			break
		}
		lay(v.Root())
		collect()
	}
	return out
}

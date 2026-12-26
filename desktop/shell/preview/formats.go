package preview

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/lib/archive"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/render"
)

// What the richer renderers read: an SVG drawing of at most
// icons.FileLimit bytes, a table's first tableColumns columns, and an
// archive's first ArchiveEntries entries within its first ArchiveBytes
// bytes.
const (
	ArchiveEntries = 10_000
	ArchiveBytes   = 1 << 30
	tableColumns   = 64
)

// table is rows of cells under a header, a CSV file's or an archive's
// listing, and whether more rows were left out (more).
type table struct {
	header []string
	rows   [][]string
	more   bool
}

// isArchive reports whether a file of mimeType lists as an archive: its
// canonical type names a kind of archive lib/archive reads, and it is
// no document the document helper reads (an EPUB), which shows its
// pages or its thumbnail instead.
func isArchive(db *mime.Database, mimeType string) bool {
	_, ok := archive.KindOfType(db.Lineage(mimeType)[0])
	return ok && !isDocument(db, mimeType)
}

// loadSVG draws the SVG drawing at path at its aspect ratio to fill the
// request's box, however small the drawing says it is, within the
// pictures' budget; false when it is not a drawing lys draws, for the
// caller to show its source.
func loadSVG(ctx context.Context, p *Pictures, req Request, info Info) (Content, bool) {
	if info.Size > icons.FileLimit {
		return Content{}, false
	}
	data, err := os.ReadFile(req.Path)
	if err != nil {
		return failed(info, Unreadable, fmt.Errorf("preview: reading %s: %w", req.Path, err)), true
	}
	w, h, err := svgSize(data)
	if err != nil {
		return Content{}, false
	}
	scale := min(float64(req.Fit.X)/float64(w), float64(req.Fit.Y)/float64(h))
	box := image.Pt(max(1, int(math.Round(float64(w)*scale))), max(1, int(math.Round(float64(h)*scale))))
	c := p.hold(ctx, decoding{info: info, name: req.Path, need: int64(box.X) * int64(box.Y) * 4, orient: func() exif.Orientation { return exif.TopLeft }, decode: func() (imagedecode.Decoded, error) {
		drawn, err := icons.DecodeImage(data, req.Path, box.X, box.Y, render.StrokeRegular)
		if err != nil {
			return imagedecode.Decoded{}, err
		}
		return imagedecode.Decoded{Image: drawn.Image()}, nil
	}})
	if c.renderer == Failed && c.failure == Undecodable {
		return Content{}, false
	}
	c.picture.size = image.Pt(w, h)
	return c, true
}

// svgSize is the size an SVG drawing says it is, in its own units
// rounded up: its viewBox's, else its width and height in pixels.
func svgSize(data []byte) (w, h int, err error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	for {
		tok, err := d.Token()
		if err != nil {
			return 0, 0, fmt.Errorf("preview: an SVG drawing without its svg element: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if start.Name.Local != "svg" {
			return 0, 0, fmt.Errorf("preview: an SVG drawing starting with %q", start.Name.Local)
		}
		var viewBox, width, height string
		for _, a := range start.Attr {
			switch a.Name.Local {
			case "viewBox":
				viewBox = a.Value
			case "width":
				width = a.Value
			case "height":
				height = a.Value
			}
		}
		box := strings.FieldsFunc(viewBox, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
		if len(box) == 4 {
			if w, h, err := svgSides(box[2], box[3]); err == nil {
				return w, h, nil
			}
		}
		if w, h, err = svgSides(width, height); err != nil {
			return 0, 0, fmt.Errorf("preview: an SVG drawing of viewBox %q, width %q and height %q: %w", viewBox, width, height, err)
		}
		return w, h, nil
	}
}

func svgSides(width, height string) (w, h int, err error) {
	if w, err = svgSide(width); err != nil {
		return 0, 0, err
	}
	if h, err = svgSide(height); err != nil {
		return 0, 0, err
	}
	return w, h, nil
}

func svgSide(length string) (int, error) {
	v, err := strconv.ParseFloat(strings.TrimSuffix(length, "px"), 64)
	if err != nil {
		return 0, err
	}
	if !(v > 0 && v <= math.MaxInt32) {
		return 0, fmt.Errorf("a side of %v", v)
	}
	return int(math.Ceil(v)), nil
}

// readText reads the first TextBytes of path as text: false when they
// do not read as text, and whether the file goes on past them.
func readText(path string, info Info) (text string, cut, ok bool, err error) {
	head, err := readHead(path, TextBytes)
	if err != nil {
		return "", false, false, err
	}
	cut = int64(len(head)) < info.Size
	text, ok = textOf(head, cut)
	return text, cut, ok, nil
}

// loadMarkdown lays out the Markdown at path as far as its first
// TextBytes, its pictures decoded from the folder it is in, false when
// they do not read as text.
func loadMarkdown(ctx context.Context, src Sources, path string, info Info) (Content, bool) {
	text, cut, ok, err := readText(path, info)
	switch {
	case err != nil:
		return failed(info, Unreadable, err), true
	case !ok:
		return Content{}, false
	}
	var pictures *markdownPictures
	if src.Pictures != nil {
		pictures = &markdownPictures{ctx: ctx, dir: filepath.Dir(path), pics: src.Pictures}
	}
	return Content{info: info, renderer: Markdown, markdown: markdownHead(text, cut, cutNote(cut), pictures)}, true
}

// loadTable reads the CSV or TSV table at path, its first row the
// header, as far as its first TextBytes, a row they cut short left out;
// false when they do not read as a table (a stray quote, say), for the
// caller to show them as text.
func loadTable(db *mime.Database, path string, info Info) (Content, bool) {
	text, cut, ok, err := readText(path, info)
	switch {
	case err != nil:
		return failed(info, Unreadable, err), true
	case !ok:
		return Content{}, false
	}
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	if db.IsA(info.Type, tsvType) {
		r.Comma = '\t'
	}
	var t table
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if !cut || len(t.rows) == 0 {
				return Content{}, false
			}
			t.more = true
			break
		}
		rec = rec[:min(len(rec), tableColumns)]
		if t.header == nil {
			t.header = rec
			continue
		}
		t.rows = append(t.rows, rec)
	}
	if t.header == nil {
		return Content{}, false
	}
	if cut && !t.more {
		t.more = true
		if len(t.rows) > 0 && !strings.HasSuffix(text, "\n") {
			t.rows = t.rows[:len(t.rows)-1]
		}
	}
	return Content{info: info, renderer: Table, table: t}, true
}

// formatJSON is text indented as JSON, when it is a whole JSON value.
func formatJSON(text string) (string, bool) {
	var b bytes.Buffer
	if err := json.Indent(&b, []byte(text), "", "  "); err != nil {
		return "", false
	}
	return b.String(), true
}

// loadArchive lists the archive at path: its first ArchiveEntries
// entries, each its name, size and modification time, within its first
// ArchiveBytes bytes, giving up once ctx is done. An archive that does
// not read is Undecodable.
func loadArchive(ctx context.Context, path string, info Info) Content {
	entries, more, err := archiveEntries(ctx, path)
	if err != nil {
		if ctx.Err() != nil {
			return failed(info, Unreadable, ctx.Err())
		}
		return failed(info, Undecodable, fmt.Errorf("preview: listing %s: %w", path, err))
	}
	t := table{header: []string{shelllocale.T("preview-archive-name"), shelllocale.T("preview-archive-size"), shelllocale.T("preview-archive-modified")}, more: more}
	st := folderStats{items: len(entries), itemsMore: more, bytesMore: more}
	t.rows = make([][]string, len(entries))
	for i, e := range entries {
		size := ""
		if e.Kind == archive.File {
			size = ByteSize(e.Size)
			st.bytes += e.Size
		}
		t.rows[i] = []string{e.Name, size, Modified(e.Modified)}
	}
	return Content{info: info, renderer: Archive, table: t, folder: st}
}

// archiveEntries are the first ArchiveEntries entries of the archive at
// path within its first ArchiveBytes bytes, and whether it holds more.
func archiveEntries(ctx context.Context, path string) (entries []archive.Entry, more bool, err error) {
	a, err := archive.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer func() {
		if cerr := a.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("preview: closing %s: %w", path, cerr)
		}
	}()
	err = a.Walk(ctx, func(e archive.Entry, _ io.Reader) error {
		if len(entries) == ArchiveEntries || a.Read() > ArchiveBytes {
			more = true
			return fs.SkipAll
		}
		entries = append(entries, e)
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return entries, more, ctx.Err()
}

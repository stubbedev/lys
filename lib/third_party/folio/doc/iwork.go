package doc

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // the previews iWork documents carry
	_ "image/png"  // and those of other versions
	"io"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/lib/iwa"
	"github.com/stubbedev/lys/lib/third_party/folio/html"
	"github.com/stubbedev/lys/lib/third_party/folio/pdf"
	"github.com/stubbedev/lys/lib/third_party/folio/svg"
)

// The parts of an iWork document (Pages, Numbers, Keynote) folio reads:
// its document's archive, which it checks is whole, and the previews it
// shows, the full one older versions carry, then the picture of the first
// page every version carries.
const (
	iworkDocument   = "Index/Document.iwa"
	iworkIndex      = "Index.zip"
	iworkPreviewPDF = "QuickLook/Preview.pdf"
	iworkPreviewJPG = "preview.jpg"
	iworkThumbnail  = "QuickLook/Thumbnail.jpg"
)

// iworkMaxPart bounds a part of an iWork document read.
const iworkMaxPart = 1 << 28

// iworkParts are the parts of an iWork document, in its zip or its
// package directory: their names, whether it holds one, and its bytes.
type iworkParts struct {
	names func() []string
	has   func(name string) bool
	read  func(name string) ([]byte, error)
}

// iworkMaxNames bounds the parts of a package directory listed.
const iworkMaxNames = 1 << 14

// isIWork reports parts that are an iWork document's: its document's
// archive, its archives' zip, or a preview where an iWork document keeps
// one.
func (p iworkParts) isIWork() bool {
	return p.has(iworkDocument) || p.has(iworkIndex) || p.has(iworkPreviewPDF) || p.has(iworkPreviewJPG) && p.has("Metadata/Properties.plist")
}

// zipParts are the parts of a zip.
func zipParts(z *zip.Reader) iworkParts {
	files := map[string]*zip.File{}
	for _, f := range z.File {
		if _, dup := files[f.Name]; !dup {
			files[f.Name] = f
		}
	}
	return iworkParts{
		names: func() []string { return slices.Sorted(maps.Keys(files)) },
		has:   func(name string) bool { return files[name] != nil },
		read: func(name string) ([]byte, error) {
			f := files[name]
			if f == nil {
				return nil, fmt.Errorf("%w: no %s", ErrUnsupported, name)
			}
			if f.UncompressedSize64 > iworkMaxPart {
				return nil, fmt.Errorf("%w: %s of %d bytes, over %d", ErrUnsupported, name, f.UncompressedSize64, iworkMaxPart)
			}
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("opening %s: %w", name, err)
			}
			defer rc.Close()
			return io.ReadAll(io.LimitReader(rc, iworkMaxPart))
		},
	}
}

// rootParts are the parts of a package directory, read through root.
func rootParts(root *os.Root) iworkParts {
	return iworkParts{
		names: func() []string {
			var out []string
			_ = fs.WalkDir(root.FS(), ".", func(p string, e fs.DirEntry, err error) error {
				switch {
				case err != nil:
					return nil
				case len(out) >= iworkMaxNames:
					return fs.SkipAll
				case e.Type().IsRegular():
					out = append(out, p)
				}
				return nil
			})
			return out
		},
		has: func(name string) bool {
			fi, err := root.Stat(name)
			return err == nil && fi.Mode().IsRegular()
		},
		read: func(name string) ([]byte, error) {
			f, err := root.Open(name)
			if err != nil {
				return nil, err
			}
			defer f.Close()
			fi, err := f.Stat()
			if err != nil {
				return nil, err
			}
			if !fi.Mode().IsRegular() || fi.Size() > iworkMaxPart {
				return nil, fmt.Errorf("%w: %s is no file of at most %d bytes", ErrUnsupported, name, iworkMaxPart)
			}
			return io.ReadAll(io.LimitReader(f, iworkMaxPart))
		},
	}
}

// openIWork opens an iWork document: its content, as lib/iwa reads its
// archives (Pages text, Numbers tables, Keynote slides) and html lays
// it out; else, for a document of a kind or form iwa does not read or
// one that shows nothing, the preview it carries: the full Preview.pdf
// older versions keep, else the picture of its first page. A document
// of neither is unsupported, and one whose archive does not read
// damaged.
func openIWork(p iworkParts) (Document, error) {
	if p.has(iworkDocument) || p.has(iworkIndex) {
		store, err := iwa.Open(iwa.Parts{Names: p.names(), Read: p.read})
		if err == nil {
			var d *iwa.Document
			if d, err = iwa.Read(store); err == nil {
				book, err := html.NewIWork(d)
				if err == nil {
					return bookDoc{book, nil}, nil
				}
				if !errors.Is(err, html.ErrInvalid) {
					return nil, err
				}
			}
		}
		if err != nil && !errors.Is(err, iwa.ErrUnsupported) {
			return nil, fmt.Errorf("reading the iWork document: %w", err)
		}
	}
	if p.has(iworkPreviewPDF) {
		b, err := p.read(iworkPreviewPDF)
		if err != nil {
			return nil, err
		}
		d, err := pdf.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", iworkPreviewPDF, err)
		}
		return pdfDoc{d, nil}, nil
	}
	for _, name := range []string{iworkPreviewJPG, iworkThumbnail} {
		if !p.has(name) {
			continue
		}
		b, err := p.read(name)
		if err != nil {
			return nil, err
		}
		return pictureDoc(b, name)
	}
	return nil, fmt.Errorf("%w: an iWork document carrying no preview", ErrUnsupported)
}

// pictureDoc is a picture as a drawing of its size, one page.
func pictureDoc(b []byte, name string) (Document, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", name, errors.Join(ErrUnsupported, err))
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, fmt.Errorf("%w: %s of no size", ErrUnsupported, name)
	}
	w, h := strconv.Itoa(cfg.Width), strconv.Itoa(cfg.Height)
	drawing := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="` + w + `" height="` + h + `" viewBox="0 0 ` + w + " " + h +
		`"><image width="` + w + `" height="` + h + `" xlink:href="data:image/` + format + ";base64," + base64.StdEncoding.EncodeToString(b) + `"/></svg>`
	d, err := svg.Load([]byte(drawing))
	if err != nil {
		return nil, fmt.Errorf("drawing %s: %w", name, err)
	}
	return svgDoc{d, nil}, nil
}

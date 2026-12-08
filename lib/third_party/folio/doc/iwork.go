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
	"os"
	"strconv"

	"github.com/stubbedev/lys/lib/iwa"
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

// iworkMaxPart bounds a part of an iWork document read, and
// iworkMaxArchive the document's archive decompressed.
const (
	iworkMaxPart    = 1 << 28
	iworkMaxArchive = 1 << 28
)

// iworkParts are the parts of an iWork document, in its zip or its
// package directory: whether it holds one, and its bytes.
type iworkParts struct {
	has  func(name string) bool
	read func(name string) ([]byte, error)
}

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
		has: func(name string) bool { return files[name] != nil },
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

// openIWork opens an iWork document as the preview it carries, its
// document's archive checked whole first: the full Preview.pdf older
// versions keep, else the picture of its first page; a document of
// neither is unsupported, and one whose archive does not read damaged.
func openIWork(p iworkParts) (Document, error) {
	if p.has(iworkDocument) {
		b, err := p.read(iworkDocument)
		if err != nil {
			return nil, err
		}
		data, err := iwa.Decompress(b, iworkMaxArchive)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", iworkDocument, err)
		}
		if _, err := iwa.Objects(data); err != nil {
			return nil, fmt.Errorf("reading %s: %w", iworkDocument, err)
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

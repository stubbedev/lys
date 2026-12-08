// Package doc opens a document without the caller knowing what it is.
//
//	d, err := doc.Open("file", html.Plain)
//	defer d.Close()
//
//	for i := range d.NumPages() {
//		p, err := d.Page(i)
//		img, err := p.ImageDPI(150)
//	}
//
// It sniffs the contents and hands back the pdf, svg or html document behind
// one interface. What the three do not share - a PDF's optional content, a
// book's spine, a drawing's viewBox - is reached by type asserting Underlying.
//
// A caller who knows the format should import that package
// instead: this one pulls all three in.
package doc

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/lib/metafile"
	"github.com/stubbedev/lys/lib/third_party/folio/gfx"
	"github.com/stubbedev/lys/lib/third_party/folio/html"
	"github.com/stubbedev/lys/lib/third_party/folio/pdf"
	"github.com/stubbedev/lys/lib/third_party/folio/raster"
	"github.com/stubbedev/lys/lib/third_party/folio/svg"
)

// ErrUnsupported is a file none of the three packages reads.
var ErrUnsupported = errors.New("doc: unsupported document")

// ErrNoAttachment is a path that names no file a document carries.
var ErrNoAttachment = errors.New("doc: no such attachment")

// Kind is what a file turned out to be.
type Kind int

// The kinds a file may open as, and KindUnknown for one that is none of them.
const (
	KindUnknown Kind = iota
	KindPDF
	KindSVG
	KindBook
)

func (k Kind) String() string {
	switch k {
	case KindPDF:
		return "PDF"
	case KindSVG:
		return "SVG"
	case KindBook:
		return "book"
	}
	return "unknown"
}

// Metadata is what all three formats say about themselves. The rest is
// on the document Underlying returns.
type Metadata struct {
	Title    string
	Author   string
	Created  time.Time
	Modified time.Time
}

// Link is where a link on a page leads, as much as the three formats share.
type Link struct {
	// Rect is the area the link covers, in the page's own space.
	Rect raster.Rect
	// URI is where a link out of the document points, and "" for one inside it.
	URI string
	// Page is the page a link inside the document leads to, counting from
	// zero, and -1 for one out of it, to an attachment, or one that leads
	// nowhere.
	Page int
	// Attachment is the path of the file the document carries a link
	// leads to (Document.Attachment), and "" for any other link.
	Attachment string
}

// Outline is one entry of a document's table of contents.
type Outline struct {
	Title string
	// Page is the page the entry leads to, counting from zero, and -1 for an
	// entry that leads out of the document or nowhere.
	Page int
	// URI is where an entry leading out of the document points.
	URI string
	// Children are the entries nested under this one.
	Children []Outline
}

// Document is an open document of any of the three kinds.
type Document interface {
	// Kind is what the file turned out to be.
	Kind() Kind
	// Underlying is the *pdf.Document, *html.Document or *svg.Document.
	Underlying() any
	// NumPages is how many pages the document has. A book is laid out at its
	// default size the first time it is asked.
	NumPages() int
	// Page returns one page, counting from zero.
	Page(i int) (Page, error)
	// Metadata is the title and author the document gives.
	Metadata() Metadata
	// Outline is the table of contents as the tree it is. A book that carries
	// none gets one built from its headings, and a drawing has none.
	Outline() []Outline
	// Attachment is the file the document carries at path, which a link
	// to it names (Link.Attachment); ErrNoAttachment for a path that names
	// none.
	Attachment(path string) ([]byte, error)
	// Close releases the document. It must not be called while a page renders.
	Close() error
}

// Page is one page of a document.
type Page interface {
	// Bounds is the page in its own space, which ImageDPI renders one to one
	// at 72 for a PDF or a book and at 96 for a drawing.
	Bounds() raster.Rect
	// Image renders the page at its natural resolution, and NaturalDPI is that resolution.
	Image() (*image.RGBA, error)
	NaturalDPI() float64
	// ImageDPI renders it at the resolution asked for.
	ImageDPI(dpi float64) (*image.RGBA, error)
	// ImageBands renders it rows at a time, each band valid until fn returns
	// and placed by its Rect; a dpi of zero or less is that of Image.
	ImageBands(dpi float64, rows int, fn func(*image.RGBA) error) error
	// Text is what the page says.
	Text() (string, error)
	// StructuredText is the same with the box every character covers.
	StructuredText() (*gfx.TextPage, error)
	// Links is where the page leads.
	Links() []Link
	// SVG is the page as a drawing.
	SVG() (string, error)
	// HTML is the page as markup, laid out where it was drawn.
	HTML() (string, error)
	// Run draws the page through a device.
	Run(dev gfx.Device, ctm raster.Matrix) error
}

// PictureDecoder reads one of the raster formats a document carries a picture in.
type PictureDecoder = gfx.PictureDecoder

// RegisterPictureDecoder installs a decoder for a picture format, for every
// kind of document: a picture in a book, a drawing, and a JPEG in a PDF.
//
// The decoder must hand back the image's own color model. A JPEG forced to
// RGBA reaches a PDF that names DeviceCMYK or DeviceGray with the wrong
// number of components.
//
//	doc.RegisterPictureDecoder("jpeg", "\xff\xd8", func(b []byte) (image.Image, error) {
//		return jpegn.Decode(bytes.NewReader(b), nil)
//	})
func RegisterPictureDecoder(name, magic string, dec PictureDecoder) {
	gfx.RegisterPictureDecoder(name, magic, dec)
}

// Open reads the named file, deciding from its contents what it is; a
// directory is read as an iWork document's package or an RTFD bundle,
// and a loose HTML file reads the parts it names beside it, from its
// directory alone. What it composes rather than reads, such as a
// message's header labels and date, is as o says.
func Open(name string, o html.Options) (Document, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if fi.IsDir() {
		f.Close()
		return openDir(name)
	}
	d, err := newReader(f, fi.Size(), f, o)
	if err != nil {
		f.Close()
		return nil, err
	}
	if b, ok := d.(bookDoc); ok {
		if err := b.d.ReadBeside(filepath.Dir(name)); err != nil {
			d.Close()
			return nil, err
		}
	}
	return d, nil
}

// openDir opens a package directory: an iWork document's, else an RTFD
// bundle.
func openDir(name string) (Document, error) {
	root, err := os.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if p := rootParts(root); p.isIWork() {
		return openIWork(p)
	}
	d, err := html.OpenRTFD(name)
	if err != nil {
		return nil, err
	}
	return bookDoc{d, nil}, nil
}

// Load reads a document from a buffer.
func Load(b []byte) (Document, error) { return NewReader(bytes.NewReader(b), int64(len(b))) }

// NewStream reads a document from a reader that cannot be seeked, buffering it.
func NewStream(r io.Reader) (Document, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return Load(b)
}

// NewReader reads a document of size bytes from r, with html.Plain
// options.
func NewReader(r io.ReaderAt, size int64) (Document, error) {
	return newReader(r, size, nil, html.Plain)
}

// newReader is NewReader with a file for the document to close, which the
// caller closes itself when this fails, and the options of what it
// composes.
func newReader(r io.ReaderAt, size int64, c io.Closer, o html.Options) (Document, error) {
	var head [1024]byte
	n, err := r.ReadAt(head[:], 0)
	if n == 0 && err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if metafile.Detect(head[:n]) != metafile.Unknown {
		return openMetafile(r, size, c)
	}
	if isPostScript(head[:n]) {
		d, err := openPostScript(r, size)
		if err != nil {
			return nil, err
		}
		if c != nil {
			c.Close()
		}
		return d, nil
	}
	if bytes.HasPrefix(head[:n], []byte("PK\x03\x04")) {
		if z, err := zip.NewReader(r, size); err == nil {
			if p := zipParts(z); p.isIWork() {
				d, err := openIWork(p)
				if err != nil {
					return nil, err
				}
				if c != nil {
					c.Close()
				}
				return d, nil
			}
		}
	}
	switch kindOf(head[:n]) {
	case KindPDF:
		d, err := pdf.NewReader(r, size)
		if err != nil {
			return nil, err
		}
		return pdfDoc{d, c}, nil
	case KindSVG:
		d, err := svg.NewReader(r, size)
		if err != nil {
			return nil, err
		}
		return svgDoc{d, c}, nil
	case KindBook:
		d, err := html.NewReaderWith(r, size, o)
		if err != nil {
			return nil, err
		}
		return bookDoc{d, c}, nil
	}
	return nil, ErrUnsupported
}

// Detect reports what the head of a file says it is, and KindUnknown for none
// of the three. A kilobyte is enough of it.
func Detect(head []byte) Kind { return kindOf(head) }

// maxMetafile bounds a metafile read to be drawn.
const maxMetafile = 1 << 26

// openMetafile opens a Windows Metafile or Enhanced Metafile as the
// drawing lib/metafile plays it as.
func openMetafile(r io.ReaderAt, size int64, c io.Closer) (Document, error) {
	if size > maxMetafile {
		return nil, fmt.Errorf("%w: a metafile of %d bytes, over %d", ErrUnsupported, size, maxMetafile)
	}
	b := make([]byte, size)
	if _, err := r.ReadAt(b, 0); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("reading the metafile: %w", err)
	}
	drawing, err := metafile.SVG(b)
	if err != nil {
		return nil, err
	}
	d, err := svg.Load(drawing)
	if err != nil {
		return nil, fmt.Errorf("drawing the metafile: %w", err)
	}
	return svgDoc{d, c}, nil
}

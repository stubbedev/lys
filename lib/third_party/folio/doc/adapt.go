package doc

import (
	"errors"
	"fmt"
	"io"

	"github.com/stubbedev/lys/lib/third_party/folio/html"
	"github.com/stubbedev/lys/lib/third_party/folio/pdf"
	"github.com/stubbedev/lys/lib/third_party/folio/svg"
)

var (
	_ Document = pdfDoc{}
	_ Document = bookDoc{}
	_ Document = svgDoc{}
	_ Page     = pdfPage{}
	_ Page     = bookPage{}
	_ Page     = svgPage{}
)

func closeBoth(err error, c io.Closer) error {
	if c == nil {
		return err
	}
	return errors.Join(err, c.Close())
}

type pdfDoc struct {
	d *pdf.Document
	c io.Closer
}

func (d pdfDoc) Kind() Kind      { return KindPDF }
func (d pdfDoc) Underlying() any { return d.d }
func (d pdfDoc) NumPages() int   { return d.d.NumPages() }
func (d pdfDoc) Close() error    { return closeBoth(d.d.Close(), d.c) }
func (d pdfDoc) Metadata() Metadata {
	m := d.d.Metadata()
	return Metadata{Title: m.Title, Author: m.Author, Created: m.Created, Modified: m.Modified}
}

func (d pdfDoc) Outline() []Outline { return pdfOutline(d.d.Outline()) }

func (d pdfDoc) Attachment(path string) ([]byte, error) { return noAttachment(path) }

// noAttachment is the answer of a document that carries no files.
func noAttachment(path string) ([]byte, error) {
	return nil, fmt.Errorf("%w: %s", ErrNoAttachment, path)
}

func pdfOutline(src []pdf.Outline) []Outline {
	if len(src) == 0 {
		return nil
	}
	out := make([]Outline, len(src))
	for i, o := range src {
		out[i] = Outline{Title: o.Title, Page: o.Page, URI: o.URI, Children: pdfOutline(o.Children)}
	}
	return out
}

func (d pdfDoc) Page(i int) (Page, error) {
	p, err := d.d.Page(i)
	if err != nil {
		return nil, err
	}
	return pdfPage{p}, nil
}

type pdfPage struct{ *pdf.Page }

func (p pdfPage) Links() []Link {
	src := p.Page.Links()
	out := make([]Link, len(src))
	for i, l := range src {
		out[i] = Link{Rect: l.Rect, URI: l.URI, Page: l.Page}
	}
	return out
}

type bookDoc struct {
	d *html.Document
	c io.Closer
}

func (d bookDoc) Kind() Kind      { return KindBook }
func (d bookDoc) Underlying() any { return d.d }
func (d bookDoc) NumPages() int   { return d.d.NumPages() }
func (d bookDoc) Close() error    { return closeBoth(d.d.Close(), d.c) }
func (d bookDoc) Metadata() Metadata {
	m := d.d.Metadata()
	return Metadata{Title: m.Title, Author: m.Author, Created: m.Created, Modified: m.Modified}
}

func (d bookDoc) Outline() []Outline { return bookOutline(d.d, d.d.Outline()) }

func (d bookDoc) Attachment(path string) ([]byte, error) {
	b, err := d.d.Attachment(path)
	if errors.Is(err, html.ErrNotFound) {
		return nil, fmt.Errorf("%w: %w", ErrNoAttachment, err)
	}
	return b, err
}

func bookOutline(d *html.Document, src []html.Outline) []Outline {
	if len(src) == 0 {
		return nil
	}
	out := make([]Outline, len(src))
	for i, o := range src {
		out[i] = Outline{Title: o.Title, Page: d.PageOf(o.Path, o.Fragment), Children: bookOutline(d, o.Children)}
	}
	return out
}

func (d bookDoc) Page(i int) (Page, error) {
	p, err := d.d.Page(i)
	if err != nil {
		return nil, err
	}
	return bookPage{p, d.d}, nil
}

type bookPage struct {
	*html.Page
	doc *html.Document
}

func (p bookPage) Links() []Link {
	src := p.Page.Links()
	out := make([]Link, len(src))
	for i, l := range src {
		out[i] = Link{Rect: l.Rect, URI: l.URI, Page: -1}
		switch {
		case l.URI != "" || l.Path == "":
		case p.doc.Attached(l.Path):
			out[i].Attachment = l.Path
		default:
			out[i].Page = p.doc.PageOf(l.Path, l.Fragment)
		}
	}
	return out
}

type svgDoc struct {
	d *svg.Document
	c io.Closer
}

func (d svgDoc) Kind() Kind         { return KindSVG }
func (d svgDoc) Underlying() any    { return d.d }
func (d svgDoc) NumPages() int      { return d.d.NumPages() }
func (d svgDoc) Close() error       { return closeBoth(d.d.Close(), d.c) }
func (d svgDoc) Metadata() Metadata { return Metadata{Title: d.d.Metadata().Title} }

func (d svgDoc) Outline() []Outline { return nil }

func (d svgDoc) Attachment(path string) ([]byte, error) { return noAttachment(path) }

func (d svgDoc) Page(i int) (Page, error) {
	p, err := d.d.Page(i)
	if err != nil {
		return nil, err
	}
	return svgPage{p}, nil
}

type svgPage struct{ *svg.Page }

func (p svgPage) Links() []Link {
	src := p.Page.Links()
	out := make([]Link, len(src))
	for i, l := range src {
		out[i] = Link{Rect: l.Rect, URI: l.URI, Page: -1}
	}
	return out
}

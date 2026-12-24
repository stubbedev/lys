package htmlview

import (
	"fmt"

	"github.com/stubbedev/lys/lib/htmlmark"
	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onerender"
)

const (
	openAttribute = "open"
	// folds is the value of htmlmark.Quote on a quote that can be folded.
	folds = "folds"
)

// folded is doc with the quote it ends with closed.
func folded(doc *onehtml.Document) (*onehtml.Document, error) {
	var edits []onehtml.Edit
	for e := range doc.DocumentElement().ElementsByTagName("details") {
		if e.Has(htmlmark.Quote) {
			edits = append(edits, onehtml.SetAttribute(e, htmlmark.Quote, folds), onehtml.RemoveAttribute(e, openAttribute))
		}
	}
	return applied(doc, edits...)
}

func applied(doc *onehtml.Document, edits ...onehtml.Edit) (*onehtml.Document, error) {
	if len(edits) == 0 {
		return doc, nil
	}
	doc, _, err := doc.Apply(edits...)
	if err != nil {
		return nil, fmt.Errorf("htmlview: opening or closing a part of the document: %w", err)
	}
	return doc, nil
}

// toggle opens or closes the details element id once Land puts that in place.
func (d *Document) toggle(id onerender.NodeID) error {
	e := d.wants.doc.NodeAt(d.page.DOMNode(id).Index())
	edit := onehtml.SetAttribute(e, openAttribute, "")
	if e.Has(openAttribute) {
		edit = onehtml.RemoveAttribute(e, openAttribute)
	}
	doc, err := applied(d.wants.doc, edit)
	if err != nil {
		return err
	}
	d.want(version{doc: doc, reading: d.wants.reading})
	return nil
}

// HasPlainText reports whether the document has text a reader may want in
// letters of one width ([Reading]).
func (d *Document) HasPlainText() bool {
	for e := range d.source.doc.DocumentElement().ElementsByTagName("div") {
		if e.Has(htmlmark.Plain) {
			return true
		}
	}
	return false
}

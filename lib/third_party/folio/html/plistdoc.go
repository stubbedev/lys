package html

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"

	"github.com/stubbedev/lys/lib/plist"
)

// isBinaryPropertyList reports the head of a binary property list, which
// a web archive and a binary .webloc file are.
func isBinaryPropertyList(b []byte) bool { return bytes.HasPrefix(b, []byte("bplist00")) }

// openPropertyList reads a binary property list: a Safari web archive, a
// link (.webloc) to its URL, or any other as its XML, as Apple's tools
// write it, highlighted.
func openPropertyList(r io.ReaderAt, size int64) (*Document, error) {
	b, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	v, err := plist.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	root, _ := v.(plist.Dict)
	_, archive := root.Get("WebMainResource")
	switch {
	case archive:
		return openWebArchive(root)
	case isWebloc(root):
		return weblocLink(root)
	}
	text, err := plist.MarshalXML(v, maxPartBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return propertyListDocument(text), nil
}

// openXMLPropertyList reads an XML property list: a link (.webloc) to
// its URL, or any other as its XML, highlighted, even where it is
// damaged. A file that is no UTF-8 text is invalid.
func openXMLPropertyList(r io.ReaderAt, size int64) (*Document, error) {
	b, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	if v, err := plist.ParseXML(b); err == nil {
		if root, ok := v.(plist.Dict); ok && isWebloc(root) {
			return weblocLink(root)
		}
	}
	if !utf8.Valid(b) {
		return nil, fmt.Errorf("%w: an XML property list that is no UTF-8 text", ErrInvalid)
	}
	return propertyListDocument(b), nil
}

// isWebloc reports a property list that is a link (.webloc): a
// dictionary of its URL alone.
func isWebloc(root plist.Dict) bool { return len(root) == 1 && root[0].Key == "URL" }

// weblocLink is the link a .webloc file's dictionary of its URL alone
// holds.
func weblocLink(root plist.Dict) (*Document, error) {
	target, ok := root[0].Value.(string)
	if !ok {
		return nil, fmt.Errorf("%w: a link whose URL is %T", ErrInvalid, root[0].Value)
	}
	return linkDocument("", target)
}

// The colours XML is highlighted in: its tags, and its declarations and
// comments.
const (
	xmlTagColour  = "#1c5fa8"
	xmlNoteColour = "#7a7a7a"
)

// propertyListDocument is a property list's XML text as one page,
// highlighted: its tags in one colour, its declarations, doctype and
// comments in another, its text as it is.
func propertyListDocument(text []byte) *Document {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"></head><body>`)
	b.WriteString(`<pre style="font-family:monospace;font-size:12px;white-space:pre-wrap;margin:0">`)
	s := string(text)
	for s != "" {
		lt := strings.IndexByte(s, '<')
		if lt < 0 {
			b.WriteString(xhtml.EscapeString(s))
			break
		}
		b.WriteString(xhtml.EscapeString(s[:lt]))
		s = s[lt:]
		end := strings.IndexByte(s, '>') + 1
		if end == 0 {
			end = len(s)
		}
		colour := xmlTagColour
		if strings.HasPrefix(s, "<?") || strings.HasPrefix(s, "<!") {
			colour = xmlNoteColour
		}
		b.WriteString(`<span style="color:` + colour + `">` + xhtml.EscapeString(s[:end]) + "</span>")
		s = s[end:]
	}
	b.WriteString("</pre></body></html>")
	page := []byte(b.String())
	item := Item{Path: htmlPath, Type: "text/html", Linear: true}
	d := &Document{kind: KindPropertyList, spine: []Item{item}, manifest: []Item{item}}
	d.read = func(p string) ([]byte, error) {
		if p == htmlPath {
			return page, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return d
}

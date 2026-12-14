// Package bodyview turns a message's display form into a document
// htmlview lays out, for every surface that shows a message.
package bodyview

import (
	"fmt"
	"html"

	"github.com/stubbedev/lys/desktop/htmlview"

	"github.com/stubbedev/lys/mail/body"
)

// Source is shown as a document drawn in look. A plain text message is
// a page that colours nothing, so it takes the look's colours; an HTML
// message takes them only where it colours nothing either.
func Source(shown body.Shown, look htmlview.Look) (htmlview.Source, error) {
	switch s := shown.(type) {
	case body.Markup:
		return htmlview.Source{HTML: s.HTML, Resources: s.Pictures, Look: look}, nil
	case body.Text:
		return htmlview.Source{HTML: textPage(string(s.Text)), Look: look}, nil
	default:
		return htmlview.Source{}, fmt.Errorf("bodyview: a message to show of %T", shown)
	}
}

func textPage(text string) []byte {
	return []byte(`<!DOCTYPE html><html><body style="margin:0;padding:1em"><pre style="margin:0;font:inherit;white-space:pre-wrap;overflow-wrap:anywhere">` +
		html.EscapeString(text) + `</pre></body></html>`)
}

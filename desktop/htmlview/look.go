package htmlview

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"recursiveai.org/go/onehtml"

	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
)

// RGB is an opaque colour.
type RGB struct{ R, G, B uint8 }

func (c RGB) nrgba() color.NRGBA { return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 0xff} }

func (c RGB) css() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// LookOf is the look of theme t at the desktop scale: its background
// as paper, its text as ink, its accent as links, and body text at the
// desktop's body size in CSS px.
func LookOf(t *widget.Theme, scale float64) Look {
	return Look{
		Paper: rgbOf(t.Bg), Ink: rgbOf(t.Text), Link: rgbOf(t.Accent), Dark: t.IsDark(),
		TextPx: widgets.TextPx(styling.Body, scale) / scale,
	}
}

func rgbOf(c render.Color) RGB { return RGB{R: c.R(), G: c.G(), B: c.B()} }

// webPaper is what a document that colours itself is drawn on, as a
// browser draws it: white.
var webPaper = RGB{R: 0xff, G: 0xff, B: 0xff}

// Look is the desktop's look a document takes where it says nothing of
// its own: the theme's paper, ink and link colours for a document that
// sets no colours, whether the theme is dark, and the size of its body
// text in CSS px.
type Look struct {
	Paper, Ink, Link RGB
	Dark             bool
	TextPx           float64
}

// baseStyle is the user style sheet every document is laid out with:
// text in the desktop's sans-serif family, as a mail reader shows it,
// rather than a browser's serif, and a margin around the body, as a
// mail reader insets a message from the pane's edge, both of which a
// document's own styles override; and code and long words that wrap at the view's width, as
// a mail reader wraps them, which they do not: a code block's lines and
// a table cell's long words (a URL, a hash) would otherwise widen the
// whole message past the view, so it only zooms out for a layout whose
// own widths are fixed.
var baseStyle = `html{font-family:sans-serif}body{margin:` + strconv.Itoa(bodyMarginPx) + `px}` +
	`pre{white-space:pre-wrap!important;overflow-wrap:anywhere!important}` +
	`td,th,code{overflow-wrap:anywhere!important}`

// bodyMarginPx is the margin a message is inset by, in CSS px.
const bodyMarginPx = 16

// colourProperties are the CSS properties by which a document colours
// itself.
var colourProperties = []string{"color", "background", "background-color", "background-image"}

// colourAttributes are the presentational attributes by which a
// document colours itself.
var colourAttributes = []string{"bgcolor", "background", "color", "text", "link", "vlink", "alink"}

// darkQuery is the media feature a document that styles itself for a
// dark theme names.
const darkQuery = "prefers-color-scheme"

// drawing is how a document is drawn in a look: on which paper, with
// which user style sheet.
type drawing struct {
	paper RGB
	sheet string
}

// styled decides how doc is drawn in l. A document that colours
// nothing of its own takes the theme's paper, ink and links and the
// desktop's text size; one that colours itself is drawn on white, as it
// was written for, unless the theme is dark and the document styles
// itself for a dark theme too.
func (l Look) styled(doc *onehtml.Document) drawing {
	switch {
	case !colours(doc):
		return drawing{paper: l.Paper, sheet: baseStyle + l.plainStyle()}
	case l.Dark && darkAware(doc):
		return drawing{paper: l.Paper, sheet: baseStyle}
	default:
		return drawing{paper: webPaper, sheet: baseStyle}
	}
}

// plainStyle is the theme for a document that sets no colours.
func (l Look) plainStyle() string {
	return `html{color:` + l.Ink.css() + `;font-size:` + strconv.FormatFloat(l.TextPx, 'f', -1, 64) + `px;line-height:1.5}a{color:` + l.Link.css() + `}`
}

// colours reports whether doc colours any of itself: in a style sheet,
// a style attribute or a presentational attribute.
func colours(doc *onehtml.Document) bool {
	if slices.ContainsFunc(doc.Stylesheets(), sheetColours) {
		return true
	}
	for n := range doc.Nodes() {
		if n.Name() == "" {
			continue
		}
		for _, a := range colourAttributes {
			if _, ok := n.Get(a); ok {
				return true
			}
		}
		if style, ok := n.Get("style"); ok && inlineColours(style) {
			return true
		}
	}
	return false
}

func sheetColours(sheet *onehtml.Stylesheet) bool {
	for r := range sheet.Rules() {
		for d := range r.Declarations() {
			if slices.Contains(colourProperties, strings.ToLower(d.Name)) {
				return true
			}
		}
	}
	return false
}

func inlineColours(style string) bool {
	sheet, err := onehtml.ParseStylesheet([]byte("*{" + style + "}"))
	return err == nil && sheetColours(sheet)
}

// darkAware reports whether doc styles itself for a dark theme.
func darkAware(doc *onehtml.Document) bool {
	for _, sheet := range doc.Stylesheets() {
		for r := range sheet.Rules() {
			if slices.ContainsFunc(r.AtRules(), func(at string) bool { return strings.Contains(strings.ToLower(at), darkQuery) }) {
				return true
			}
		}
	}
	return false
}

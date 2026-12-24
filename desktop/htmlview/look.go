package htmlview

import (
	"fmt"
	"image/color"
	"strconv"
)

// RGB is an opaque colour.
type RGB struct{ R, G, B uint8 }

func (c RGB) nrgba() color.NRGBA { return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 0xff} }

func (c RGB) css() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// What a browser draws a document with: on white, or on darkCanvas where the
// document is written for the dark alone, black text and blue links.
var (
	webPaper   = RGB{R: 0xff, G: 0xff, B: 0xff}
	darkCanvas = RGB{R: 0x12, G: 0x12, B: 0x12}
	webInk     = RGB{}
	webLink    = RGB{B: 0xee}
)

// Look is the desktop's look a document takes where it says nothing of its
// own: the theme's paper, ink and link colours, whether the theme is dark,
// and the size of its body text in CSS px. AsWritten has the document drawn on
// white in the colours it is written in, whatever the theme.
type Look struct {
	Paper, Ink, Link RGB
	Dark             bool
	TextPx           float64
	AsWritten        bool
}

// drawn is the look a document in l is drawn in.
func (l Look) drawn() Look {
	if l.AsWritten {
		l.Paper, l.Ink, l.Link, l.Dark = webPaper, webInk, webLink, false
	}
	return l
}

// baseStyle is the user style sheet every document is laid out with: text in
// the desktop's sans-serif family, as a mail reader shows it, rather than a
// browser's serif, and a margin around the body, as a mail reader insets a
// message from the pane's edge, both of which a document's own styles
// override; and code and long words that wrap at the view's width, as a mail
// reader wraps them, which they do not: a code block's lines and a table
// cell's long words (a URL, a hash) would otherwise widen the whole message
// past the view, so it is only drawn smaller for a layout whose own widths
// are fixed. A column keeps a word up to wordClaim whole. The page has no
// focus outline of its own, since the view rings a focused link as lys rings
// a focused widget.
var baseStyle = `html{font-family:sans-serif;overflow-wrap:anywhere}body{margin:` + strconv.Itoa(bodyMarginPx) + `px;overflow-wrap:anywhere}` +
	`pre{white-space:pre-wrap!important;overflow-wrap:anywhere!important}` +
	`td,th,code{overflow-wrap:anywhere!important}` +
	`:focus-visible{outline:none}` +
	`button:disabled,input:disabled,select:disabled,textarea:disabled{color:inherit;background-color:transparent;font:inherit;border:1px solid;border-radius:3px}` +
	`button:disabled,input[type=button]:disabled,input[type=submit]:disabled,input[type=reset]:disabled{color:inherit;background-color:transparent;padding:4px 12px}`

// wordClaim is how much of a long word a table column makes room for, in CSS
// px: about 22 letters of a message's usual text, so that the words of a
// language stay whole and a URL or a hash breaks.
const wordClaim = 160

// bodyMarginPx is the margin a message is inset by, in CSS px.
const bodyMarginPx = 16

// The custom properties of the root element that give a document's text its
// colours, size and leading where it sets none, so that one edit of the root
// changes them all (coloring).
const (
	inkProperty     = "--lys-ink"
	linkProperty    = "--lys-link"
	textProperty    = "--lys-text"
	leadingProperty = "--lys-leading"
)

// ink is the theme's ink, a step off white where it is white, for the white
// a document colours text in itself to be told from it.
func (l Look) ink() RGB {
	if l.Ink == webPaper {
		return RGB{R: 0xff, G: 0xff, B: 0xfe}
	}
	return l.Ink
}

// style is the user style sheet of a document drawn in l.
func (l Look) style() string {
	return baseStyle + `html{` +
		inkProperty + `:` + l.ink().css() + `;` + linkProperty + `:` + l.Link.css() + `;` +
		textProperty + `:` + strconv.FormatFloat(l.TextPx, 'f', -1, 64) + `px;` + leadingProperty + `:1.5;` +
		`color:var(` + inkProperty + `);font-size:var(` + textProperty + `);line-height:var(` + leadingProperty + `)}` +
		`a:link{color:var(` + linkProperty + `)}`
}

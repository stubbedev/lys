// Package textscheme is how highlighted text looks in the light and the dark.
package textscheme

import (
	"github.com/stubbedev/lys/lib/highlight"
	"github.com/stubbedev/lys/lib/lazy"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// adwaita and adwaitaDark are the style schemes for the def: ids every
// language emits, in the libadwaita palette for a light and a
// dark view (GtkSourceView's Adwaita schemes' roles). They leave the
// text and background to the theme; For picks the one matching a
// theme.
var (
	adwaita     = lazy.Value[widget.TextScheme]{Make: newAdwaita}
	adwaitaDark = lazy.Value[widget.TextScheme]{Make: newAdwaitaDark}
)

func newAdwaita() widget.TextScheme {
	return widget.TextScheme{
		highlight.StyleComment:      {Color: render.RGB(0x77, 0x76, 0x7b), Italic: true},
		highlight.StyleKeyword:      {Color: render.RGB(0x1a, 0x5f, 0xb4), Bold: true},
		highlight.StyleStatement:    {Color: render.RGB(0x1a, 0x5f, 0xb4)},
		highlight.StyleType:         {Color: render.RGB(0x26, 0xa2, 0x69)},
		highlight.StyleString:       {Color: render.RGB(0xc6, 0x46, 0x00)},
		highlight.StyleEscape:       {Color: render.RGB(0xe6, 0x61, 0x00), Bold: true},
		highlight.StyleConstant:     {Color: render.RGB(0x81, 0x3d, 0x9c)},
		highlight.StyleBuiltin:      {Color: render.RGB(0x1c, 0x71, 0xd8)},
		highlight.StylePreproc:      {Color: render.RGB(0xa5, 0x1d, 0x2d)},
		highlight.StyleError:        {Color: render.RGB(0xe0, 0x1b, 0x24)},
		highlight.StyleHeading:      {Color: render.RGB(0x1a, 0x5f, 0xb4), Bold: true},
		highlight.StyleEmphasis:     {Italic: true},
		highlight.StyleStrong:       {Bold: true},
		highlight.StylePreformatted: {Color: render.RGB(0x5e, 0x5c, 0x64)},
		highlight.StyleInlineCode:   {Color: render.RGB(0xc6, 0x46, 0x00)},
		highlight.StyleLinkText:     {Color: render.RGB(0x1c, 0x71, 0xd8)},
		highlight.StyleNetAddress:   {Color: render.RGB(0x77, 0x76, 0x7b)},
		highlight.StyleListMarker:   {Color: render.RGB(0xe6, 0x61, 0x00), Bold: true},
		highlight.StyleQuoteMarker:  {Color: render.RGB(0x77, 0x76, 0x7b)},
		highlight.StyleBreak:        {Color: render.RGB(0x77, 0x76, 0x7b)},
		highlight.StyleInserted:     {Color: render.RGB(0x26, 0xa2, 0x69)},
		highlight.StyleDeleted:      {Color: render.RGB(0xc0, 0x1c, 0x28)},
	}
}

func newAdwaitaDark() widget.TextScheme {
	return widget.TextScheme{
		highlight.StyleComment:      {Color: render.RGB(0x9a, 0x99, 0x96), Italic: true},
		highlight.StyleKeyword:      {Color: render.RGB(0x62, 0xa0, 0xea), Bold: true},
		highlight.StyleStatement:    {Color: render.RGB(0x62, 0xa0, 0xea)},
		highlight.StyleType:         {Color: render.RGB(0x57, 0xe3, 0x89)},
		highlight.StyleString:       {Color: render.RGB(0xff, 0xa3, 0x48)},
		highlight.StyleEscape:       {Color: render.RGB(0xff, 0xbe, 0x6f), Bold: true},
		highlight.StyleConstant:     {Color: render.RGB(0xdc, 0x8a, 0xdd)},
		highlight.StyleBuiltin:      {Color: render.RGB(0x99, 0xc1, 0xf1)},
		highlight.StylePreproc:      {Color: render.RGB(0xf6, 0x61, 0x51)},
		highlight.StyleError:        {Color: render.RGB(0xff, 0x7b, 0x63)},
		highlight.StyleHeading:      {Color: render.RGB(0x99, 0xc1, 0xf1), Bold: true},
		highlight.StyleEmphasis:     {Italic: true},
		highlight.StyleStrong:       {Bold: true},
		highlight.StylePreformatted: {Color: render.RGB(0xc0, 0xbf, 0xbc)},
		highlight.StyleInlineCode:   {Color: render.RGB(0xff, 0xa3, 0x48)},
		highlight.StyleLinkText:     {Color: render.RGB(0x62, 0xa0, 0xea)},
		highlight.StyleNetAddress:   {Color: render.RGB(0x9a, 0x99, 0x96)},
		highlight.StyleListMarker:   {Color: render.RGB(0xff, 0xbe, 0x6f), Bold: true},
		highlight.StyleQuoteMarker:  {Color: render.RGB(0x9a, 0x99, 0x96)},
		highlight.StyleBreak:        {Color: render.RGB(0x9a, 0x99, 0x96)},
		highlight.StyleInserted:     {Color: render.RGB(0x8f, 0xf0, 0xa4)},
		highlight.StyleDeleted:      {Color: render.RGB(0xff, 0x7b, 0x63)},
	}
}

// For is the Adwaita scheme matching th's lightness.
func For(th *widget.Theme) widget.TextScheme {
	if th.IsDark() {
		return adwaitaDark.Get()
	}
	return adwaita.Get()
}

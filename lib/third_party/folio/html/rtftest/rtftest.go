// Package rtftest writes RTF documents for tests.
package rtftest

import (
	"encoding/hex"
	"strings"
)

// Sample is an RTF document titled "Notes" by Ann on a 576 by 384 pixel
// page with margins of 48, 72 at the top: a header numbering its pages; a centred bold
// heading; a paragraph of bold, italic, underlined, red and highlighted
// runs, Windows-1252 and Central European (Windows-1250) text, a Unicode
// character with its fallback, a hyperlink and a footnote; an indented
// item behind its list text; a table row of two cells with blue top and
// bottom borders; a bookmark, a picture (png, a PNG 96 by 48 pixels, its
// metafile fallback skipped) and a link back to the bookmark; text in a
// destination the reader does not know of; and a last paragraph.
func Sample(png []byte) string {
	return strings.Join([]string{
		`{\rtf1\ansi\ansicpg1252\deff0`,
		`{\fonttbl{\f0\fswiss\fcharset0 Arial;}{\f1\froman\fcharset0 Times New Roman;}{\f2\fswiss\fcharset238 Arial CE;}}`,
		`{\colortbl;\red255\green0\blue0;\red0\green0\blue255;\red255\green255\blue0;}`,
		`{\info{\title Notes}{\author Ann}}`,
		`\paperw8640\paperh5760\margl720\margr720\margt1080\margb720`,
		`{\header\pard\qr\plain\f0\fs20 Page {\field{\*\fldinst PAGE}{\fldrslt 9}}\par}`,
		`\pard\qc\b\fs32 A Heading\b0\fs24\par`,
		`\pard Plain, {\b bold}, {\i italic}, {\ul underlined}, {\cf1 red} and {\highlight3 marked}; caf\'e9, {\f2 \'a3\'f3dka}, \u8364?uro and ` +
			`{\field{\*\fldinst HYPERLINK "https://example.com/"}{\fldrslt a link}}.{\super\chftn}{\footnote\pard\plain\f0\fs20 {\super\chftn} A footnote.}\par`,
		`\pard\li720\fi-360 {\listtext\'95\tab}Indented item\par`,
		`\trowd\cellx2880\clbrdrt\brdrs\brdrw15\brdrcf2\clbrdrb\brdrs\brdrw15\brdrcf2\cellx5760`,
		`\pard\intbl Cell one\cell Cell two\cell\row`,
		`\pard {\*\bkmkstart here}{\*\bkmkend here}Picture {\*\shppict{\pict\pngblip\picwgoal1440\pichgoal720 ` + hex.EncodeToString(png) + `}}` +
			`{\nonshppict{\pict\wmetafile8 0100}} and {\field{\*\fldinst HYPERLINK \\l "here"}{\fldrslt back}}\par`,
		`{\*\unknowndest skipped text}\pard The end\par`,
		`}`,
	}, "\n")
}

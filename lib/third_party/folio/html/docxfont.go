package html

import (
	"encoding/hex"
	"strings"
)

// docxMaxFonts bounds the embedded font faces a document's font table
// declares that are read.
const docxMaxFonts = 64

// docxEmbeds are the embedded faces of a font table's font, by element,
// as the weight and slant each declares.
var docxEmbeds = [...]struct {
	name   string
	weight string
	italic bool
}{{"embedRegular", "400", false}, {"embedBold", "700", false}, {"embedItalic", "400", true}, {"embedBoldItalic", "700", true}}

// readEmbeddedFonts reads the faces the document's font table embeds
// (word/fontTable.xml): each an obfuscated font part (.odttf) whose key
// its fontKey writes, declared as a @font-face of its font's name for
// the document's sheet, the part kept with its key to read it back
// whole.
func (c *docx) readEmbeddedFonts() {
	const table = "word/fontTable.xml"
	root, err := c.o.part(table)
	if err != nil {
		return
	}
	for _, f := range root.all("font") {
		name := f.at("name")
		if name == "" {
			continue
		}
		for _, e := range docxEmbeds {
			n := f.child(e.name)
			if n == nil || len(c.fonts) >= docxMaxFonts {
				continue
			}
			key, ok := odttfKey(n.at("fontKey"))
			part := c.o.target(table, n.rel("id"))
			if !ok || part == "" || !c.o.has(part) {
				continue
			}
			c.fonts[part] = key
			c.sheet.WriteString(fontFaceRule(name, part, e.weight == "700", e.italic))
		}
	}
}

// fontFaceRule is a @font-face rule declaring the font part at part a
// face of the family name, bold and italic as they say.
func fontFaceRule(name, part string, bold, italic bool) string {
	weight, style := "400", "normal"
	if bold {
		weight = "700"
	}
	if italic {
		style = "italic"
	}
	return `@font-face{font-family:` + cssFamily(name) + `;src:url("` + part + `");font-weight:` + weight + `;font-style:` + style + "}\n"
}

// odttfKey is the key an obfuscated embedded font is scrambled with, as
// its fontKey writes it ({XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX}): the
// GUID's sixteen bytes, from its last hex digits to its first (ECMA-376
// Part 1, 17.8.1); false for a key that is no GUID.
func odttfKey(guid string) ([]byte, bool) {
	digits := strings.Map(func(r rune) rune {
		if r == '{' || r == '}' || r == '-' {
			return -1
		}
		return r
	}, guid)
	b, err := hex.DecodeString(digits)
	if err != nil || len(b) != 16 {
		return nil, false
	}
	key := make([]byte, 16)
	for i := range key {
		key[i] = b[15-i]
	}
	return key, true
}

// deobfuscateODTTF is an embedded font's program from its obfuscated
// part: its first 32 bytes XORed with key, repeated.
func deobfuscateODTTF(b, key []byte) []byte {
	out := append([]byte(nil), b...)
	for i := 0; i < 32 && i < len(out); i++ {
		out[i] ^= key[i%len(key)]
	}
	return out
}

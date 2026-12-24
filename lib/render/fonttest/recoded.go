package fonttest

import (
	"encoding/binary"
	"fmt"
	"maps"
	"slices"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	ot "github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype"
)

// cmapHeader is the start of a cmap table with one subtable, of format 12
// for all of Unicode, up to its groups.
type cmapHeader struct {
	Version, Tables, Platform, Encoding uint16
	Offset                              uint32
	Format, Reserved                    uint16
	Length, Language, Groups            uint32
}

type cmapGroup struct {
	First, Last rune
	Glyph       font.GID
}

// Recoded is a TTF or OTF file that has glyphs for the keys of glyphs and
// no other character, each the glyph data has for its value: a font of
// whatever coverage a test needs, drawn with a fixture's outlines.
func Recoded(data []byte, glyphs map[rune]rune) ([]byte, error) {
	face, err := font.ParseTTF(ot.NewMapped(data))
	if err != nil {
		return nil, fmt.Errorf("fonttest: recode a font: %w", err)
	}
	loader, err := ot.NewLoader(ot.NewMapped(data))
	if err != nil {
		return nil, fmt.Errorf("fonttest: recode a font: %w", err)
	}
	count, err := intconv.Exact[uint32](len(glyphs))
	if err != nil {
		return nil, fmt.Errorf("fonttest: recode a font for %d characters: %w", len(glyphs), err)
	}
	groups := make([]cmapGroup, 0, len(glyphs))
	for _, r := range slices.Sorted(maps.Keys(glyphs)) {
		gid, ok := face.NominalGlyph(glyphs[r])
		if !ok {
			return nil, fmt.Errorf("fonttest: recode a font: it has no glyph for %U to draw %U with", glyphs[r], r)
		}
		groups = append(groups, cmapGroup{First: r, Last: r, Glyph: gid})
	}
	cmap, err := binary.Append(nil, binary.BigEndian, cmapHeader{
		Tables: 1, Platform: 3, Encoding: 10, Offset: 12,
		Format: 12, Length: 16 + 12*count, Groups: count,
	})
	if err != nil {
		return nil, fmt.Errorf("fonttest: recode a font: %w", err)
	}
	if cmap, err = binary.Append(cmap, binary.BigEndian, groups); err != nil {
		return nil, fmt.Errorf("fonttest: recode a font: %w", err)
	}
	tables := make([]ot.Table, 0, len(loader.Tables()))
	for _, tag := range loader.Tables() {
		content := cmap
		if tag != ot.MustNewTag("cmap") {
			if content, err = loader.RawTable(tag); err != nil {
				return nil, fmt.Errorf("fonttest: recode a font: its %s table: %w", tag, err)
			}
		}
		tables = append(tables, ot.Table{Tag: tag, Content: content})
	}
	return ot.WriteFont(loader.Type, tables), nil
}

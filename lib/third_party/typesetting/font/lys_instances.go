package font

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype/tables"
)

// NamedInstance is one of a variable font's named instances: the
// subfamily name its fvar record names in the name table, empty when
// the table lacks it, and the design coordinates it sets every axis
// to.
type NamedInstance struct {
	Name       string
	Variations []Variation
}

// NamedInstances returns the font's first limit named instances in the
// order fvar lists them, none for a font that is not variable. Each name
// is a search of the name table, so a caller showing a few asks for no
// more.
func (ft *Font) NamedInstances(limit int) []NamedInstance {
	out := make([]NamedInstance, min(limit, len(ft.instances)))
	for i, ir := range ft.instances[:len(out)] {
		vs := make([]Variation, len(ft.fvar))
		for a, axis := range ft.fvar {
			vs[a] = Variation{Tag: axis.Tag, Value: ir.Coordinates[a]}
		}
		out[i] = NamedInstance{Name: strings.TrimSpace(ft.names.Name(tables.NameID(ir.SubfamilyNameID))), Variations: vs}
	}
	return out
}

// StyleName returns the face's style name (its subfamily: "Bold
// Italic"), the one that goes with the family Describe returns.
func (ft *Font) StyleName() string {
	desc := fontDescriptor{ft.os2.os2Desc, ft.names, ft.head}
	return desc.additionalStyle()
}

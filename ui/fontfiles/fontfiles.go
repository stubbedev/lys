// Package fontfiles hands out the font files lys-ui draws with, for a
// renderer that shapes text itself: lys-ui's embedded faces under their
// family names and the installed families, as the same matcher resolves
// them for widgets.
package fontfiles

import (
	"github.com/stubbedev/lys/ui/internal/sysfont"
	"github.com/stubbedev/lys/ui/internal/uifont"
)

// EmbeddedFamily is the family of the text faces lys-ui embeds, which every
// host has.
const EmbeddedFamily = uifont.Family

// Face is one face lys-ui draws with: where it lies, its style, weight and
// stretch, and its file, which is opened when its Data is asked for.
type Face = sysfont.Face

// Installed is the font faces lys-ui draws with.
type Installed struct{}

// InterfaceFamilies are the names a document asks for the interface font of
// another system by.
var InterfaceFamilies = sysfont.InterfaceFamilies

// Family returns the faces of the named family, or of an installed one of
// the same metrics, and none where neither is installed. The generic keywords
// cursive and fantasy name the first installed family of their kind.
func (Installed) Family(name string) ([]Face, error) { return sysfont.FamilyFaces(name) }

// Fallback returns the face that draws cluster, one grapheme cluster, best,
// and false when no installed or embedded face has a glyph for its first
// character.
func (Installed) Fallback(cluster string) (Face, bool, error) { return sysfont.FallbackFace(cluster) }

// Class is the generic keyword (sans-serif, serif, monospace) of the kind of
// font the named family is, installed or not, and false for one unknown.
func (Installed) Class(family string) (generic string, ok bool) { return sysfont.Class(family) }

// Generic is the family the CSS generic keyword (sans-serif, serif,
// monospace) resolves to.
func (Installed) Generic(keyword string) (string, error) { return sysfont.GenericFamily(keyword) }

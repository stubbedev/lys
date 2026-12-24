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

// Family returns the faces of the named family, and none for a family that
// is not installed.
func (Installed) Family(name string) ([]Face, error) { return sysfont.FamilyFaces(name) }

// Fallback returns the face that draws cluster, one grapheme cluster, best,
// and false when no installed or embedded face has a glyph for its first
// character.
func (Installed) Fallback(cluster string) (Face, bool, error) { return sysfont.FallbackFace(cluster) }

// Generic is the family the CSS generic keyword (sans-serif, serif,
// monospace) resolves to.
func (Installed) Generic(keyword string) (string, error) { return sysfont.GenericFamily(keyword) }

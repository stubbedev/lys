// Package fontfiles hands out the font files lys-ui draws with, for a
// renderer that shapes text itself: lys-ui's embedded faces under their
// family names and the installed families, as the same matcher resolves
// them for widgets.
package fontfiles

import "github.com/stubbedev/lys/ui/internal/sysfont"

// Family returns the contents of the font files of the named family,
// one per file, and none for a family that is not installed.
func Family(name string) ([][]byte, error) { return sysfont.FamilyFiles(name) }

// Fallback returns the contents of a font file with a glyph for r, or
// nil when no installed or embedded face has one.
func Fallback(r rune) ([]byte, error) { return sysfont.FallbackFile(r) }

// Generic is the family the CSS generic keyword (sans-serif, serif,
// monospace) resolves to.
func Generic(keyword string) (string, error) { return sysfont.GenericFamily(keyword) }

package app

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/fontfiles"
)

// UnsharedFonts builds the UI and generic faces for a helper process that shares nothing with the shell.
func UnsharedFonts() ([]*render.Typeface, error) { return fontfiles.UnsharedFonts() }

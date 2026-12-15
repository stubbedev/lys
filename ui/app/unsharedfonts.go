package app

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/fontfiles"
)

func UnsharedFonts() ([]*render.Typeface, error) { return fontfiles.UnsharedFonts() }

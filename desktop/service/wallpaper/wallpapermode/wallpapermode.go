// Package wallpapermode is how a wallpaper is scaled to its output, and in
// which order wallpapers are cycled through: the words that the
// configuration, the wallpaper service and its D-Bus interface share.
package wallpapermode

import (
	"fmt"
	"slices"
	"strings"
)

// FitMode is how an image is scaled to its output.
//
// Image scaling mode.
type FitMode string

// Fit modes; Fill is the default.
const (
	// Scale to cover entire display, cropping excess.
	FitFill FitMode = "fill"
	// Scale to fit within display, letterboxing if needed.
	FitFit FitMode = "fit"
	// Display at original size, centered.
	FitCenter FitMode = "center"
	// Stretch to exactly fill, ignoring aspect ratio.
	FitStretch FitMode = "stretch"
)

// Values is every fit mode, in schema order.
func (FitMode) Values() []string {
	return []string{string(FitFill), string(FitFit), string(FitCenter), string(FitStretch)}
}

// UnmarshalText reads a fit mode.
func (m *FitMode) UnmarshalText(text []byte) error { return read(m, "the fit mode", text) }

// CyclingMode is the order images cycle in.
//
// Wallpaper cycling order.
type CyclingMode string

// Cycling modes; Sequential is the default.
const (
	// Alphabetical order.
	CyclingSequential CyclingMode = "sequential"
	// Random order.
	CyclingShuffle CyclingMode = "shuffle"
)

// Values is every cycling mode, in schema order.
func (CyclingMode) Values() []string {
	return []string{string(CyclingSequential), string(CyclingShuffle)}
}

// UnmarshalText reads a cycling mode.
func (m *CyclingMode) UnmarshalText(text []byte) error { return read(m, "the cycling order", text) }

type mode interface {
	~string
	Values() []string
}

func read[M mode](m *M, what string, text []byte) error {
	known := (*m).Values()
	if !slices.Contains(known, string(text)) {
		return fmt.Errorf("%s %q is not one of %s", what, text, strings.Join(known, ", "))
	}
	*m = M(text)
	return nil
}

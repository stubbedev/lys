package config

// LabelMode is when a bar module shows its label beside its icon.
//
// When a bar module shows its label beside its icon.
type LabelMode string

// Label modes.
const (
	// The label always shows beside the icon.
	LabelAlways LabelMode = "always"
	// The icon alone at rest; the label grows out beside it while the pointer is on the module.
	LabelHover LabelMode = "hover"
	// The icon alone; the label never shows.
	LabelNever LabelMode = "never"
)

func (LabelMode) variants() []string {
	return names(LabelAlways, LabelHover, LabelNever)
}

// labelModeOf is the mode a module's label-show switch means: shown
// always, or never.
func labelModeOf(show bool) LabelMode {
	if show {
		return LabelAlways
	}
	return LabelNever
}

// Shows reports whether the label shows with the pointer on the module
// (hovered) or not.
func (m LabelMode) Shows(hovered bool) bool {
	switch m {
	case LabelAlways:
		return true
	case LabelHover:
		return hovered
	}
	return false
}

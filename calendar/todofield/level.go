package todofield

import (
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// Level is how urgent a todo is, as it is chosen.
type Level uint8

const (
	None Level = iota
	High
	Medium
	Low
)

// Levels are the levels as they are listed, the most urgent first.
var Levels = [...]Level{High, Medium, Low, None}

// The priorities of RFC 5545, section 3.8.1.9.
var priorities = [...]int64{None: 0, High: 1, Medium: 5, Low: 9}

var tones = [...]string{None: css.DimLabel, High: css.Error, Medium: css.Warning, Low: css.DimLabel}

// levelNames are what the levels are remembered by.
var levelNames = []string{None: "none", High: "high", Medium: "medium", Low: "low"}

// MarshalText implements encoding.TextMarshaler.
func (l Level) MarshalText() ([]byte, error) { return remember.Text(l, levelNames, "a priority") }

// UnmarshalText implements encoding.TextUnmarshaler.
func (l *Level) UnmarshalText(text []byte) error {
	return remember.Parse(text, levelNames, "a priority", l)
}

// Said is l in words.
func (l Level) Said() string { return locale.T().Get("calendar-priority-" + levelNames[l]) }

// Tone is the class that l is told by.
func (l Level) Tone() string { return tones[l] }

// Icon is a flag in the tone of l.
func (l Level) Icon(cfg widgets.Metrics) *widget.Icon {
	icon := cfg.Icon(symbolic.Flag)
	icon.AddClass(l.Tone())
	return icon
}

// Priority is that of a todo as urgent as l: was where it is already.
func (l Level) Priority(was int64) int64 {
	if LevelOf(was) == l {
		return was
	}
	return priorities[l]
}

// LevelOf is the level of a priority.
func LevelOf(priority int64) Level {
	switch {
	case priority == 0:
		return None
	case priority < priorities[Medium]:
		return High
	case priority == priorities[Medium]:
		return Medium
	default:
		return Low
	}
}

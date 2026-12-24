package search

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// positionRows are how each window position shows: its title's message
// and its icon.
var positionRows = map[modes.WindowPosition]struct{ title, icon string }{
	modes.PositionLeftHalf:           {"launcher-position-left-half", symbolic.PanelLeft},
	modes.PositionRightHalf:          {"launcher-position-right-half", symbolic.PanelRight},
	modes.PositionTopHalf:            {"launcher-position-top-half", symbolic.PanelTop},
	modes.PositionBottomHalf:         {"launcher-position-bottom-half", symbolic.PanelBottom},
	modes.PositionTopLeftQuarter:     {"launcher-position-top-left-quarter", symbolic.LayoutGrid},
	modes.PositionTopRightQuarter:    {"launcher-position-top-right-quarter", symbolic.LayoutGrid},
	modes.PositionBottomLeftQuarter:  {"launcher-position-bottom-left-quarter", symbolic.LayoutGrid},
	modes.PositionBottomRightQuarter: {"launcher-position-bottom-right-quarter", symbolic.LayoutGrid},
	modes.PositionLeftThird:          {"launcher-position-left-third", symbolic.LayoutGrid},
	modes.PositionCenterThird:        {"launcher-position-center-third", symbolic.LayoutGrid},
	modes.PositionRightThird:         {"launcher-position-right-third", symbolic.LayoutGrid},
	modes.PositionLeftTwoThirds:      {"launcher-position-left-two-thirds", symbolic.LayoutGrid},
	modes.PositionRightTwoThirds:     {"launcher-position-right-two-thirds", symbolic.LayoutGrid},
	modes.PositionCenter:             {"launcher-position-center", symbolic.Square},
	modes.PositionAlmostMaximize:     {"launcher-position-almost-maximize", symbolic.AppWindow},
	modes.PositionMaximize:           {"launcher-position-maximize", symbolic.AppWindow},
	modes.PositionNextDisplay:        {"launcher-position-next-display", symbolic.Monitor},
	modes.PositionRestore:            {"launcher-position-restore", symbolic.Undo2},
}

// WindowPositions offers the positions the compositor puts the focused
// window at, from two typed letters: halves, quarters, thirds, the
// centre, almost and fully maximised, the next display, and back.
type WindowPositions struct {
	placer modes.WindowPlacer
}

// NewWindowPositions places through placer.
func NewWindowPositions(placer modes.WindowPlacer) *WindowPositions {
	return &WindowPositions{placer: placer}
}

// Spec implements Provider.
func (*WindowPositions) Spec() Spec { return Spec{Section: SectionPositions, MinQuery: 2} }

// Immediate implements Immediate: the positions are known without
// asking.
func (*WindowPositions) Immediate() {}

// Load implements Loader.
func (w *WindowPositions) Load(_ context.Context, publish func([]Entry)) {
	positions := w.placer.Positions()
	entries := make([]Entry, 0, len(positions))
	keywords := shelllocale.T("launcher-position-keywords")
	subtitle := shelllocale.T("launcher-position-subtitle")
	for _, p := range positions {
		row, ok := positionRows[p]
		if !ok {
			continue
		}
		key := "position:" + row.title
		entries = append(entries, Entry{
			ID: key, Learn: key, Title: shelllocale.T(row.title), Subtitle: subtitle, Keywords: keywords,
			Icon: launcher.IconName(row.icon), Data: p,
		})
	}
	publish(entries)
}

// Actions implements Provider: Move Window, saying so when no window has
// the focus to move.
func (w *WindowPositions) Actions(e Entry) []Action {
	p, ok := e.Data.(modes.WindowPosition)
	if !ok {
		return nil
	}
	return []Action{{Title: shelllocale.T("launcher-action-move-window"), Icon: positionRows[p].icon, Run: func(ctx context.Context) Outcome {
		err := w.placer.PlaceFocused(ctx, p)
		if errors.Is(err, modes.ErrNoFocusedWindow) {
			return Failed{Summary: shelllocale.T("launcher-position-no-window"), Err: err}
		}
		if err != nil {
			return failed(e.Title, err)
		}
		return Close{}
	}}}
}

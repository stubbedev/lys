package search

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/desktop/i18n"

	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// positionRows are how each window position shows: its title's message
// and its icon.
var positionRows = map[modes.WindowPosition]struct{ title, icon string }{
	modes.PositionLeftHalf:           {"launcher-position-left-half", "ld-panel-left-symbolic"},
	modes.PositionRightHalf:          {"launcher-position-right-half", "ld-panel-right-symbolic"},
	modes.PositionTopHalf:            {"launcher-position-top-half", "ld-panel-top-symbolic"},
	modes.PositionBottomHalf:         {"launcher-position-bottom-half", "ld-panel-bottom-symbolic"},
	modes.PositionTopLeftQuarter:     {"launcher-position-top-left-quarter", "ld-layout-grid-symbolic"},
	modes.PositionTopRightQuarter:    {"launcher-position-top-right-quarter", "ld-layout-grid-symbolic"},
	modes.PositionBottomLeftQuarter:  {"launcher-position-bottom-left-quarter", "ld-layout-grid-symbolic"},
	modes.PositionBottomRightQuarter: {"launcher-position-bottom-right-quarter", "ld-layout-grid-symbolic"},
	modes.PositionLeftThird:          {"launcher-position-left-third", "ld-layout-grid-symbolic"},
	modes.PositionCenterThird:        {"launcher-position-center-third", "ld-layout-grid-symbolic"},
	modes.PositionRightThird:         {"launcher-position-right-third", "ld-layout-grid-symbolic"},
	modes.PositionLeftTwoThirds:      {"launcher-position-left-two-thirds", "ld-layout-grid-symbolic"},
	modes.PositionRightTwoThirds:     {"launcher-position-right-two-thirds", "ld-layout-grid-symbolic"},
	modes.PositionCenter:             {"launcher-position-center", "ld-square-symbolic"},
	modes.PositionAlmostMaximize:     {"launcher-position-almost-maximize", "ld-app-window-symbolic"},
	modes.PositionMaximize:           {"launcher-position-maximize", "ld-app-window-symbolic"},
	modes.PositionNextDisplay:        {"launcher-position-next-display", "ld-monitor-symbolic"},
	modes.PositionRestore:            {"launcher-position-restore", "ld-undo-2-symbolic"},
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
	keywords := i18n.T("launcher-position-keywords")
	subtitle := i18n.T("launcher-position-subtitle")
	for _, p := range positions {
		row, ok := positionRows[p]
		if !ok {
			continue
		}
		key := "position:" + row.title
		entries = append(entries, Entry{
			ID: key, Learn: key, Title: i18n.T(row.title), Subtitle: subtitle, Keywords: keywords,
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
	return []Action{{Title: i18n.T("launcher-action-move-window"), Icon: positionRows[p].icon, Run: func(ctx context.Context) Outcome {
		err := w.placer.PlaceFocused(ctx, p)
		if errors.Is(err, modes.ErrNoFocusedWindow) {
			return Failed{Summary: i18n.T("launcher-position-no-window"), Err: err}
		}
		if err != nil {
			return failed(e.Title, err)
		}
		return Close{}
	}}}
}

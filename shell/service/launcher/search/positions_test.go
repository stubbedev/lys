package search

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// fakePlacer is a compositor placing the focused window, recording each
// position asked for; err fails every place.
type fakePlacer struct {
	offers []modes.WindowPosition
	placed []modes.WindowPosition
	err    error
}

func (f *fakePlacer) Positions() []modes.WindowPosition { return f.offers }

func (f *fakePlacer) PlaceFocused(_ context.Context, p modes.WindowPosition) error {
	if f.err != nil {
		return f.err
	}
	f.placed = append(f.placed, p)
	return nil
}

func TestWindowPositionsListWhatTheCompositorOffersAndPlaceTheFocusedWindow(t *testing.T) {
	f := &fakePlacer{offers: []modes.WindowPosition{modes.PositionLeftHalf, modes.PositionLeftThird, modes.PositionNextDisplay, modes.WindowPosition(200)}}
	p := NewWindowPositions(f)
	rows := loaded(t, p)
	want := []string{shelllocale.T("launcher-position-left-half"), shelllocale.T("launcher-position-left-third"), shelllocale.T("launcher-position-next-display")}
	if got := answerTitles(rows); !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q and no row for a position it cannot name", got, want)
	}
	closes(t, p.Actions(rows[1])[0].Run(context.Background()))
	if !slices.Equal(f.placed, []modes.WindowPosition{modes.PositionLeftThird}) {
		t.Errorf("placed %v, want the left third", f.placed)
	}
}

func TestWindowPositionsSayWhenNoWindowHasTheFocus(t *testing.T) {
	f := &fakePlacer{offers: []modes.WindowPosition{modes.PositionCenter}, err: modes.ErrNoFocusedWindow}
	p := NewWindowPositions(f)
	o, ok := p.Actions(loaded(t, p)[0])[0].Run(context.Background()).(Failed)
	if !ok || o.Summary != shelllocale.T("launcher-position-no-window") {
		t.Errorf("outcome %#v, want it said that no window has the focus", o)
	}
	f.err = errors.New("lys-wm: connection refused")
	if _, ok := p.Actions(loaded(t, p)[0])[0].Run(context.Background()).(Failed); !ok {
		t.Error("a compositor that failed closed the panel")
	}
	if len(f.placed) != 0 {
		t.Errorf("placed %v", f.placed)
	}
}

func TestACompositorWithoutPositionsOffersNoSource(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchWindowPositions}
	if root := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: noEnv, Now: time.Now}, t.TempDir()); len(root.Providers) != 0 {
		t.Errorf("a compositor that places nothing offered %d providers", len(root.Providers))
	}
	root := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: noEnv, Now: time.Now, Compositor: modes.Compositor{Positions: &fakePlacer{}}}, t.TempDir())
	if len(root.Providers) != 1 {
		t.Errorf("a compositor that places offered %d providers, want one", len(root.Providers))
	}
}

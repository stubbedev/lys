package launcher

import (
	"context"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcheripc"
)

func selectionOptions() launcheripc.SessionOptions {
	mode := SelectionMode
	return launcheripc.SessionOptions{Mode: &mode}
}

// -show selection opens the panel on what the primary selection holds,
// and Enter does the first thing its row offers.
func TestShowSelectionOpensThePanelOnTheSelection(t *testing.T) {
	h := newPanelHarness(t)
	h.cfg.Launcher.Search.Providers = append(h.cfg.Launcher.Search.Providers, config.SearchSelection)
	deps := h.s.d.Search
	h.s.d.Search = func() search.Deps {
		d := deps()
		d.Selection = func(context.Context) (search.Selected, error) {
			return search.SelectedText("https://example.org/x"), nil
		}
		return d
	}
	_, reply := h.open(selectionOptions(), false)
	h.until("the panel", func() bool { return h.s.panel != nil && h.s.panel.win != nil })
	p := h.s.panel
	h.until("the selection's rows", func() bool {
		return slices.Equal(p.rowTitles(), []string{shelllocale.T("launcher-clip-open-link"), "https://example.org/x"})
	})
	if p.frame.Title != shelllocale.T("launcher-selection-title") {
		t.Errorf("the level is titled %q", p.frame.Title)
	}
	h.key("Return")
	h.frame(reply)
	h.until("the link opened", func() bool { return slices.Contains(h.spawned, "open https://example.org/x") })
}

// With the selection source left out of the sources, -show selection
// says so rather than reading the selection.
func TestShowSelectionWithItsSourceOffSaysSo(t *testing.T) {
	h := newPanelHarness(t)
	read := 0
	deps := h.s.d.Search
	h.s.d.Search = func() search.Deps {
		d := deps()
		d.Selection = func(context.Context) (search.Selected, error) { read++; return search.SelectedText("x"), nil }
		return d
	}
	h.open(selectionOptions(), false)
	h.until("the panel", func() bool { return h.s.panel != nil && h.s.panel.win != nil })
	p := h.s.panel
	h.until("the message", func() bool { return p.frame.Message == shelllocale.T("launcher-selection-off") })
	if len(p.rowTitles()) != 0 || read != 0 {
		t.Errorf("rows %q, the selection read %d times", p.rowTitles(), read)
	}
}

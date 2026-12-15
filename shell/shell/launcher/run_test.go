package launcher

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"

	"github.com/stubbedev/lys/shell/internal/launcheripc"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

// runRowHarness is a panel harness with a link that asks for a query
// before it opens.
func runRowHarness(t *testing.T) *panelHarness {
	t.Helper()
	h := newPanelHarness(t)
	h.cfg.Launcher.Search.Quicklinks = append(h.cfg.Launcher.Search.Quicklinks, config.LauncherQuicklink{Name: "Gamma", URL: "https://gamma/?q={query}"})
	return h
}

// run opens a session running row.
func (h *panelHarness) run(row string) <-chan launcheripc.ServerFrame {
	h.t.Helper()
	_, reply := h.open(launcheripc.SessionOptions{Run: &row}, false)
	return reply
}

func TestARowRunByItsIDRunsWithoutThePanel(t *testing.T) {
	h := runRowHarness(t)
	reply := h.run(string(rowid.New(config.SearchLinks, "quicklink:Alpha Docs")))
	if f := h.frame(reply); f.Type != launcheripc.FrameResult || f.Code != 0 {
		t.Fatalf("frame %+v, want a result", f)
	}
	h.until("the link opened", func() bool { return slices.Equal(h.spawned, []string{"open https://alpha/"}) })
	if len(h.harness.windows) != 0 || h.s.panel != nil {
		t.Errorf("running a row that ends mapped %d windows", len(h.harness.windows))
	}
}

func TestARowThatAsksForMoreOpensThePanelOnIt(t *testing.T) {
	h := runRowHarness(t)
	reply := h.run(string(rowid.New(config.SearchLinks, "quicklink:Gamma")))
	h.until("the panel on the link's query", func() bool {
		p := h.s.panel
		return p != nil && p.win != nil && p.frame.Depth == 1 && p.frame.Title == "Gamma"
	})
	h.key("Escape")
	h.until("the root under it", func() bool { return h.s.panel != nil && h.s.panel.frame.Depth == 0 })
	h.key("Escape")
	if f := h.frame(reply); f.Type != launcheripc.FrameCancelled {
		t.Fatalf("frame %+v, want a cancel", f)
	}
}

func TestARowThatDoesNotRunSaysWhyAndShowsNothing(t *testing.T) {
	h := runRowHarness(t)
	for row, want := range map[string]launcheripc.NoRowReason{
		string(rowid.New(config.SearchLinks, "quicklink:Gone")): launcheripc.NoRowGone,
		string(rowid.New(config.SearchFiles, "/a")):             launcheripc.NoRowSourceOff,
		"links":            launcheripc.NoRowMalformed,
		"nosuch/quicklink": launcheripc.NoRowMalformed,
	} {
		f := h.frame(h.run(row))
		if f.Type != launcheripc.FrameNoRow || f.Reason != want || f.Code != 1 {
			t.Errorf("run %q: frame %+v, want no-row %s", row, f, want)
		}
	}
	if len(h.harness.windows) != 0 || len(h.spawned) != 0 {
		t.Errorf("rows that did not run mapped %d windows and ran %q", len(h.harness.windows), h.spawned)
	}
}

func TestARowThatAsksForMoreTakesTheScreenFromTheOpenPanel(t *testing.T) {
	h := runRowHarness(t)
	_, first := h.openPanel()
	h.run(string(rowid.New(config.SearchLinks, "quicklink:Gamma")))
	if f := h.frame(first); f.Type != launcheripc.FrameCancelled {
		t.Fatalf("the panel showing: frame %+v, want a cancel", f)
	}
	h.until("the panel on the link's query", func() bool {
		p := h.s.panel
		return p != nil && p.win != nil && p.frame.Title == "Gamma"
	})
}

func TestARunWhoseContextEndsIsCancelledNotARowThatDidNotRun(t *testing.T) {
	h := runRowHarness(t)
	for _, err := range []error{context.Canceled, context.DeadlineExceeded} {
		h.nextID++
		sess, reply := launcheripc.NewSession(h.nextID, launcheripc.SessionOptions{}, false, nil)
		h.s.ranRow(sess, h.cfg, nil, fmt.Errorf("run links/x: %w", err))
		if f := h.frame(reply); f.Type != launcheripc.FrameCancelled {
			t.Errorf("%v: frame %+v, want a cancel", err, f)
		}
	}
}

package launcher

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcherbus"
)

// answered is what call, made off the loop, comes to. The loop and its
// timers run meanwhile.
func answered[T any](h *panelHarness, call func(ctx context.Context) (T, error)) (T, error) {
	h.t.Helper()
	type answer struct {
		value T
		err   error
	}
	got := make(chan answer, 1)
	go func() {
		value, err := call(h.t.Context())
		got <- answer{value, err}
	}()
	var a answer
	h.until("the launcher to answer", func() bool {
		for _, tm := range h.timers {
			tm.fn()
		}
		h.timers = nil
		select {
		case a = <-got:
			return true
		default:
			return false
		}
	})
	return a.value, a.err
}

func (h *panelHarness) showedNothing() {
	h.t.Helper()
	if len(h.harness.windows) != 0 {
		h.t.Errorf("another program's call mapped %d windows", len(h.harness.windows))
	}
}

func TestAnotherProgramSearchesWithoutThePanel(t *testing.T) {
	h := runRowHarness(t)
	h.cfg.Launcher.Search.Providers = []config.LauncherSearchProvider{config.SearchCalculator, config.SearchLinks}
	links := search.SectionLinks.Title()
	alpha := []launcherbus.Row{
		{ID: "links/quicklink:Alpha Docs", Title: "Alpha Docs", Subtitle: "https://alpha/", Section: links},
		{ID: "links/quicklink:Alpha Issues", Title: "Alpha Issues", Subtitle: "https://alpha/issues", Section: links},
	}
	for _, c := range []struct {
		query string
		limit uint32
		want  []launcherbus.Row
	}{
		{"alpha", launcherbus.All, alpha},
		{"/links alpha", launcherbus.All, alpha},
		{"alpha", 1, alpha[:1]},
		{"alpha", 0, nil},
	} {
		rows, err := answered(h, func(ctx context.Context) ([]launcherbus.Row, error) {
			return h.s.Served().Search(ctx, c.query, c.limit)
		})
		if err != nil || !slices.Equal(rows, c.want) {
			t.Errorf("%q, %d rows: %+v, %v; want %+v", c.query, c.limit, rows, err, c.want)
		}
	}
	rows, err := answered(h, func(ctx context.Context) ([]launcherbus.Row, error) { return h.s.Served().Search(ctx, "1+1", 1) })
	if err != nil || len(rows) != 1 || rows[0].Title != "2" || rows[0].ID != "" || rows[0].Section != search.SectionAnswer.Title() {
		t.Errorf("a sum: %+v, %v; want its answer, which has no id", rows, err)
	}
	h.showedNothing()
}

func TestAnotherProgramRunsARowWithoutThePanel(t *testing.T) {
	h := runRowHarness(t)
	var typed []string
	h.s.d.Type = func(text string, _ int) error { typed = append(typed, text); return nil }
	link := rowid.New(config.SearchLinks, "quicklink:Alpha Docs")
	for _, c := range []struct {
		row  string
		want launcherbus.Did
		err  error
	}{
		{row: string(link), want: launcherbus.Closed},
		{row: link.URL(), want: launcherbus.Closed},
		{row: "links/snippet:Signature", want: launcherbus.Typed},
		{row: "links/quicklink:Gamma", err: dbusx.ErrUnavailable},
		{row: "links/quicklink:Gone", err: dbusx.ErrNotFound},
		{row: "files//a", err: dbusx.ErrNotFound},
		{row: "links", err: dbusx.ErrInvalidArgs},
		{row: "nosuch/x", err: dbusx.ErrInvalidArgs},
	} {
		got, err := answered(h, func(ctx context.Context) (launcherbus.Result, error) { return h.s.Served().Run(ctx, c.row) })
		if got.Did != c.want || !errors.Is(err, c.err) {
			t.Errorf("run %s = %+v, %v; want %q, %v", c.row, got, err, c.want, c.err)
		}
	}
	h.loop.pump()
	if !slices.Equal(h.spawned, []string{"open https://alpha/", "open https://alpha/"}) || !slices.Equal(typed, []string{"Yours\ntruly"}) {
		t.Errorf("opened %q and typed %q", h.spawned, typed)
	}
	h.showedNothing()
}

func TestWhatARowAsksIsDoneBeforeItIsSaidToBe(t *testing.T) {
	broken := errors.New("broken")
	left := 0
	level := &search.Level{Leave: func() { left++ }}
	for _, c := range []struct {
		name    string
		outcome search.Outcome
		did     string
		want    launcherbus.Result
		err     error
	}{
		{name: "close", outcome: search.Close{}, want: launcherbus.Result{Did: launcherbus.Closed}},
		{name: "copy", outcome: search.Copy{Text: "x"}, did: "copy x", want: launcherbus.Result{Did: launcherbus.Copied}},
		{name: "type", outcome: search.Type{Text: "x"}, did: "type x", want: launcherbus.Result{Did: launcherbus.Typed}},
		{name: "paste", outcome: search.Paste{}, did: "paste", want: launcherbus.Result{Did: launcherbus.Pasted}},
		{name: "stay", outcome: search.Stay{Message: "saved"}, want: launcherbus.Result{Did: launcherbus.Done, Message: "saved"}},
		{name: "reload", outcome: search.Reload{}, want: launcherbus.Result{Did: launcherbus.Done}},
		{name: "given up", outcome: nil, err: dbusx.ErrCancelled},
		{name: "cancel", outcome: search.Cancel{}, err: dbusx.ErrCancelled},
		{name: "failed", outcome: search.Failed{Summary: "Cannot", Err: broken}, err: broken},
		{name: "push", outcome: search.Push{Level: level}, err: dbusx.ErrUnavailable},
		{name: "replace", outcome: search.Replace{Level: level}, err: dbusx.ErrUnavailable},
		{name: "query", outcome: search.SetQuery{Text: "x"}, err: dbusx.ErrUnavailable},
		{name: "root query", outcome: search.RootQuery{Text: "x"}, err: dbusx.ErrUnavailable},
		{name: "narrow", outcome: search.Narrow{}, err: dbusx.ErrUnavailable},
		{name: "return", outcome: search.Return{}, err: dbusx.ErrUnavailable},
	} {
		for _, fails := range []error{nil, broken} {
			if fails != nil && c.did == "" {
				continue
			}
			h := newPanelHarness(t)
			did := ""
			h.s.d.Copy = func(text string) error { did = "copy " + text; return fails }
			h.s.d.Type = func(text string, _ int) error { did = "type " + text; return fails }
			h.s.d.Paste = func() error { did = "paste"; return fails }
			want, wantErr := c.want, c.err
			if fails != nil {
				want, wantErr = launcherbus.Result{}, fails
			}
			got, err := answered(h, func(ctx context.Context) (launcherbus.Result, error) {
				return served{h.s}.ran(ctx, "links/x", c.outcome)
			})
			if got != want || !errors.Is(err, wantErr) || did != c.did {
				t.Errorf("%s, failing with %v: %+v, %v after %q; want %+v, %v after %q", c.name, fails, got, err, did, want, wantErr, c.did)
			}
		}
	}
	if left != 2 {
		t.Errorf("left %d of the 2 levels no panel enters", left)
	}
	h := newPanelHarness(t)
	ran := false
	got, err := answered(h, func(ctx context.Context) (launcherbus.Result, error) {
		return served{h.s}.ran(ctx, "links/x", search.CloseThen{Run: func() { ran = true }})
	})
	if err != nil || got.Did != launcherbus.Closed || !ran {
		t.Errorf("close then: %+v, %v, ran %v", got, err, ran)
	}
}

func TestARunOutOfTimeIsNoCancelledRow(t *testing.T) {
	h := newPanelHarness(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (served{h.s}).ran(ctx, "links/x", nil); !errors.Is(err, context.Canceled) || errors.Is(err, dbusx.ErrCancelled) {
		t.Errorf("a run cut short: %v", err)
	}
}

func TestTheHistoryIsToldAndForgottenWithWhatWasLearned(t *testing.T) {
	h := newPanelHarness(t)
	path := filepath.Join(t.TempDir(), "history.db")
	opened := 0
	h.s.d.OpenHistory = func() (*engine.History, error) {
		opened++
		return engine.OpenHistoryAt(path, time.Now)
	}
	l := h.s.Served()
	if opened != 0 {
		t.Fatalf("serving the launcher opened its history %d times", opened)
	}
	past, err := engine.OpenHistoryAt(path, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	for i, app := range []string{"a.desktop", "b.desktop"} {
		if err := past.RecordAt("drun", app, int64(i+1), 25); err != nil {
			t.Fatal(err)
		}
	}
	if err := past.Close(); err != nil {
		t.Fatal(err)
	}
	learned, err := h.s.openFrecency()
	if err != nil {
		t.Fatal(err)
	}
	if err := learned.Record("app:a", "a"); err != nil {
		t.Fatal(err)
	}
	if got, err := l.History(t.Context(), "drun"); err != nil || !slices.Equal(got, []string{"b.desktop", "a.desktop"}) {
		t.Fatalf("history %q, %v", got, err)
	}
	if err := l.ClearHistory(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := l.History(t.Context(), "drun"); err != nil || len(got) != 0 || len(learned.Boosts()) != 0 {
		t.Errorf("cleared, it tells %q (%v) and ranks by %v", got, err, learned.Boosts())
	}
	broken := errors.New("broken")
	h.s.d.OpenHistory = func() (*engine.History, error) { return nil, broken }
	if _, err := l.History(t.Context(), "drun"); !errors.Is(err, broken) {
		t.Errorf("the history of a store that does not open: %v", err)
	}
	if err := l.ClearHistory(t.Context()); !errors.Is(err, broken) {
		t.Errorf("clearing a store that does not open: %v", err)
	}
}

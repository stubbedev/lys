package launcher

import (
	"context"
	"slices"
	"sync"
	"testing"

	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// levelSink records the levels a row's slider set.
type levelSink struct {
	mu  sync.Mutex
	set []float64
}

func (l *levelSink) Set(_ context.Context, percent float64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.set = append(l.set, percent)
	return nil
}

func (l *levelSink) levels() []float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.set)
}

// A row with a level shows it as a slider that sets it when dragged,
// and showing it sets nothing.
func TestARowsLevelIsASliderThatSetsIt(t *testing.T) {
	h := newPanelHarness(t)
	p, _ := h.openPanel()
	sink := &levelSink{}
	entry := &search.Entry{Title: "Volume 40%", Preview: engine.Preview{Level: &engine.PreviewLevel{Percent: 40, Set: sink.Set}}}
	p.v.showPreview(engine.PreviewContent{}, nil, entry)
	if p.v.pane.level == nil || !p.v.pane.level.Visible() || p.v.pane.level.Knob.Value() != 40 {
		t.Fatalf("slider %+v, want one shown at 40", p.v.pane.level)
	}
	if p.v.pane.summary.box.Visible() {
		t.Error("a row with a level fell back to its summary")
	}
	if got := sink.levels(); len(got) != 0 {
		t.Errorf("showing the level set %v", got)
	}
	p.v.pane.level.Knob.SetPressed(true)
	p.v.pane.level.Knob.SetValue(70)
	p.v.pane.level.Knob.SetPressed(false)
	h.until("the dragged level set", func() bool { return len(sink.levels()) > 0 })
	if got := sink.levels(); slices.ContainsFunc(got, func(v float64) bool { return v != 70 }) {
		t.Errorf("the drag set %v, want only 70", got)
	}
}

// A row without a level hides the slider another row showed.
func TestARowWithoutALevelHidesTheSlider(t *testing.T) {
	h := newPanelHarness(t)
	p, _ := h.openPanel()
	sink := &levelSink{}
	with := &search.Entry{Title: "Volume", Preview: engine.Preview{Level: &engine.PreviewLevel{Percent: 10, Set: sink.Set}}}
	without := &search.Entry{Title: "Firefox", Subtitle: "Web Browser"}
	p.v.showPreview(engine.PreviewContent{}, nil, with)
	p.v.showPreview(engine.PreviewContent{}, nil, without)
	if p.v.pane.level.Visible() {
		t.Error("the slider stayed for a row without a level")
	}
	if !p.v.pane.summary.box.Visible() {
		t.Error("the row without a level shows no summary")
	}
}

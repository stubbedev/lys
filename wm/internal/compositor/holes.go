package compositor

import "github.com/stubbedev/lys/wm/internal/render"

type holeRule uint8

const (
	hidingSkips holeRule = iota
	everySkip
)

type holeWatch struct {
	r     render.Renderer
	rule  holeRule
	from  uint64
	found bool
}

func watchHoles(r render.Renderer, rule holeRule) holeWatch {
	return holeWatch{r: r, rule: rule, from: r.Counts().Skipped}
}

func (w *holeWatch) covering(draw func()) {
	if w == nil {
		draw()
		return
	}
	before := w.r.Counts().Skipped
	draw()
	if w.r.Counts().Skipped != before {
		w.found = true
	}
}

func (w *holeWatch) withholds() bool {
	return w.found || w.rule == everySkip && w.r.Counts().Skipped != w.from
}

package settings

import (
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/idle/idlepolicy"
	"github.com/stubbedev/lys/lib/wallclock"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

type idleStage string

const (
	idleKeyboard  idleStage = "keyboard-backlight"
	idleDim       idleStage = "dim"
	idleLock      idleStage = "lock"
	idleScreenOff idleStage = "screen-off"
	idleSuspend   idleStage = "suspend"
)

var idleStages = []idleStage{idleKeyboard, idleDim, idleLock, idleScreenOff, idleSuspend}

type idleSource string

const (
	idleOnAC      idleSource = "ac"
	idleOnBattery idleSource = "battery"
)

var idleSources = []idleSource{idleOnAC, idleOnBattery}

func (s idleSource) icon() string {
	if s == idleOnBattery {
		return symbolic.Battery
	}
	return symbolic.PlugZap
}

func (s idleSource) name() string { return locale.T().Get("settings-idle-on-" + string(s)) }

func (s idleStage) path(source idleSource) string { return "idle." + string(s) + "." + string(source) }

func (s idleStage) name() string { return locale.T().Get("settings-section-idle-" + string(s)) }

var idlePrecedes = []struct{ first, then idleStage }{
	{idleDim, idleScreenOff},
	{idleDim, idleSuspend},
	{idleLock, idleSuspend},
	{idleScreenOff, idleSuspend},
}

type idleTime struct {
	after time.Duration
	never bool
}

func parseIdleTime(value string) (idleTime, error) {
	if value == config.IdleNever {
		return idleTime{never: true}, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil {
		return idleTime{}, fmt.Errorf("read the idle time %q: %w", value, err)
	}
	return idleTime{after: d}, nil
}

func idleOvertaken(times map[idleStage]idleTime, stage idleStage) (idleStage, bool) {
	own := times[stage]
	if own.never {
		return "", false
	}
	for _, p := range idlePrecedes {
		then := times[p.then]
		if p.first == stage && !then.never && own.after >= then.after {
			return p.then, true
		}
	}
	return "", false
}

func idleTimesOn(s store, source idleSource) (map[idleStage]idleTime, error) {
	times := make(map[idleStage]idleTime, len(idleStages))
	for _, stage := range idleStages {
		path := stage.path(source)
		t, err := idleTimeSlot(s.place(path)).get()
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		times[stage] = t
	}
	return times, nil
}

var idleChoices = []durationChoice{
	after(time.Minute), after(2 * time.Minute), after(5 * time.Minute), after(10 * time.Minute),
	after(15 * time.Minute), after(30 * time.Minute), after(time.Hour), zeroAs(never),
}

func idleTimeSlot(at valuePlace) slot[idleTime] {
	return mapped(slotOf[string](at), parseIdleTime, func(t idleTime) (string, error) {
		if t.never {
			return config.IdleNever, nil
		}
		return wallclock.FormatDuration(t.after), nil
	})
}

// idleMinutes is an idle time in minutes, Never as none.
func idleMinutes(s slot[idleTime]) slot[float64] {
	return mapped(s,
		func(t idleTime) (float64, error) { return t.after.Minutes(), nil },
		func(minutes float64) (idleTime, error) {
			return idleTime{never: minutes == 0, after: time.Duration(minutes * float64(time.Minute)).Round(time.Second)}, nil
		})
}

// newIdleTimes is an idle time's dropdown: the presets, Never and
// Custom…, whose minutes open in a popover from it.
func newIdleTimes(k *kit, s slot[idleTime]) *presetDropdown {
	presets := make([]preset[float64], len(idleChoices))
	for i, c := range idleChoices {
		presets[i] = preset[float64]{value: c.span.Minutes(), label: c.label}
	}
	least := idlepolicy.MinTimeout.Minutes()
	spec := presetSpec[float64]{
		presets: presets,
		unit:    customUnit{per: 1, digits: 1, unit: unitMinutes, least: least},
		bounds:  config.FieldMeta{Min: least, Max: idlepolicy.MaxTimeout.Minutes()},
	}
	return newPresetDropdown(k, idleMinutes(s), spec, func(m float64) string {
		return durationWords(time.Duration(m * float64(time.Minute)).Round(time.Second))
	})
}

// idleCell is one stage's time from one source: its dropdown over the
// line saying the stage never comes, a later one coming first, or that
// the times cannot be read. The line wraps at the dropdown's width and
// never widens the column, so a warning moves no dropdown.
type idleCell struct {
	onBox
	k      *kit
	stage  idleStage
	source idleSource
	times  *presetDropdown
	state  *inlineState
}

func newIdleCell(k *kit, be backend, stage idleStage, source idleSource) *idleCell {
	c := &idleCell{k: k, stage: stage, source: source}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.times = newIdleTimes(k, idleTimeSlot(be.place(stage.path(source))))
	c.times.SetAccessibleName(locale.T().Get("settings-idle-cell", i18n.Str("stage", stage.name()), i18n.Str("source", source.name())))
	c.state = k.inlineState()
	c.state.summary.SetMaxWidthChars(1)
	c.root.Append(c.times, false)
	c.root.Append(c.state.widget(), false)
	c.refresh()
	return c
}

func (c *idleCell) refresh() {
	c.times.refresh()
	c.showTimes(idleTimesOn(c.k.store, c.source))
}

// showTimes warns when the cell's stage comes after a later one in
// times, or says times could not be read, err why.
func (c *idleCell) showTimes(times map[idleStage]idleTime, err error) {
	t := locale.T()
	if err != nil {
		c.state.Error(t.Get("settings-idle-times-unreadable"), err, nil)
		return
	}
	then, overtaken := idleOvertaken(times, c.stage)
	if !overtaken {
		c.state.Clear()
		return
	}
	c.state.Error(t.Get("settings-idle-overtaken", i18n.Str("source", string(c.source)), i18n.Str("then", string(then))), nil, nil)
}

// idleTable is the stages down and the sources across: each stage's
// name in the column the dropdowns leave, wrapping or ending in an
// ellipsis there, and each source's column one dropdown wide under its
// heading, so every stage's dropdowns start at the x of the stage
// above whatever its name or value. A window too narrow for the
// columns stacks each stage's dropdowns under its name, captioned by
// their source.
type idleTable struct {
	onOwn[*foldTable]
	cells []*idleCell
}

func newIdleTable(k *kit, be backend) *idleTable {
	g := &idleTable{}
	g.setRoot(newFoldTable(len(idleSources), func(c int) aligned {
		head := gapBox(widget.Row)
		head.AppendAligned(k.icon(idleSources[c].icon()), false, widget.AlignCenter)
		head.AppendAligned(k.label(idleSources[c].name(), css.Caption, css.DimLabel), false, widget.AlignCenter)
		return head
	}, foldGaps{column: choiceCardGap * 2, row: choiceCardGap}, headsBeside), g)
	g.root.AddClass("cell-grid")
	for _, stage := range idleStages {
		cells := make([]aligned, len(idleSources))
		for c, source := range idleSources {
			cell := newIdleCell(k, be, stage, source)
			cells[c] = &cell.root
			g.cells = append(g.cells, cell)
		}
		g.root.addRow(rowHeading(k, stage.name()), cells)
	}
	k.whenBatteryKnown(g.showBattery)
	return g
}

func (g *idleTable) showBattery(present bool) {
	if present {
		return
	}
	g.root.removeColumn(slices.Index(idleSources, idleOnBattery))
	g.cells = slices.DeleteFunc(g.cells, func(c *idleCell) bool { return c.source == idleOnBattery })
}

func (g *idleTable) refresh() {
	for _, c := range g.cells {
		c.refresh()
	}
}

func idleTimesRow() rowSpec {
	paths := make([]string, 0, len(idleStages)*len(idleSources))
	for _, stage := range idleStages {
		for _, source := range idleSources {
			paths = append(paths, stage.path(source))
		}
	}
	return field(paths[0], withKey("settings-idle-times"), idleEnabled, func(r *rowSpec) {
		r.fullWidth = true
		r.also = paths[1:]
		r.composed = func(k *kit, be backend, _ config.FieldMeta) control { return newIdleTable(k, be) }
	})
}

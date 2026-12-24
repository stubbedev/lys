package search

import (
	"cmp"
	"context"
	"errors"
	"log"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// DisplayOutputs is the compositor's outputs as the Displays source
// reads and changes them: the view a change starts from, and the control
// that makes it. Mirrors and the primary output are in the view only
// where the compositor has them (lys-wm).
type DisplayOutputs interface {
	View(ctx context.Context) (outputs.View, error)
	Control() outputs.Control
}

var iconDisplay launcher.Icon = launcher.IconName(symbolic.Monitor)

// displayRotationKeys name the rotations a display is offered.
var displayRotationKeys = map[outputs.Transform]string{
	outputs.Normal:    "launcher-display-rotation-normal",
	outputs.Rotate90:  "launcher-display-rotation-90",
	outputs.Rotate180: "launcher-display-rotation-180",
	outputs.Rotate270: "launcher-display-rotation-270",
}

// errDisplayGone is a display no longer connected when its action runs.
var errDisplayGone = errors.New("the display is no longer connected")

// errDisplayChangeEnded is a change kept or reverted before the action
// asking for it ran.
var errDisplayChangeEnded = errors.New("the display change was already kept or reverted")

// Displays lists each output with its mode and scale, from two typed
// letters, and changes one: its scale, its rotation, on or off, and on
// lys-wm what it mirrors and whether it is primary. A change that would
// leave no output lit is refused, and every change applied waits to be
// kept, reverting on its own when it is not.
type Displays struct {
	outputs DisplayOutputs
	changes *DisplayChanges
}

// NewDisplays reads and changes outputs, each change counted down by
// changes.
func NewDisplays(outputs DisplayOutputs, changes *DisplayChanges) *Displays {
	return &Displays{outputs: outputs, changes: changes}
}

// Spec implements Provider.
func (*Displays) Spec() Spec { return Spec{Section: SectionDisplays, MinQuery: 2} }

// displayRow is a display's row: what it is now, and on lys-wm the lit
// outputs it can mirror.
type displayRow struct {
	name      string
	title     string
	on        bool
	mirrorOf  string
	primary   bool
	roles     bool
	scale     float64
	transform outputs.Transform
	sources   []string
}

// Load implements Loader: the outputs as they are as the panel opens,
// none where they cannot be read, which is logged unless the compositor
// has no output management to read them through.
func (d *Displays) Load(ctx context.Context, publish func([]Entry)) {
	v, err := d.outputs.View(ctx)
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, outputs.ErrNoOutputManagement) {
			log.Printf("launcher: displays: %v", err)
		}
		return
	}
	publish(displayEntries(v))
}

// displayEntries are v's outputs: each head, then each mirror lys-wm
// reports that output management leaves out. A head lys-wm says mirrors
// another is that mirror.
func displayEntries(v outputs.View) []Entry {
	roles := len(v.Outputs) > 0
	mirrorOf := map[string]string{}
	for _, o := range v.Outputs {
		if o.MirrorOf != "" {
			mirrorOf[o.Name] = o.MirrorOf
		}
	}
	var lit []string
	for _, h := range v.Heads {
		if h.Enabled && mirrorOf[h.Name] == "" {
			lit = append(lit, h.Name)
		}
	}
	out := make([]Entry, 0, len(v.Heads)+len(v.Outputs))
	for _, h := range v.Heads {
		r := displayRow{name: h.Name, title: headTitle(h), on: h.Enabled, mirrorOf: mirrorOf[h.Name], roles: roles, scale: h.Scale, transform: h.Transform}
		r.primary = slices.ContainsFunc(v.Outputs, func(o wmipc.Output) bool { return o.Name == h.Name && o.Primary })
		if roles && h.Enabled && r.mirrorOf == "" {
			r.sources = slices.DeleteFunc(slices.Clone(lit), func(n string) bool { return n == h.Name })
		}
		mode, _ := h.CurrentMode()
		out = append(out, displayEntry(r, mode))
	}
	for _, o := range v.Outputs {
		if o.MirrorOf == "" || slices.ContainsFunc(v.Heads, func(h outputs.Head) bool { return h.Name == o.Name }) {
			continue
		}
		r := displayRow{name: o.Name, title: cmp.Or(o.Description, o.Name), on: true, mirrorOf: o.MirrorOf, roles: true, scale: o.Scale}
		out = append(out, displayEntry(r, outputs.Mode{Width: o.Mode.Width, Height: o.Mode.Height, RefreshMHz: int(o.Mode.RefreshMHz)}))
	}
	return out
}

// headTitle is how a head is named: its make and model, else what it
// describes itself as, else its connector.
func headTitle(h outputs.Head) string {
	return cmp.Or(strings.TrimSpace(h.Make+" "+h.Model), h.Description, h.Name)
}

// displayEntry is r's row, mode its current mode.
func displayEntry(r displayRow, mode outputs.Mode) Entry {
	says := []string{r.name}
	switch {
	case r.mirrorOf != "":
		says = append(says, shelllocale.T("launcher-display-mirrors", i18n.Str("output", r.mirrorOf)))
	case !r.on:
		says = append(says, shelllocale.T("launcher-display-off"))
	default:
		says = append(says, displayMode(mode), displayScale(r.scale))
	}
	if r.primary {
		says = append(says, shelllocale.T("launcher-display-primary"))
	}
	e := Entry{
		ID: "display:" + r.name, Learn: "display:" + r.name, Title: r.title, Subtitle: i18n.Detail(says...),
		Keywords: "display monitor screen output resolution scale rotate mirror primary " + r.name, Icon: iconDisplay, Data: r,
	}
	if r.on && r.mirrorOf == "" {
		e.Preview = launcher.Preview{Facts: []launcher.PreviewFact{
			{Label: shelllocale.T("launcher-display-fact-output"), Value: r.name},
			{Label: shelllocale.T("launcher-display-fact-mode"), Value: displayMode(mode)},
			{Label: shelllocale.T("launcher-display-fact-scale"), Value: displayScale(r.scale)},
			{Label: shelllocale.T("launcher-display-fact-rotation"), Value: displayRotation(r.transform)},
		}}
	}
	return e
}

func displayMode(m outputs.Mode) string {
	return shelllocale.T("launcher-display-mode", i18n.Int("width", int64(m.Width)), i18n.Int("height", int64(m.Height)),
		i18n.Int("hz", int64(math.Round(float64(m.RefreshMHz)/1000))))
}

func displayScale(scale float64) string {
	return shelllocale.T("launcher-display-scale", i18n.Int("percent", int64(math.Round(scale*100))))
}

// displayRotation names t, which a flip leaves unnamed: none of the
// rotations offered.
func displayRotation(t outputs.Transform) string {
	if key, ok := displayRotationKeys[t]; ok {
		return shelllocale.T(key)
	}
	return shelllocale.T("launcher-display-rotation-flipped")
}

// Actions implements Provider: a mirror stops mirroring; an output off
// turns on; one on is scaled, rotated, mirrors another or becomes
// primary on lys-wm, or turns off.
func (d *Displays) Actions(e Entry) []Action {
	r, ok := e.Data.(displayRow)
	if !ok {
		return nil
	}
	if r.mirrorOf != "" {
		return []Action{d.change(r, shelllocale.T("launcher-action-stop-mirroring"), symbolic.Close, func(c outputs.Control, v outputs.View) (outputs.Undo, error) {
			return c.Unmirror(v, r.name)
		})}
	}
	if !r.on {
		return []Action{d.edit(r, shelllocale.T("launcher-action-turn-on-display"), symbolic.Power, outputs.TurnOn())}
	}
	out := []Action{d.scales(r), d.rotations(r)}
	if len(r.sources) > 0 {
		out = append(out, d.mirrors(r))
	}
	if r.roles && !r.primary {
		out = append(out, d.change(r, shelllocale.T("launcher-action-make-primary"), symbolic.Flag, func(c outputs.Control, v outputs.View) (outputs.Undo, error) {
			return c.MakePrimary(v, r.name)
		}))
	}
	return append(out, d.edit(r, shelllocale.T("launcher-action-turn-off-display"), symbolic.Power, outputs.TurnOff()))
}

// edit is title, making edit to r's head.
func (d *Displays) edit(r displayRow, title, icon string, edit outputs.Edit) Action {
	return d.change(r, title, icon, func(c outputs.Control, v outputs.View) (outputs.Undo, error) {
		return c.Edit(v, r.name, edit)
	})
}

// change is title, making the change do to r: one that leaves no
// output lit is refused, and one applied shows its countdown.
func (d *Displays) change(r displayRow, title, icon string, do displayChangeFunc) Action {
	return Action{Title: title, Icon: icon, Run: func(ctx context.Context) Outcome {
		return d.apply(ctx, r, title, do, func(l *Level) Outcome { return Push{Level: l} })
	}}
}

// displayChangeFunc makes one change to the outputs as v finds them,
// returning what puts it back.
type displayChangeFunc func(c outputs.Control, v outputs.View) (outputs.Undo, error)

// apply makes the change do to r, titled title, and shows its
// countdown through show: a change still waiting to be kept is shown
// instead, so one change waits at a time.
func (d *Displays) apply(ctx context.Context, r displayRow, title string, do displayChangeFunc, show func(*Level) Outcome) Outcome {
	if waiting := d.changes.waiting(); waiting != nil {
		return show(waiting.level())
	}
	v, err := d.outputs.View(ctx)
	if err != nil {
		return failed(title, err)
	}
	if !slices.ContainsFunc(v.Heads, func(h outputs.Head) bool { return h.Name == r.name }) &&
		!slices.ContainsFunc(v.Outputs, func(o wmipc.Output) bool { return o.Name == r.name }) {
		return Failed{Summary: shelllocale.T("launcher-display-gone", i18n.Str("display", r.title)), Err: errDisplayGone}
	}
	undo, err := do(d.outputs.Control(), v)
	if errors.Is(err, wmipc.ErrNoOutputLit) {
		return Failed{Summary: shelllocale.T("launcher-display-none-lit"), Err: err}
	}
	if errors.Is(err, outputs.ErrOff) {
		return Failed{Summary: shelllocale.T("launcher-display-now-off", i18n.Str("display", r.title)), Err: err}
	}
	if err != nil {
		return failed(title, err)
	}
	return show(d.changes.start(title, undo).level())
}

// picker is title: a level of choices, each applying its change in
// place of the picker.
func (d *Displays) picker(r displayRow, title, icon string, choices []displayChoice) Action {
	return Action{Title: title, Icon: icon, Run: func(context.Context) Outcome {
		entries := make([]Entry, len(choices))
		for i, c := range choices {
			e := Entry{ID: strconv.Itoa(i), Title: c.title, Icon: iconDisplay, Data: Action{Title: c.title, Icon: icon, Run: func(ctx context.Context) Outcome {
				return d.apply(ctx, r, c.title, c.do, func(l *Level) Outcome { return Replace{Level: l} })
			}}}
			if c.current {
				e.Hint = shelllocale.T("launcher-current")
			}
			entries[i] = e
		}
		return Push{Level: &Level{Title: r.title, Placeholder: title, Providers: []Provider{&fixedProvider{entries: entries}}}}
	}}
}

// displayChoice is one row of a picker: what it says, whether it is
// what the display has now, and the change it makes.
type displayChoice struct {
	title   string
	current bool
	do      displayChangeFunc
}

func (d *Displays) scales(r displayRow) Action {
	choices := make([]displayChoice, len(outputs.ScalePresets))
	for i, s := range outputs.ScalePresets {
		choices[i] = displayChoice{title: displayScale(s), current: s == r.scale, do: editing(r.name, outputs.Scale(s))}
	}
	return d.picker(r, shelllocale.T("launcher-action-display-scale"), symbolic.Scale, choices)
}

func (d *Displays) rotations(r displayRow) Action {
	choices := make([]displayChoice, len(outputs.Rotations))
	for i, t := range outputs.Rotations {
		choices[i] = displayChoice{title: displayRotation(t), current: t == r.transform, do: editing(r.name, outputs.Rotate(t))}
	}
	return d.picker(r, shelllocale.T("launcher-action-display-rotate"), symbolic.RotateCcw, choices)
}

func (d *Displays) mirrors(r displayRow) Action {
	choices := make([]displayChoice, len(r.sources))
	for i, source := range r.sources {
		choices[i] = displayChoice{title: shelllocale.T("launcher-display-mirror-of", i18n.Str("output", source)), do: func(c outputs.Control, v outputs.View) (outputs.Undo, error) {
			return c.Mirror(v, r.name, source)
		}}
	}
	return d.picker(r, shelllocale.T("launcher-action-display-mirror"), symbolic.Copy, choices)
}

// editing is the change making edit to the head named name.
func editing(name string, edit outputs.Edit) displayChangeFunc {
	return func(c outputs.Control, v outputs.View) (outputs.Undo, error) { return c.Edit(v, name, edit) }
}

// DisplayChanges is the display change waiting to be kept, across
// sessions: one at a time, each reverted on its own once
// outputs.RevertAfter passes unless it is kept first, whether or not
// the panel is still open.
type DisplayChanges struct {
	clock outputs.Clock

	mu      sync.Mutex
	pending *displayChange
}

// NewDisplayChanges counts changes down by clock.
func NewDisplayChanges(clock outputs.Clock) *DisplayChanges {
	return &DisplayChanges{clock: clock}
}

// waiting is the change waiting to be kept, nil for none.
func (c *DisplayChanges) waiting() *displayChange {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending != nil && c.pending.state().end != changeWaiting {
		c.pending = nil
	}
	return c.pending
}

// start counts down the change titled title, which undo puts back.
func (c *DisplayChanges) start(title string, undo outputs.Undo) *displayChange {
	ch := &displayChange{title: title, undo: undo, ticks: feed.NewTick()}
	ch.serial.Lock()
	ch.conf = outputs.Countdown{Clock: c.clock, Invoke: ch.invoke, Show: ch.show, Revert: ch.revert}.Start()
	ch.serial.Unlock()
	c.mu.Lock()
	c.pending = ch
	c.mu.Unlock()
	return ch
}

// changeEnd is how a display change ended.
type changeEnd uint8

const (
	changeWaiting changeEnd = iota
	changeKept
	changeReverted
)

// displayChange is one change waiting to be kept. Its confirmation runs
// under serial, one call at a time, whichever goroutine asks; what it
// shows is read under mu, and ticks tells it changed.
type displayChange struct {
	title string
	undo  outputs.Undo
	ticks *feed.Tick

	serial sync.Mutex
	conf   *outputs.Confirmation

	mu  sync.Mutex
	now displayChangeState
}

// displayChangeState is a change's seconds left, how it ended, and why
// its revert failed.
type displayChangeState struct {
	left int64
	end  changeEnd
	err  error
}

func (ch *displayChange) invoke(fn func()) {
	ch.serial.Lock()
	defer ch.serial.Unlock()
	fn()
}

func (ch *displayChange) set(fn func(*displayChangeState)) {
	ch.mu.Lock()
	fn(&ch.now)
	ch.mu.Unlock()
	feed.Notify(ch.ticks)
}

func (ch *displayChange) state() displayChangeState {
	ch.mu.Lock()
	defer ch.mu.Unlock()
	return ch.now
}

func (ch *displayChange) show(left int64) { ch.set(func(s *displayChangeState) { s.left = left }) }

// revert puts the change back, the confirmation's own or asked for.
func (ch *displayChange) revert() {
	err := ch.undo()
	if err != nil {
		log.Printf("launcher: revert %s: %v", ch.title, err)
	}
	ch.set(func(s *displayChangeState) { s.end, s.err = changeReverted, err })
}

// keep keeps the change, false when it had already ended.
func (ch *displayChange) keep() bool {
	kept := false
	ch.invoke(func() { kept = ch.conf.Keep() })
	if kept {
		ch.set(func(s *displayChangeState) { s.end = changeKept })
	}
	return kept
}

// revertNow reverts the change at once, false when it had already ended.
func (ch *displayChange) revertNow() bool {
	reverted := false
	ch.invoke(func() { reverted = ch.conf.Revert() })
	return reverted
}

// level is the change's countdown: Keep and Revert while it waits.
func (ch *displayChange) level() *Level {
	return &Level{Title: ch.title, Placeholder: shelllocale.T("launcher-display-keep-placeholder"), Providers: []Provider{&displayCountdown{change: ch}}}
}

// displayCountdown is the rows of a change waiting to be kept, shown
// again each second, and what it ended as once it has.
type displayCountdown struct{ change *displayChange }

// displayVerdict is a countdown row: keep the change, or revert it.
type displayVerdict struct{ keep bool }

// Spec implements Provider.
func (*displayCountdown) Spec() Spec { return Spec{Section: SectionNone} }

// Immediate implements Immediate: the rows are in memory.
func (*displayCountdown) Immediate() {}

// Load implements Loader: the rows as the countdown stands, again at
// each change of it, until the change ends or the level does.
func (p *displayCountdown) Load(ctx context.Context, publish func([]Entry)) {
	ticks, stop := p.change.ticks.Subscribe()
	defer stop()
	for {
		s := p.change.state()
		publish(p.rows(s))
		if s.end != changeWaiting {
			return
		}
		select {
		case <-ctx.Done():
			return
		case _, open := <-ticks:
			if !open {
				return
			}
		}
	}
}

func (p *displayCountdown) rows(s displayChangeState) []Entry {
	switch s.end {
	case changeKept:
		says := shelllocale.T("launcher-display-kept")
		return []Entry{{ID: "display:ended", Title: says, Icon: iconDisplay, Data: rangeNote{says: says}}}
	case changeReverted:
		says := shelllocale.T("launcher-display-reverted")
		if s.err != nil {
			says = shelllocale.T("launcher-display-revert-failed")
		}
		return []Entry{{ID: "display:ended", Title: says, Icon: iconDisplay, Data: rangeNote{says: says}}}
	}
	return []Entry{
		{ID: "display:keep", Title: shelllocale.T("launcher-action-keep-display"), Subtitle: shelllocale.T("launcher-display-reverts-in", i18n.Int("seconds", s.left)), Icon: iconDisplay, Data: displayVerdict{keep: true}},
		{ID: "display:revert", Title: shelllocale.T("launcher-action-revert-display"), Icon: iconDisplay, Data: displayVerdict{}},
	}
}

// Actions implements Provider: keep or revert the change while it
// waits, and back to the list once it has ended.
func (p *displayCountdown) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case displayVerdict:
		if d.keep {
			return []Action{{Title: e.Title, Icon: symbolic.Check, Run: func(context.Context) Outcome {
				if !p.change.keep() {
					return p.ended()
				}
				return Return{}
			}}}
		}
		return []Action{{Title: e.Title, Icon: symbolic.Undo2, Run: func(context.Context) Outcome {
			if !p.change.revertNow() {
				return p.ended()
			}
			if err := p.change.state().err; err != nil {
				return Failed{Summary: shelllocale.T("launcher-display-revert-failed"), Err: err}
			}
			return Return{}
		}}}
	case rangeNote:
		return []Action{{Title: d.says, Icon: symbolic.Monitor, Run: func(context.Context) Outcome { return Return{} }}}
	}
	return nil
}

// ended says the change had already been kept or reverted.
func (p *displayCountdown) ended() Outcome {
	if p.change.state().end == changeKept {
		return Failed{Summary: shelllocale.T("launcher-display-kept"), Err: errDisplayChangeEnded}
	}
	return Failed{Summary: shelllocale.T("launcher-display-reverted"), Err: errDisplayChangeEnded}
}

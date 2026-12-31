package bar

import (
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/baripc"
	"github.com/stubbedev/lys/ui/app"
)

// surfaceSet tracks each output's surface of one kind, a bar or a dock,
// built from a per-output layout L, for config reloads and, for the bars,
// Bar1's Hide, Show and Toggle. lys-ui cannot unmap a layer surface, so hiding
// closes the layer and showing builds a fresh one with open.
type surfaceSet[L any] struct {
	open  func(*app.Output, L) (surfaceLayer[L], error)
	await awaitFirstFrame
	order []string
	bars  map[string]*surfaceEntry[L]
	// publish hears outputs() after each plug, unplug, reload and change of
	// what is hidden; nil until publishTo.
	publish func([]baripc.Output)
}

// surfaceLayer is the part of a layer window the set drives.
type surfaceLayer[L any] interface {
	Close()
	// Rebuild refills the open bar from layout and the current config
	// on its own surface; an error means the surface refused the
	// change.
	Rebuild(layout L) error
}

type surfaceEntry[L any] struct {
	output *app.Output
	layout L
	// shows is whether the layout gives the output a bar; hidden is
	// whether that bar was hidden. The layer is open exactly when shows and
	// not hidden, once the output's wallpaper is ready.
	shows, hidden, ready bool
	cancelWait           func()
	layer                surfaceLayer[L]
}

type awaitFirstFrame func(out *app.Output, done func()) (cancel func())

func noWallpaper(_ *app.Output, done func()) func() {
	done()
	return func() {}
}

func newSurfaceSet[L any](open func(*app.Output, L) (surfaceLayer[L], error), await awaitFirstFrame) *surfaceSet[L] {
	return &surfaceSet[L]{open: open, await: await, bars: map[string]*surfaceEntry[L]{}}
}

// connectors names the outputs whose layout gives them a bar, in
// creation order.
func (b *surfaceSet[L]) connectors() []string {
	var out []string
	for _, name := range b.order {
		if b.bars[name].shows {
			out = append(out, name)
		}
	}
	return out
}

// outputs is connectors with whether each one's bar is hidden.
func (b *surfaceSet[L]) outputs() []baripc.Output {
	names := b.connectors()
	out := make([]baripc.Output, len(names))
	for i, name := range names {
		out[i] = baripc.Output{Name: name, Hidden: b.bars[name].hidden}
	}
	return out
}

// publishTo hands publish the outputs now and after every later change of
// them. It runs on the loop goroutine, as the changes do.
func (b *surfaceSet[L]) publishTo(publish func([]baripc.Output)) {
	b.publish = publish
	b.published()
}

func (b *surfaceSet[L]) published() {
	if b.publish != nil {
		b.publish(b.outputs())
	}
}

// find fails for an output without a bar; "" is every output.
func (b *surfaceSet[L]) find(output string) error {
	if entry, ok := b.bars[output]; output != "" && (!ok || !entry.shows) {
		return dbusx.ErrNotFound.Errorf("no output %q has a bar", output)
	}
	return nil
}

// setHidden closes the bars that hidden says are to be hidden, and reopens
// the others, on output or, for "", on every one. It runs on the loop
// goroutine.
func (b *surfaceSet[L]) setHidden(output string, hidden func(was bool) bool) error {
	if err := b.find(output); err != nil {
		return err
	}
	for _, name := range b.connectors() {
		if output != "" && name != output {
			continue
		}
		entry := b.bars[name]
		entry.hidden = hidden(entry.hidden)
		b.sync(name, entry)
	}
	b.published()
	return nil
}

func (b *surfaceSet[L]) hide(output string) error {
	return b.setHidden(output, func(bool) bool { return true })
}

func (b *surfaceSet[L]) show(output string) error {
	return b.setHidden(output, func(bool) bool { return false })
}

// toggle hides output's bar or shows it again. "" shows every bar when one
// is hidden and hides them all when none is.
func (b *surfaceSet[L]) toggle(output string) error {
	if output != "" {
		return b.setHidden(output, func(was bool) bool { return !was })
	}
	if slices.ContainsFunc(b.outputs(), func(o baripc.Output) bool { return o.Hidden }) {
		return b.show(output)
	}
	return b.hide(output)
}

// reload rebuilds every bar from layoutFor (a config reload): an open
// bar that stays rebuilds on its own surface, and outputs the new
// layout shows or hides follow it. A surface that refuses the rebuild
// is closed and opened afresh. A hidden bar stays hidden, until its
// output has none.
func (b *surfaceSet[L]) reload(layoutFor func(connector string) (L, bool)) {
	for _, name := range b.order {
		entry := b.bars[name]
		entry.layout, entry.shows = layoutFor(name)
		entry.hidden = entry.hidden && entry.shows
		if entry.layer != nil && entry.shows && !entry.hidden {
			if err := entry.layer.Rebuild(entry.layout); err != nil {
				log.Printf("bar %s: rebuild: %v; reopening it", name, err)
				entry.layer.Close()
				entry.layer = nil
			}
		}
		b.sync(name, entry)
	}
	b.published()
}

// sync opens or closes the entry's layer to match shows, hidden and ready.
func (b *surfaceSet[L]) sync(name string, entry *surfaceEntry[L]) {
	want := entry.shows && !entry.hidden && entry.ready
	switch {
	case !want && entry.layer != nil:
		entry.layer.Close()
		entry.layer = nil
	case want && entry.layer == nil:
		layer, err := b.open(entry.output, entry.layout)
		if err != nil {
			log.Printf("bar %s: show: %v", name, err)
			return
		}
		entry.layer = layer
	}
}

// plug registers a hotplugged output once its connector name is known
// (SyncMonitors) and opens its bar when the layout shows one. An
// output already registered under its name is left alone; one that
// was renamed is moved.
func (b *surfaceSet[L]) plug(output *app.Output, layout L, shows bool) {
	for name, entry := range b.bars {
		if entry.output == output && name != output.Name {
			b.drop(name)
		}
	}
	if entry, ok := b.bars[output.Name]; ok {
		if entry.output == output {
			return
		}
		b.drop(output.Name)
	}
	entry := &surfaceEntry[L]{output: output, layout: layout, shows: shows}
	b.order = append(b.order, output.Name)
	b.bars[output.Name] = entry
	entry.cancelWait = b.await(output, func() {
		entry.ready = true
		b.sync(output.Name, entry)
	})
	b.published()
}

// unplug closes an unplugged output's bar and forgets it.
func (b *surfaceSet[L]) unplug(output *app.Output) {
	for name, entry := range b.bars {
		if entry.output == output {
			b.drop(name)
		}
	}
	b.published()
}

func (b *surfaceSet[L]) close() {
	for _, name := range slices.Clone(b.order) {
		b.drop(name)
	}
	b.published()
}

func (b *surfaceSet[L]) drop(name string) {
	entry := b.bars[name]
	entry.cancelWait()
	if entry.layer != nil {
		entry.layer.Close()
	}
	delete(b.bars, name)
	b.order = slices.DeleteFunc(b.order, func(n string) bool { return n == name })
}

// followOutputs gives every named output of sess its bar from
// layoutFor, the startup outputs and each one plugged or renamed later;
// unplugged runs once an unplugged output's bar
// is gone. The returned stop ends the watch. It runs on the loop
// goroutine.
func (b *surfaceSet[L]) followOutputs(sess outputSource, layoutFor func(connector string) (L, bool), unplugged func(*app.Output)) (stop func()) {
	plug := func(output *app.Output) {
		if output.Name == "" {
			return
		}
		layout, show := layoutFor(output.Name)
		b.plug(output, layout, show)
	}
	for _, output := range sess.Outputs() {
		plug(output)
	}
	stopIdentity := sess.WatchOutputIdentity(plug)
	stopOutputs := sess.WatchOutputs(nil, func(output *app.Output) {
		b.unplug(output)
		unplugged(output)
	})
	return func() {
		stopOutputs()
		stopIdentity()
	}
}

// outputSource is the part of the Wayland session followOutputs reads.
type outputSource interface {
	Outputs() []*app.Output
	WatchOutputIdentity(fn func(*app.Output)) (stop func())
	WatchOutputs(added, removed func(*app.Output)) (stop func())
}

// followConnectors tells the connector names of sess's outputs, now and
// after each output that is plugged, renamed or unplugged, on the loop
// goroutine.
func followConnectors(sess outputSource, tell func([]string)) (stop func()) {
	changed := func(*app.Output) {
		outputs := sess.Outputs()
		names := make([]string, 0, len(outputs))
		for _, output := range outputs {
			if output.Name != "" {
				names = append(names, output.Name)
			}
		}
		tell(names)
	}
	changed(nil)
	stopIdentity := sess.WatchOutputIdentity(changed)
	stopOutputs := sess.WatchOutputs(nil, changed)
	return func() {
		stopOutputs()
		stopIdentity()
	}
}

func logOutputWait(sess outputSource) (stop func()) {
	waiting := false
	check := func() {
		none := len(sess.Outputs()) == 0
		switch {
		case none && !waiting:
			log.Print("bar: the compositor has no output; the bar, wallpaper and OSD wait for one")
		case !none && waiting:
			log.Print("bar: an output appeared; the bar, wallpaper and OSD return")
		}
		waiting = none
	}
	check()
	return sess.WatchOutputs(func(*app.Output) { check() }, func(*app.Output) { check() })
}

// restyler is a surface that takes a config's styling in place.
type restyler interface{ Restyle(cfg *config.Config) }

// restyle restyles every open surface that can be, in place.
func (b *surfaceSet[L]) restyle(cfg *config.Config) {
	for _, name := range b.order {
		if r, ok := b.bars[name].layer.(restyler); ok {
			r.Restyle(cfg)
		}
	}
}

// renewer is a surface that builds some of its modules again in place.
type renewer interface {
	Renew(modules []config.BarModule)
}

// renew has every open surface build the modules named again.
func (b *surfaceSet[L]) renew(modules []config.BarModule) {
	for _, name := range b.order {
		if r, ok := b.bars[name].layer.(renewer); ok {
			r.Renew(modules)
		}
	}
}

// peeker is a surface that can show itself for a while.
type peeker interface{ peek(d time.Duration) }

// peek reveals output's bar ("" every bar) for d, where it auto-hides.
func (b *surfaceSet[L]) peek(output string, d time.Duration) error {
	if err := b.find(output); err != nil {
		return err
	}
	for _, name := range b.order {
		if output != "" && name != output {
			continue
		}
		if p, ok := b.bars[name].layer.(peeker); ok {
			p.peek(d)
		}
	}
	return nil
}

// loopAnswerTimeout bounds how long a call from the bus waits for the
// loop.
const loopAnswerTimeout = 2 * time.Second

// answerOnLoop runs fn on the loop and returns its error, failing with
// what was asked once the loop leaves it unanswered for
// loopAnswerTimeout.
func answerOnLoop(loop eventLoop, what string, fn func() error) error {
	done := make(chan error, 1)
	loop.Invoke(func() { done <- fn() })
	select {
	case err := <-done:
		return err
	case <-time.After(loopAnswerTimeout):
		return fmt.Errorf("%s: the shell did not answer in %v", what, loopAnswerTimeout)
	}
}

// keyboardWalker is a surface that can be handed the keyboard.
type keyboardWalker interface{ walkKeyboard() error }

// walk hands output's bar the keyboard; "" picks the bar on preferred,
// the focused output, or else the first bar.
func (b *surfaceSet[L]) walk(output, preferred string) error {
	if err := b.find(output); err != nil {
		return err
	}
	target := output
	if target == "" {
		target = preferred
		if e, ok := b.bars[target]; !ok || e.layer == nil {
			target = b.firstOpen()
		}
	}
	e, ok := b.bars[target]
	if !ok || e.layer == nil {
		if output == "" {
			return dbusx.ErrUnavailable.Errorf("no bar is open")
		}
		return dbusx.ErrUnavailable.Errorf("no bar is open on %s", output)
	}
	w, ok := e.layer.(keyboardWalker)
	if !ok {
		return fmt.Errorf("the surface on %s takes no keyboard", target)
	}
	return w.walkKeyboard()
}

// firstOpen is the first output in order with an open surface, "" when
// none has one.
func (b *surfaceSet[L]) firstOpen() string {
	for _, name := range b.order {
		if b.bars[name].layer != nil {
			return name
		}
	}
	return ""
}

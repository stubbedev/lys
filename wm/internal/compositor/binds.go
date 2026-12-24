package compositor

import (
	"errors"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/wmipc"
	lxkb "github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/wm/internal/binds"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type repeat struct {
	timer *loop.Timer
	held  *repeating
}

type repeating struct {
	key  uint32
	fire func()
}

type repeatRate int32

func newRepeatRate(rate int32) (repeatRate, bool) {
	if rate <= 0 {
		return 0, false
	}
	return repeatRate(rate), true
}

func (r repeatRate) interval() time.Duration {
	return max(time.Second/time.Duration(r), time.Nanosecond)
}

func (r *repeat) stop() error {
	r.held = nil
	return r.timer.Disarm()
}

type bindPress struct {
	trigger binds.Trigger
	at      time.Duration
	by      wm.FocusOrigin
}

type armedBind struct {
	press bindPress
	bind  int
}

type bindFire struct {
	at    time.Duration
	fired bool
}

type modRelease struct {
	mods uint32
	done func() error
}

func (c *Compositor) run(a wm.Action, trigger binds.Trigger, by wm.FocusOrigin) {
	if err := c.dispatch(a, trigger, by); err != nil {
		c.report(err)
	}
}

func vtSwitch(keysym uint32) uint32 {
	sym := lxkb.Keysym(keysym)
	if sym < lxkb.KeyXF86SwitchVT1 || sym > lxkb.KeyXF86SwitchVT12 {
		return 0
	}
	return uint32(sym-lxkb.KeyXF86SwitchVT1) + 1
}

func (c *Compositor) bindGate() binds.Gate {
	switch {
	case c.shell.Locked():
		return binds.GateLocked
	case c.inhibiting != nil:
		return binds.GateInhibited
	}
	return binds.GateOpen
}

func (c *Compositor) match(t binds.Trigger) (binds.Bind, int, bool) {
	return c.binds.Match(c.submap, c.seat.DepressedModifiers(), t, c.bindGate())
}

func (c *Compositor) adoptBinds(m binds.Map) {
	c.binds, c.armed = m, armedBind{}
	c.bindFired = make([]bindFire, m.Len())
	all := m.All()
	c.ipcBinds = make([]wmipc.BindDetails, len(all))
	for i, b := range all {
		c.ipcBinds[i] = ipc.BindOf(b)
	}
}

func (c *Compositor) fire(b binds.Bind, i int, p bindPress) {
	f := &c.bindFired[i]
	if cd := b.Flags.Cooldown; cd > 0 && f.fired && p.at-f.at < cd {
		return
	}
	f.at, f.fired = p.at, true
	c.run(b.Action, p.trigger, p.by)
}

func (c *Compositor) releaseArmed(released binds.Trigger, at time.Duration, by wm.FocusOrigin) {
	a := c.armed
	if a.press.trigger == nil || a.press.trigger != released {
		return
	}
	c.armed = armedBind{}
	b := c.binds.At(a.bind)
	if at-a.press.at < b.Flags.LongPress {
		return
	}
	c.fire(b, a.bind, bindPress{at: at, by: by})
}

func (c *Compositor) pressBind(b binds.Bind, i int, p bindPress, held binds.Trigger) bool {
	if b.Flags.OnRelease() {
		c.armed = armedBind{press: p, bind: i}
		return false
	}
	c.fire(b, i, bindPress{trigger: held, at: p.at, by: p.by})
	return true
}

func (c *Compositor) bindKey(code uint32, pressed bool, at time.Duration) (bool, error) {
	key := binds.Key{Code: code}
	if !pressed {
		c.releaseArmed(key, at, wm.FocusKeyboard)
		i := slices.Index(c.held, code)
		if i < 0 {
			return false, nil
		}
		c.held = slices.Delete(c.held, i, i+1)
		released := errors.Join(c.releaseShortcuts(key), c.releaseHotkeys(key))
		if h := c.repeat.held; h != nil && h.key == code {
			return true, errors.Join(released, c.repeat.stop())
		}
		return true, released
	}
	c.armed = armedBind{}
	if vt := vtSwitch(c.seat.Keysym(code)); vt != 0 && c.hooks.SwitchVT != nil {
		c.held = append(c.held, code)
		return true, c.hooks.SwitchVT(vt)
	}
	tap, isTap := binds.TapOf(c.seat.Keysym(code))
	var b binds.Bind
	var i int
	var ok bool
	if isTap {
		b, i, ok = c.match(tap)
	} else {
		b, i, ok = c.match(key)
	}
	if !ok {
		if !c.hotkeysOpen() {
			return false, nil
		}
		fired, err := c.pressHotkey(key)
		if fired {
			c.held = append(c.held, code)
		}
		return fired, err
	}
	consume := !b.Flags.Pass && !isTap
	var held binds.Trigger
	if consume {
		c.held = append(c.held, code)
		held = key
	}
	if !c.pressBind(b, i, bindPress{trigger: key, at: at, by: wm.FocusKeyboard}, held) || !b.Flags.Repeating {
		return consume, nil
	}
	return consume, c.repeatKey(code, func() { c.run(b.Action, nil, wm.FocusKeyboard) })
}

func (c *Compositor) bindButton(code uint32, pressed bool, at time.Duration) bool {
	button := binds.Button{Code: code}
	if !pressed {
		c.releaseArmed(button, at, wm.FocusClick)
		return false
	}
	b, i, ok := c.match(button)
	if !ok {
		return false
	}
	p := bindPress{trigger: button, at: at, by: wm.FocusClick}
	if b.Flags.Pass {
		c.pressBind(b, i, p, nil)
		return false
	}
	c.consumed = append(c.consumed, code)
	c.pressBind(b, i, p, button)
	return true
}

func (c *Compositor) OnModifiersReleased(mods uint32, done func() error) {
	c.modRelease = &modRelease{mods: mods, done: done}
}

func (c *Compositor) modifiersReleased() error {
	w := c.modRelease
	if w == nil || c.binds.Held(c.seat.DepressedModifiers())&w.mods == w.mods {
		return nil
	}
	c.modRelease = nil
	return w.done()
}

func (c *Compositor) BindLookups() uint64 {
	return c.binds.Lookups()
}

func (c *Compositor) repeatKey(code uint32, fire func()) error {
	if _, repeats := newRepeatRate(c.seatConfig.RepeatRate); !repeats {
		return nil
	}
	c.repeat.held = &repeating{code, fire}
	return c.repeat.timer.ArmAfterRead(time.Duration(c.seatConfig.RepeatDelay) * time.Millisecond)
}

func (c *Compositor) repeatFired() error {
	h := c.repeat.held
	if h == nil {
		return nil
	}
	rate, repeats := newRepeatRate(c.seatConfig.RepeatRate)
	if !repeats {
		return c.repeat.stop()
	}
	h.fire()
	if c.repeat.held != h {
		return nil
	}
	return c.repeat.timer.ArmAfterRead(rate.interval())
}

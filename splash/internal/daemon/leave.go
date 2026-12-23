package daemon

import (
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/drm"
	"github.com/stubbedev/lys/splash/internal/protocol"
	"github.com/stubbedev/lys/splash/internal/server"
)

type leave struct {
	deactivations []*server.Call
	quits         []*server.Call
	// holds are quits retaining the splash in a stopping mode: answered
	// once the group is gone, while the splash stays until the power goes.
	holds []*server.Call
	stop  bool
}

// ends says the leave ends the splash once the group is gone.
func (l *leave) ends() bool {
	return len(l.quits) > 0 || l.stop
}

func (d *daemon) leaveFor(add func(*leave)) {
	if d.leave == nil {
		d.leave = &leave{}
	}
	add(d.leave)
	if d.showsPicture() {
		d.state = d.renderer.Leave(d.state)
	}
}

func (d *daemon) left() bool {
	return !d.showsPicture() || d.state.Leaving && !d.state.Fading() && d.state == d.settled && d.framesShown()
}

func (d *daemon) finishLeave() (bool, error) {
	l := d.leave
	d.leave = nil
	var errs []error
	if d.showsPicture() && !d.cfg.Mode.Stopping() {
		errs = append(errs, d.recordLastFrame())
	}
	if len(l.deactivations) > 0 {
		errs = append(errs, d.deactivate())
		errs = append(errs, ack(l.deactivations)...)
	}
	if len(l.holds) > 0 {
		d.untilReset = true
		errs = append(errs, d.unbindFramebufferConsoles())
		d.cfg.Log.Info("the status group is gone, the frame stays until the reset", "mode", d.cfg.Mode)
	}
	errs = append(errs, ack(l.holds)...)
	if !l.ends() {
		return false, errors.Join(errs...)
	}
	errs = append(errs, d.quitRetained())
	errs = append(errs, ack(l.quits)...)
	return true, errors.Join(append(errs, d.recordDuration())...)
}

// unbindFramebufferConsoles keeps the kernel's console off the frame that
// stays until the reset. One that has yet to take over the VTs does so first,
// while the splash is the DRM master, or it would with the exitrd's first text.
func (d *daemon) unbindFramebufferConsoles() error {
	if !d.showsPicture() {
		return nil
	}
	if d.term.vt != nil {
		takeOver := func() error {
			d.term.vtq.do(Terminal.TakeOverConsole)
			return nil
		}
		if err := d.cfg.VTConsoles.EndDeferral(takeOver, d.cfg.Clock.After); err != nil {
			d.cfg.Log.Warn("the kernel's framebuffer console may take the screen before the reset", "err", err)
		}
	}
	unbound, err := d.cfg.VTConsoles.UnbindFramebuffer()
	if len(unbound) > 0 {
		d.cfg.Log.Info("unbound the kernel's framebuffer console, so a switch to text mode leaves the frame on screen", "vtconsoles", unbound)
	}
	if err != nil {
		return fmt.Errorf("daemon: unbind the kernel's framebuffer consoles: %w", err)
	}
	return nil
}

func ack(calls []*server.Call) []error {
	errs := make([]error, len(calls))
	for i, c := range calls {
		errs[i] = c.Reply(protocol.Ack{})
	}
	return errs
}

func (d *daemon) recordLastFrame() error {
	outputs := make([]splashframe.Output, 0, len(d.screens))
	for _, s := range d.screens {
		if shown, ok := d.drawn[s]; ok {
			outputs = append(outputs, splashframe.Output{Name: s.Name(), Size: shown.size, Scale: shown.scale})
		}
	}
	if len(outputs) == 0 {
		return nil
	}
	if err := d.cfg.SaveLastFrame(d.renderer.LastFrame(outputs)); err != nil {
		return err
	}
	d.cfg.Log.Info("recorded the last frame for whoever takes the screen over", "outputs", outputs)
	return nil
}

func (d *daemon) deactivate() error {
	d.inactive = true
	if d.details {
		d.details, d.stale = false, true
		return nil
	}
	return d.display.Deactivate()
}

// ending is how the devices are given back when the splash quits.
type ending struct {
	retain  bool
	display func(Display) error
	vt      func(Terminal) error
	console func(Console) error
}

func (d *daemon) quit() error {
	return d.end(ending{
		display: Display.Close,
		vt:      Terminal.Restore,
		console: func(c Console) error { return c.Restore(d.term.messages.Lines()) },
	})
}

func (d *daemon) quitRetained() error {
	vt := Terminal.Restore
	if d.term.graphics {
		vt = Terminal.Leave
	}
	return d.end(ending{retain: true, display: Display.CloseRetained, vt: vt, console: Console.Leave})
}

func (d *daemon) end(e ending) error {
	d.quitted = true
	d.cfg.Log.Info("quitting", "mode", d.cfg.Mode, "retain", e.retain)
	errs := []error{d.asker.Close()}
	errs = append(errs, d.reloads.refuse()...)
	if d.leave != nil {
		errs = append(errs, ack(slices.Concat(d.leave.deactivations, d.leave.quits, d.leave.holds))...)
		d.leave = nil
	}
	if err := e.display(d.display); errors.Is(err, drm.ErrNoCloseFB) {
		d.cfg.Log.Warn("this kernel has no CLOSEFB, so the splash's last frame goes away with it", "err", err)
	} else {
		errs = append(errs, err)
	}
	errs = append(errs, d.term.end(e, d.cfg.Clock)...)
	return errors.Join(append(errs, d.cfg.ForgetLastFrame())...)
}

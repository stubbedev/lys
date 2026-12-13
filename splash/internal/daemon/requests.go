package daemon

import (
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/splash/internal/protocol"
	"github.com/stubbedev/lys/splash/internal/server"
	"github.com/stubbedev/lys/splash/internal/theme"
)

func (d *daemon) canAsk() bool {
	return d.term.vt != nil
}

func (d *daemon) request(c *server.Call) (func() error, error) {
	answer := func(r protocol.Response) func() error {
		return func() error { return c.Reply(r) }
	}
	switch r := c.Request.(type) {
	case protocol.Password:
		if !d.canAsk() {
			return answer(protocol.NoAnswer{}), nil
		}
		d.asker.Password(c, c.Conn(), r.Prompt)
		return nil, nil
	case protocol.Question:
		if !d.canAsk() {
			return answer(protocol.NoAnswer{}), nil
		}
		d.asker.Question(c, c.Conn(), r.Prompt)
		return nil, nil
	case protocol.CachedPassword:
		return func() error { return d.asker.Cached(c) }, nil
	case protocol.WatchKeystroke:
		if !d.canAsk() {
			return answer(protocol.NoAnswer{}), nil
		}
		d.asker.Watch(c, c.Conn(), r.Keys)
		return nil, nil
	case protocol.Reload:
		d.reload(c)
		return nil, nil
	case protocol.HasActiveVT:
		if !d.canAsk() {
			return answer(protocol.Nak{}), nil
		}
		return answer(protocol.Ack{}), nil
	case protocol.Deactivate:
		d.leaveFor(func(l *leave) { l.deactivations = append(l.deactivations, c) })
		return nil, nil
	case protocol.NewRoot:
		if err := d.cfg.Chroot(r.Dir); err != nil {
			return answer(protocol.Nak{}), fmt.Errorf("daemon: switch to the new root %s: %w", r.Dir, err)
		}
		d.boot.switched = true
		if d.cfg.Mode.boots() && !d.boot.known() {
			d.loadPrevious()
		}
		d.loadKeymap()
		return answer(protocol.Ack{}), nil
	}
	return answer(protocol.Ack{}), d.apply(c.Request)
}

func (d *daemon) apply(req protocol.Request) error {
	switch r := req.(type) {
	case protocol.Update:
		if d.units {
			d.state.Status = r.Status
		}
	case protocol.ChangeMode:
		if updating := r.Updating(); updating != d.state.Updating {
			d.state.Updating, d.state.Progress = updating, theme.Progress{}
		}
	case protocol.SystemUpdate:
		if !d.state.Updating {
			d.state.Updating, d.state.Progress = true, theme.Progress{}
		}
		d.state.Progress = d.state.Progress.Toward(r.Progress)
	case protocol.ShowMessage:
		d.state.Message = r.Text
	case protocol.HideMessage:
		if d.state.Message == r.Text {
			d.state.Message = ""
		}
	case protocol.PauseProgress:
		d.paused = true
	case protocol.ResumeProgress:
		d.paused = false
	case protocol.ShowSplash:
		d.state.Hidden = false
	case protocol.HideSplash:
		d.state.Hidden = true
	case protocol.Reactivate:
		var errs []error
		if d.leave != nil {
			errs = ack(d.leave.deactivations)
			d.leave.deactivations = nil
			if !d.leave.ends() && len(d.leave.holds) == 0 {
				d.leave = nil
			}
		}
		d.inactive, d.details, d.stale = false, false, true
		d.state = d.state.Returned()
		if d.leave != nil {
			d.state = d.renderer.Leave(d.state)
		}
		clear(d.drawn)
		errs = append(errs, d.display.Reactivate())
		d.term.reclaim()
		return errors.Join(errs...)
	case protocol.IgnoreKeystroke:
		return d.asker.Ignore(r.Keys)
	case protocol.SystemInitialized:
		d.boot.writable = true
		d.loadKeymap()
		d.term.reclaim()
		return nil
	case protocol.Error:
		d.cfg.Log.Warn("the boot reported an error")
	case protocol.Ping, protocol.Quit, protocol.Password, protocol.Question, protocol.Deactivate,
		protocol.CachedPassword, protocol.WatchKeystroke, protocol.HasActiveVT, protocol.NewRoot, protocol.Reload:
	}
	return nil
}

// reload answers c once the theme is read again, which happens off the loop
// and one load at a time: calls that arrive during a load wait for the next,
// so the theme they see was read after they asked.
func (d *daemon) reload(c *server.Call) {
	if d.reloads.add(c) {
		d.loadTheme()
	}
}

func (d *daemon) loadTheme() {
	calls := d.reloads.start()
	scales := d.scales()
	go func() {
		t, err := d.cfg.LoadTheme(d.cfg.ThemePath)
		r, rerr := theme.NewRenderer(t, d.cfg.BGRT)
		if rerr == nil {
			for _, scale := range scales {
				if !r.NeedsLogo(scale) {
					continue
				}
				logo, lerr := d.cfg.RasterizeLogo(scale, r.LogoColor())
				if lerr != nil {
					err = errors.Join(err, lerr)
					continue
				}
				r.AddLogo(logo)
			}
		}
		d.post(event{theme: &themeLoad{calls: calls, renderer: r, units: t.Units, hints: t.PromptHints, err: errors.Join(err, rerr)}})
	}()
}

// scales are the scales of the screens now.
func (d *daemon) scales() []int {
	var scales []int
	for _, s := range d.display.Screens() {
		if scale := s.Scale(); !slices.Contains(scales, scale) {
			scales = append(scales, scale)
		}
	}
	return scales
}

// themeLoad is what reading the theme found, for the Reload calls waiting on it.
type themeLoad struct {
	calls    []*server.Call
	renderer *theme.Renderer
	units    bool
	hints    bool
	err      error
}

func (d *daemon) themeLoaded(l *themeLoad) (func() error, error) {
	if d.reloads.finished() {
		d.loadTheme()
	}
	if l.renderer != nil {
		d.renderer, d.units, d.hints = l.renderer, l.units, l.hints
		d.frames.replan()
		if !d.units {
			d.state.Status = ""
		}
		d.showKeymap()
		clear(d.drawn)
		d.term.forget()
		d.stale = true
	}
	return func() error {
		var errs []error
		for _, c := range l.calls {
			errs = append(errs, c.Reply(protocol.Ack{}))
		}
		return errors.Join(errs...)
	}, l.err
}

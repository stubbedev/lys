package main

import (
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/appearance"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/portalsettings"

	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/render"
)

type desktopFollower struct {
	mu      sync.Mutex
	closed  bool
	monitor *portalsettings.Monitor
}

type desktopListeners struct {
	accent func(render.Straight)
	sleep  func(logind.PowerAction)
}

func followDesktop(listen desktopListeners) *desktopFollower {
	f := &desktopFollower{}
	go f.start(listen)
	return f
}

func (f *desktopFollower) start(listen desktopListeners) {
	m := portalsettings.New()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		m.Close()
		return
	}
	f.monitor = m
	m.OnAccentChange(func(a appearance.Accent) { listen.accent(desktopAccent(a)) })
	listen.accent(desktopAccent(m.Accent()))
	if listen.sleep != nil {
		m.OnSuspendActionChange(listen.sleep)
		listen.sleep(m.SuspendAction())
	}
}

func (f *desktopFollower) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	if f.monitor != nil {
		f.monitor.Close()
	}
}

func desktopAccent(a appearance.Accent) render.Straight {
	c, ok := a.Color()
	if !ok {
		return compositor.DefaultAccent
	}
	return render.Straight{R: c.R(), G: c.G(), B: c.B(), A: 0xff}
}

type desktopSleep struct {
	published atomic.Pointer[logind.PowerAction]
}

func (d *desktopSleep) follow(a logind.PowerAction) {
	d.published.Store(&a)
}

func (d *desktopSleep) sleep() logind.PowerAction {
	if a := d.published.Load(); a != nil && *a != 0 {
		return *a
	}
	return logind.AutoSleep
}

package portal

import (
	"errors"
	"sync"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/portalrequest"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// virtualSize is the size of a virtual output a session streams, all a
// restore token keeps of it.
type virtualSize struct{ width, height int32 }

// defaultVirtual is the virtual output an app gets: the ScreenCast API
// carries no size of its own (the frontend drops options it does not
// know), so a full-HD screen, unless a restore token keeps another.
var defaultVirtual = virtualSize{1920, 1080}

// The virtual output's refresh rate and scale: a stream runs at most at
// defaultFPS, and the device showing it scales the picture itself.
const (
	virtualRefreshMHz = defaultFPS * 1000
	virtualScale      = 1
)

const virtualDisplayIcon = symbolic.Monitor

// virtualConsent asks before an app adds an output: windows can move
// onto it, and only the app shows it.
func virtualConsent() portaldialogs.AccessRequest {
	return portaldialogs.AccessRequest{
		Title:      shelllocale.T("portal-virtual-title"),
		Body:       shelllocale.T("portal-virtual-body"),
		GrantLabel: shelllocale.T("portal-virtual-add"), DenyLabel: shelllocale.T("portal-deny"), Icon: virtualDisplayIcon,
	}
}

// offeredSources is what the session can share: monitors and windows,
// and virtual outputs while lys-wm makes them.
func offeredSources(virtual bool) uint32 {
	if virtual {
		return pickedSources | sourceVirtual
	}
	return pickedSources
}

// followVirtual learns, off the property reads, whether the running
// lys-wm makes virtual outputs, and publishes the AvailableSourceTypes
// that adds, and again the one that drops once that lys-wm is gone. A lys-wm answers the same for as long as it runs, so
// it is asked once. The returned func stops following.
func (c *screenCast) followVirtual() (stop func()) {
	quit := make(chan struct{})
	var following sync.WaitGroup
	following.Go(func() { c.learnVirtual(quit) })
	return func() {
		close(quit)
		following.Wait()
	}
}

func (c *screenCast) learnVirtual(quit <-chan struct{}) {
	ticks, unwatch, err := c.watchLysWM()
	if errors.Is(err, wmclient.ErrNotRunning) {
		return
	}
	if err != nil {
		warnf("screencast: virtual outputs are not offered: follow lys-wm: %v", err)
		return
	}
	defer unwatch()
	offered, err := c.probeVirtual()
	if err != nil {
		warnf("screencast: virtual outputs are not offered: %v", err)
		return
	}
	if offered {
		c.offered.Set(offeredSources(true))
	}
	for {
		select {
		case <-quit:
			return
		case _, open := <-ticks:
			if open {
				continue
			}
			if offered {
				c.offered.Set(offeredSources(false))
			}
			return
		}
	}
}

// virtualStream streams a virtual output the session made: closing it
// removes the output, whose workspaces move as on an unplug.
type virtualStream struct {
	screenStream
	name   string
	remove func(name string) error
}

func (v *virtualStream) Close() {
	v.screenStream.Close()
	if err := v.remove(v.name); err != nil {
		warnf("screencast: remove virtual output %s: %v", v.name, err)
	}
}

// shareVirtual extends the desktop onto a new output and streams it: of
// the size a restore token kept, or, once the user consents, of the
// default size. A denied consent makes no output; one that does not
// stream is removed again.
func (c *screenCast) shareVirtual(call *call, s *session, cfg castState) (sharedScreens, uint32) {
	size := defaultVirtual
	if cfg.restoreVirtual != nil {
		size = *cfg.restoreVirtual
	} else {
		allowed, _, err := portaldialogs.NewClient(c.conn).Access(call.onShell(), call.caller, virtualConsent())
		if code := call.response("screencast virtual display", allowed, err); code != portalrequest.ResponseSuccess {
			return sharedScreens{}, code
		}
	}
	name, err := c.createVirtual(size)
	if err != nil {
		warnf("screencast: no virtual output of %dx%d: %v", size.width, size.height, err)
		return sharedScreens{}, portalrequest.ResponseOther
	}
	target := sharepickeripc.Target{Kind: sharepickeripc.TargetOutput, Name: name}
	streams, err := startStreams([]sharepickeripc.Target{target}, cfg.cursorMode, func(t sharepickeripc.Target, cursor cursorMode, fps uint32) (screenStream, error) {
		st, err := c.start(t, cursor, fps)
		if err != nil {
			return nil, err
		}
		return &virtualStream{screenStream: st, name: name, remove: c.removeVirtual}, nil
	})
	if err == nil {
		streams[0].virtual = &size
		streams, err = c.adopt(s, streams)
	}
	switch {
	case errors.Is(err, errSessionClosed):
		return sharedScreens{}, portalrequest.ResponseCancelled
	case err != nil:
		warnf("screencast: virtual output %s does not stream: %v", name, err)
		if err := c.removeVirtual(name); err != nil {
			warnf("screencast: remove virtual output %s: %v", name, err)
		}
		return sharedScreens{}, portalrequest.ResponseOther
	}
	return c.reply(streams, nil, true), portalrequest.ResponseSuccess
}

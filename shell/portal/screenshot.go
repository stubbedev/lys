package portal

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/vardict"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// Screenshot targets (the AvailableTargets bits, and the target
// option's values).
const (
	targetScreen       uint32 = 1
	targetPickedWindow uint32 = 2
	targetArea         uint32 = 4
	targetActiveWindow uint32 = 8

	availableTargets = targetScreen | targetPickedWindow | targetArea | targetActiveWindow
)

// screenshotPortal bridges org.freedesktop.impl.portal.Screenshot to the
// shell's dev.stubbe.lys.Screenshot1: an app's capture is
// saved to a private file, none of the user's save, clipboard or
// notification settings applied.
type screenshotPortal struct{ requests }

func screenshotIface(r requests) dbusx.Interface {
	return dbusx.Interface{
		Name:    "org.freedesktop.impl.portal.Screenshot",
		Methods: screenshotPortal{r},
		Properties: dbusx.Getters{
			"AvailableTargets": func() any { return availableTargets },
			"version":          func() any { return uint32(3) },
		},
	}
}

// shot is what a Screenshot request captures: a target (the
// AvailableTargets value) and whether the pointer is composited in.
type shot struct {
	target  uint32
	pointer bool
}

// requestedShot is the shot a request's options name; ask is set for
// an interactive request without a target, whose shot the user
// chooses; false for a target not offered.
func requestedShot(options *vardict.Dict) (s shot, ask, ok bool) {
	target, given := optU32(options, "target")
	if !given {
		interactive := vardict.Value[bool](options, "interactive")
		return shot{target: targetScreen}, interactive, true
	}
	switch target {
	case targetScreen, targetPickedWindow, targetActiveWindow, targetArea:
		return shot{target: target}, false, true
	}
	return shot{}, false, false
}

// screenshotMode is the shell's capture mode for a target.
func screenshotMode(target uint32) config.ScreenshotMode {
	switch target {
	case targetPickedWindow, targetActiveWindow:
		return config.ScreenshotWindow
	case targetArea:
		return config.ScreenshotRegion
	}
	return config.ScreenshotScreen
}

// The interactive chooser's questions and their answers.
const (
	choiceGrab    = "grab"
	choicePointer = "pointer"
)

// grabTargets are the chooser's grab options, by option id.
var grabTargets = map[string]uint32{"screen": targetScreen, "window": targetPickedWindow, "area": targetArea}

// screenshotChooser asks what to capture: the whole screen, a window
// the user then picks, or an area, and whether to show the pointer.
func screenshotChooser() portaldialogs.AccessRequest {
	return portaldialogs.AccessRequest{
		Title: shelllocale.T("portal-screenshot-title"), Subtitle: shelllocale.T("portal-screenshot-subtitle"),
		GrantLabel: shelllocale.T("portal-screenshot-take"), DenyLabel: shelllocale.T("portal-cancel"), Icon: screenshotIcon,
		Choices: []portaldialogs.Choice{
			{ID: choiceGrab, Label: shelllocale.T("portal-screenshot-grab"), Initial: "screen", Options: []portaldialogs.Option{
				{ID: "screen", Label: shelllocale.T("portal-screenshot-screen")},
				{ID: "window", Label: shelllocale.T("portal-screenshot-window")},
				{ID: "area", Label: shelllocale.T("portal-screenshot-area")},
			}},
			{ID: choicePointer, Label: shelllocale.T("portal-screenshot-pointer")},
		},
	}
}

// chosenShot reads the chooser's answers; false for a grab it did not
// offer.
func chosenShot(selections []portaldialogs.Selection) (shot, bool) {
	var s shot
	for _, sel := range selections {
		switch sel.ID {
		case choiceGrab:
			target, ok := grabTargets[sel.Value]
			if !ok {
				return shot{}, false
			}
			s.target = target
		case choicePointer:
			s.pointer = sel.Value == "true"
		}
	}
	return s, s.target != 0
}

// Screenshot captures the target and replies the file's URI; no window
// picked is the user cancelling. An
// interactive request without a target asks the user what to capture
// first; a window the user picks comes from the share picker's window
// page.
func (s screenshotPortal) Screenshot(handle dbus.ObjectPath, appID, parent string, sent Vardict) (uint32, Vardict, *dbus.Error) {
	options := readOptions("screenshot", appID, sent)
	sh, ask, ok := requestedShot(options)
	if !ok {
		warnf("screenshot: target %v, of %#x offered", sent["target"], availableTargets)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	client := screenshotipc.NewClient(s.conn)
	picker := sharepickeripc.NewClient(s.conn)
	dialogs := portaldialogs.NewClient(s.conn)
	c, ok := s.beginOr(handle, appID, parent, func(ctx context.Context, h string) error {
		return errors.Join(client.Dismiss(ctx, h), picker.Dismiss(ctx, h), dialogs.Dismiss(ctx, h))
	})
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	c.modal(options)
	if ask {
		allowed, selections, err := dialogs.Access(c.onShell(), c.caller, screenshotChooser())
		if code := c.response("screenshot chooser", allowed, err); code != portalrequest.ResponseSuccess {
			return code, Vardict{}, nil
		}
		if sh, ok = chosenShot(selections); !ok {
			warnf("screenshot: the chooser answered %v", selections)
			return portalrequest.ResponseOther, Vardict{}, nil
		}
	}
	window := ""
	if sh.target == targetPickedWindow {
		reply, err := picker.Pick(c.onShell(), c.caller, sharepickeripc.Request{Sources: sharepickeripc.SourceWindows})
		if code := c.response("screenshot window picker", reply != "", err); code != portalrequest.ResponseSuccess {
			return code, Vardict{}, nil
		}
		_, targets, ok := sharepickeripc.ParseReply(reply)
		if !ok || len(targets) != 1 || targets[0].Kind != sharepickeripc.TargetWindow {
			warnf("screenshot: the window picker replied %q", reply)
			return portalrequest.ResponseOther, Vardict{}, nil
		}
		window = targets[0].Name
	}
	path, err := client.CapturePrivate(c.onShell(), c.caller, screenshotipc.PrivateShot{Mode: screenshotMode(sh.target), Target: window, Pointer: sh.pointer})
	if code := c.response("screenshot", err == nil, err); code != portalrequest.ResponseSuccess {
		return code, Vardict{}, nil
	}
	return portalrequest.ResponseSuccess, Vardict{"uri": dbus.MakeVariant(fileuri.FromPath(path))}, nil
}

// PickColor samples one screen pixel as an sRGB (ddd): the user's
// cancel is cancelled, a failure other.
func (s screenshotPortal) PickColor(handle dbus.ObjectPath, appID, parent string, sent Vardict) (uint32, Vardict, *dbus.Error) {
	options := readOptions("color pick", appID, sent)
	client := screenshotipc.NewClient(s.conn)
	c, ok := s.beginOr(handle, appID, parent, client.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	c.modal(options)
	color, err := client.PickColor(c.onShell(), c.caller)
	if code := c.response("color pick", err == nil, err); code != portalrequest.ResponseSuccess {
		return code, Vardict{}, nil
	}
	return portalrequest.ResponseSuccess, Vardict{"color": dbus.MakeVariant(colorTuple(color))}, nil
}

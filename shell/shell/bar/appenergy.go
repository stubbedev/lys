package bar

import (
	"cmp"
	"context"
	"log"
	"math"
	"os"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/shell/service/appenergy"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

type appEnergySource interface {
	Report() (energy.Report, bool)
	Subscribe() (<-chan struct{}, func())
	Watch(life context.Context, failed func(error))
	Quittable(app energy.App) (appenergy.Target, bool)
	Quit(ctx context.Context, target appenergy.Target) error
}

type appEnergy struct {
	*appenergy.Monitor
	session *dbus.Conn
	uid     uint32
}

func (a appEnergy) Quittable(app energy.App) (appenergy.Target, bool) {
	if a.session == nil {
		return appenergy.Target{}, false
	}
	return appenergy.Quittable(app, a.uid)
}

func (a appEnergy) Quit(ctx context.Context, target appenergy.Target) error {
	return appenergy.Quit(ctx, a.session, target)
}

func startAppEnergy(ctx *ModuleContext, system, session *dbus.Conn) func() {
	if system == nil {
		return func() {}
	}
	monitor := appenergy.Follow(system, logutil.Logged("energy"))
	ctx.AppEnergy = appEnergy{Monitor: monitor, session: session, uid: intconv.Must[uint32](os.Getuid())}
	return func() {
		if err := monitor.Close(); err != nil {
			log.Printf("energy: %v", err)
		}
	}
}

func appWindow(windows []wmipc.Window, pids []uint32) (wmipc.Window, bool) {
	var found []wmipc.Window
	for _, w := range windows {
		pid, err := intconv.Exact[uint32](w.PID)
		if err == nil && slices.Contains(pids, pid) {
			found = append(found, w)
		}
	}
	if len(found) == 0 {
		return wmipc.Window{}, false
	}
	return slices.MinFunc(found, func(a, b wmipc.Window) int { return cmp.Compare(a.ID, b.ID) }), true
}

// energyWindows are the windows an app using energy is shown by, none
// without a window list.
func energyWindows(tasks *taskHub) []wmipc.Window {
	if tasks == nil {
		return nil
	}
	windows, _ := tasks.geometry()
	return windows
}

// appEnergyName is a's name, its window's app's where one of windows is
// its own, else its command; with that window, false for none.
func appEnergyName(tasks *taskHub, windows []wmipc.Window, a energy.App) (string, wmipc.Window, bool) {
	w, shown := appWindow(windows, a.PIDs)
	if !shown {
		return a.Command, w, false
	}
	return tasks.appName(w.AppID), w, true
}

func appEnergyUsage(r energy.Report, a energy.App) string {
	percent := i18n.Str("percent", strconv.FormatFloat(math.Round(a.Impact*100), 'f', 0, 64))
	if r.Source == energy.SourceNone {
		return shelllocale.T("dropdown-battery-energy-cpu", percent)
	}
	return shelllocale.T("dropdown-battery-energy-watts", i18n.Str("watts", formatWatts(a.Watts)), percent)
}

type energySection struct {
	ctx   ModuleContext
	view  *batteryView
	box   *widget.Box
	pages *widget.Stack
	list  *widget.ItemGroup
	quits *stopButtons[appenergy.Target]
}

func (v *batteryView) energySection() widget.Widget {
	s := &energySection{ctx: v.ctx, view: v}
	s.quits = newStopButtons[appenergy.Target](v.ctx, "energy", "battery-energy-quit", s.apply)
	card, list := itemCard()
	card.AddClass("battery-energy")
	s.list = list
	s.pages = pageStack()
	s.pages.Add("apps", card)
	s.pages.Add("none", v.infoNote("battery-energy-none", shelllocale.T("dropdown-battery-energy-none")))
	s.pages.Add("measuring", v.infoNote("battery-energy-measuring", shelllocale.T("dropdown-battery-energy-measuring")))
	s.box = dropdownSection(sectionLabel(v.font, shelllocale.T("dropdown-battery-energy")), s.pages)
	v.energy = s
	s.apply()
	return s.box
}

func (s *energySection) apply() {
	src := s.ctx.AppEnergy
	if src == nil {
		s.box.SetVisible(false)
		return
	}
	r, running := src.Report()
	s.box.SetVisible(running)
	if !running {
		return
	}
	if !r.Measured() {
		s.pages.Show("measuring")
		return
	}
	apps := r.Significant(energy.SignificantApps)
	if len(apps) == 0 {
		s.pages.Show("none")
		return
	}
	windows := energyWindows(s.ctx.Tasks)
	s.list.Clear()
	for _, a := range apps {
		s.list.Append(s.row(r, a, windows))
	}
	s.pages.Show("apps")
}

func (s *energySection) row(r energy.Report, a energy.App, windows []wmipc.Window) widget.Widget {
	v := s.view
	name, w, shown := appEnergyName(s.ctx.Tasks, windows, a)
	row := widget.NewItem(v.font, name, appEnergyUsage(r, a))
	row.SetSmall(true)
	row.SetEllipsize(true)
	row.AddClass("battery-energy-app")
	var buttons []*widget.Button
	if shown {
		id := strconv.FormatUint(uint64(w.ID), 10)
		show := dropdownButton(widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, shelllocale.T("dropdown-battery-energy-show"), 0), func() {
			serviceWrite(s.ctx, func(ctx context.Context) error { return s.ctx.WM.Dispatch(ctx, "focuswindow "+id) }, func(err error) {
				if err != nil {
					toastFailure(s.ctx.Toast, "energy", shelllocale.T("dropdown-battery-energy-show-failed", i18n.Str("app", name)), err)
				}
			})
		}, "battery-energy-show", css.Small)
		row.AddAction(show)
		buttons = append(buttons, show)
	}
	src := s.ctx.AppEnergy
	if target, ok := src.Quittable(a); ok {
		quit := s.quits.button(shelllocale.T("dropdown-battery-energy-quit"), target,
			shelllocale.T("dropdown-battery-energy-quit-failed", i18n.Str("app", name)),
			func(ctx context.Context) error { return src.Quit(ctx, target) })
		row.AddAction(quit)
		buttons = append(buttons, quit)
	}
	return widget.NewContextMenuFunc(v.font, row, func() []widget.MenuItem { return buttonItems(buttons...) })
}

func (s *energySection) follow(life context.Context) {
	src := s.ctx.AppEnergy
	if src == nil {
		return
	}
	s.ctx.Go(func() { src.Watch(life, logutil.Logged("energy")) })
	followTicks(life, src.Subscribe, func() { s.ctx.Invoke(s.apply) })
}

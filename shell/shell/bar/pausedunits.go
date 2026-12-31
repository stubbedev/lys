package bar

import (
	"context"
	"log"
	"os"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/pause"
	"github.com/stubbedev/lys/shell/service/pausedunits"
	"github.com/stubbedev/lys/ui/widget"
)

type pausedUnitsSource interface {
	Value() (pause.State, bool)
	Subscribe() (<-chan struct{}, func())
}

func startPausedUnits(ctx *ModuleContext, system, session *dbus.Conn) func() {
	if system == nil {
		return func() {}
	}
	monitor := pausedunits.Follow(system, intconv.Must[uint32](os.Getuid()), logutil.Logged("paused units"))
	ctx.PausedUnits = monitor
	life, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if session != nil {
			pausedunits.Announce(life, monitor, desktopnotify.NewSender(session))
		}
	}()
	return func() {
		cancel()
		<-done
		if err := monitor.Close(); err != nil {
			log.Printf("paused units: %v", err)
		}
	}
}

// pausedUserUnits names the user units paused that src knows of; none
// before it has read lys-power.
func pausedUserUnits(src pausedUnitsSource) []string {
	st, ok := src.Value()
	if !ok {
		return nil
	}
	var names []string
	for _, u := range st.Paused() {
		if u.Scope() == pause.ScopeUser {
			names = append(names, u.Name())
		}
	}
	return names
}

func pausedUnitDetail(e pause.Entry) string {
	switch e.Status {
	case pause.StatusPauseFailed:
		return shelllocale.T("dropdown-battery-paused-failed")
	case pause.StatusResumeFailed:
		return shelllocale.T("dropdown-battery-paused-resume-failed")
	case pause.StatusPaused:
	}
	return shelllocale.T("dropdown-battery-paused-now")
}

type pausedSection struct {
	ctx  ModuleContext
	view *batteryView
	box  *widget.Box
	list *widget.ItemGroup
	rows *widgets.KeptRows[pause.Unit, pause.Entry]
}

func (v *batteryView) pausedSection() widget.Widget {
	s := &pausedSection{ctx: v.ctx, view: v}
	card, list := itemCard()
	card.AddClass("battery-paused")
	s.list = list
	s.rows = widgets.NewKeptRows(func(e pause.Entry) pause.Unit { return e.Unit }, s.row)
	s.box = dropdownSection(sectionLabel(v.font, shelllocale.T("dropdown-battery-paused")), card)
	v.paused = s
	s.apply()
	return s.box
}

func (s *pausedSection) apply() {
	src := s.ctx.PausedUnits
	if src == nil {
		s.box.SetVisible(false)
		return
	}
	st, running := src.Value()
	s.box.SetVisible(running && len(st.Entries) > 0)
	s.list.SetItems(s.rows.Of(st.Entries)...)
}

func (s *pausedSection) row(e pause.Entry) widgets.KeptRow[pause.Entry] {
	row := widget.NewItem(s.view.font, e.Unit.Name(), "")
	row.SetSmall(true)
	row.SetEllipsize(true)
	row.AddClass("battery-paused-unit")
	return widgets.KeptRow[pause.Entry]{Root: row, Show: func(e pause.Entry) { row.SetDescription(pausedUnitDetail(e)) }}
}

func (s *pausedSection) follow(life context.Context) {
	src := s.ctx.PausedUnits
	if src == nil {
		return
	}
	followTicks(life, src.Subscribe, func() { s.ctx.Invoke(s.apply) })
}

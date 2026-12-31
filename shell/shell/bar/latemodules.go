package bar

import (
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/lib/networkmanager"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/ui/widget"
)

// lateService is a system service that can start after the shell: NixOS
// starts NetworkManager without D-Bus activation, so a shell started
// while it restarts finds it absent, and a switch can bring any of them
// up later. Only modules and dropdowns are built from what it offers.
type lateService struct {
	name    string
	modules []config.BarModule
	// dropdowns are those built around the service's client.
	dropdowns []config.Dropdown
}

var lateServiceTable = []lateService{
	{
		name:      networkmanager.BusName,
		modules:   []config.BarModule{config.ModuleNetwork},
		dropdowns: []config.Dropdown{config.DropdownNetwork, config.DropdownControlCenter, config.DropdownDashboard},
	},
	{
		name:      bluetooth.BusName,
		modules:   []config.BarModule{config.ModuleBluetooth},
		dropdowns: []config.Dropdown{config.DropdownBluetooth, config.DropdownControlCenter, config.DropdownDashboard},
	},
	{name: powerbus.Name, modules: []config.BarModule{config.ModulePowerProfiles}},
}

func servedLate(module config.BarModule) bool {
	return slices.ContainsFunc(lateServiceTable, func(s lateService) bool { return slices.Contains(s.modules, module) })
}

// lateModules are the places in a bar of the modules a late service
// serves, in the layout's order.
type lateModules struct{ slots []*lateSlot }

// lateSlot is one module's place in its item's row, held while the
// module is absent. The module runs in a generation of its own, so it is
// built again without its neighbours.
type lateSlot struct {
	row  *widget.Box
	item config.BarItem
	// after counts the row's modules before this one that no late service
	// serves.
	after int
	gen   *mountGen
	built bool
}

// add builds item's module at the end of row and keeps its place. The
// module ends with ctx's generation.
func (l *lateModules) add(row *widget.Box, item config.BarItem, ctx ModuleContext) {
	slot := &lateSlot{row: row, item: item, after: len(row.Children()) - builtIn(row, l.slots)}
	l.slots = append(l.slots, slot)
	slot.build(ctx)
	ctx.OnRetire(func() { slot.gen.retire() })
}

// rebuild builds the modules named again, each in its place, from ctx.
func (l *lateModules) rebuild(ctx ModuleContext, modules []config.BarModule) {
	for i, slot := range l.slots {
		if !slices.Contains(modules, slot.item.Module) {
			continue
		}
		at := slot.after + builtIn(slot.row, l.slots[:i])
		if ctx.Dropdowns != nil {
			ctx.Dropdowns.dropAnchor(slot.item.Module, ctx.Connector)
		}
		slot.gen.retire()
		if slot.built {
			slot.row.RemoveAt(at)
		}
		slot.build(ctx)
		if slot.built {
			slot.row.Move(len(slot.row.Children())-1, at)
		}
		syncItemVisible(slot.row)
	}
}

// builtIn counts the modules of slots showing in row.
func builtIn(row *widget.Box, slots []*lateSlot) int {
	n := 0
	for _, slot := range slots {
		if slot.built && slot.row == row {
			n++
		}
	}
	return n
}

func (s *lateSlot) build(ctx ModuleContext) {
	ctx.gen = ctx.gen.next()
	s.gen = ctx.gen
	before := len(s.row.Children())
	appendOrLog(s.row, s.item, ctx)
	s.built = len(s.row.Children()) > before
}

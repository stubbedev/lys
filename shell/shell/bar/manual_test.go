package bar

import (
	"image"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/secrets/vault"
	"github.com/stubbedev/lys/shell/service/agents/agentstest"
	"github.com/stubbedev/lys/ui/widget"
)

// manualDay is the day before a trip.
func manualDay(t *testing.T, ctx *ModuleContext) {
	t.Helper()
	at := func(e calendarapi.Occurrence, place, color string) calendarapi.Occurrence {
		e.Location, e.Color = place, color
		return e
	}
	route := at(eventOn("Go through the route", 10, 9*time.Hour, 9*time.Hour+30*time.Minute), "", "#3584e4")
	route.Call = calendarapi.Call{URL: calendarCallLink, Service: "Jitsi Meet"}
	events := []calendarapi.Occurrence{
		route,
		at(eventOn("Lunch with Eli", 10, 12*time.Hour, 13*time.Hour), "Harbour Café", "#e66100"),
		at(eventOn("Climbing hall", 10, 18*time.Hour, 20*time.Hour), "", "#2ec27e"),
	}
	for _, day := range []int{2, 4, 12, 13, 14, 17, 23} {
		events = append(events, eventOn("Trip", day, 9*time.Hour, 10*time.Hour))
	}
	todos := []calendarapi.Task{
		todoAt(1, "Return the library books", dayOfMarch(8)), todoAt(2, "Buy gas for the stove", dayOfMarch(10)),
		todoAt(3, "Check the forecast", calendarapi.At(time.Date(2027, time.March, 10, 19, 0, 0, 0, time.Local))),
		todoAt(4, "Pack the map and compass", dayOfMarch(11)),
	}
	ctx.Calendar = storeWith(t, events, todos)
}

// manualAgents has a session that asks, one at work and those before them.
func manualAgents() *agentstest.Daemon {
	const (
		command = "go test ./wind && git commit -am 'wind: read knots'"
		project = "weather"
		folder  = "/home/user/" + project
	)
	d := &agentstest.Daemon{
		Listed: []agentsapi.Session{
			agentstest.Session("knots", "Wind in knots", 9), agentstest.Session("forecast", "Load the forecast faster", 8),
			agentstest.Session("stations", "Unnamed stations", 5), agentstest.Session("rain", "Colors for the rain map", 3),
		},
		Doing: map[agentsapi.SessionID]agentsapi.Doing{"knots": {Works: true, Asks: []agentsapi.AskID{"1"}}, "forecast": {Works: true}},
		Approvals: map[agentsapi.SessionID][]agentsapi.Approval{
			"knots": {{ID: "1", Tool: "shell", Action: command, Detail: agentsapi.Detail{Command: command, Dir: folder}}},
		},
	}
	for i := range d.Listed {
		d.Listed[i].Workspace = project
	}
	d.Start()
	d.AddProject(project, folder)
	return d
}

// manualBattery is a laptop that is plugged in and held at 80%.
func manualBattery(ctx *ModuleContext) {
	battery := presentBattery()
	battery.Percentage, battery.State, battery.TimeToEmpty = float64(charge.Limit80), powersupply.StatePendingCharge, 0
	held := &fakeCharge{}
	held.set(charge.State{Limit: charge.Limit80, Reason: charge.ReasonHolding}, true)
	used := &fakeEnergy{}
	app := func(name string, impact, watts float64) energy.App {
		return energy.App{Cgroup: "user.slice/user-1000.slice/user@1000.service/app.slice/app-" + name + "-1.scope", Command: name, PIDs: []uint32{40}, Impact: impact, Watts: watts}
	}
	used.set(energy.Report{Covered: time.Minute, Source: energy.SourceBattery, Watts: 8.2, Apps: []energy.App{app("firefox", 0.47, 2.6), app("foot", 0.12, 0.7)}}, true)
	profiles := profilesSource()
	profiles.snap.Profiles = append(profiles.snap.Profiles, powerprofiles.ProfilePerformance)
	ctx.Battery, ctx.Charge, ctx.AppEnergy, ctx.PowerProfiles = newFakeBattery(battery), held, used, profiles
}

// manualVault is an open vault.
func manualVault(ctx *ModuleContext) {
	var entries []fakeEntry
	for i, it := range []vault.Item{
		{Type: vault.ItemLogin, Name: "City Library", Username: "sam@example.org"},
		{Type: vault.ItemLogin, Name: "Harbour Cinema", Username: "sam@example.org"},
		{Type: vault.ItemLogin, Name: "Hiking Club", Username: "sam.rivers"},
		{Type: vault.ItemCard, Name: "Travel card"},
		{Type: vault.ItemLogin, Name: "Weather Club", Username: "sam@example.org"},
	} {
		it.ID = strconv.Itoa(i)
		has := map[vault.Field]string{vault.FieldUsername: it.Username, vault.FieldPassword: "sesame"}
		if it.Type == vault.ItemCard {
			has = map[vault.Field]string{vault.FieldCardNumber: "4111", vault.FieldCardCode: "123"}
		}
		entries = append(entries, entry(it, has))
	}
	open := &fakeVault{status: vault.Status{State: vault.StateUnlocked, Items: len(entries)}, entries: entries}
	ctx.Bitwarden = testBitwardenHost(open, ctx.Config, &[]copied{})
}

func TestTheManualShowsTheWindow(t *testing.T) {
	windowtest.ForTheManual(t, func(t *testing.T, name func(string) string, style func(*config.StylingConfig)) {
		var look config.StylingConfig
		style(&look)
		ctx, clock := pictured(t, look.Appearance), fakeWallAt(march10)
		ctx.Clock = clock
		ctx.Font = treetest.ShippedFaces(t)(false, false)
		manualDay(t, &ctx)
		withNote(t, &ctx, "Packing.md", packing)
		ctx.Agents = followed(t, manualAgents(), true, true)
		manualBattery(&ctx)
		manualVault(&ctx)
		for _, c := range []struct {
			name  string
			which config.Dropdown
			build func(ModuleContext) widget.Widget
		}{
			{"dropdown-clock", config.DropdownCalendar, calendarDropdown},
			{"dropdown-todos", config.DropdownTodos, todosDropdown},
			{"dropdown-agents", config.DropdownAgents, agentsDropdown},
			{"dropdown-battery", config.DropdownBattery, batteryDropdown},
			{"dropdown-bitwarden", config.DropdownBitwarden, bitwardenDropdown},
		} {
			f := drawnDropdown(t, ctx, windowtest.ManualScale, c.which, c.build, asItOpens)
			clock.Advance(desk.SettleTime)
			f.settle(t, 8)
			if said := treetest.Labels(f.host); len(slices.DeleteFunc(said, func(s string) bool { return s == "" })) == 0 {
				t.Errorf("%s says nothing", c.name)
			}
			f.kept(t, name(c.name))
		}
		drawnOnWallpaper(t, ctx, image.Pt(1440, 900), windowtest.ManualScale, name("wallpaper-widgets-day"), func(w *dayWidgets) {
			if len(w.Children()) != 3 {
				t.Errorf("the wallpaper has %d widgets, want 3", len(w.Children()))
			}
		})
	})
}

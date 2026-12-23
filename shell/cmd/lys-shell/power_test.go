package main

import (
	"context"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/power/profile"
)

// fakeProfiles is lys-power's side of a switch: it publishes the profile
// it is asked for, or answers with refusal.
type fakeProfiles struct {
	server  *profile.Server
	refusal error
}

func (f *fakeProfiles) SetActive(_ context.Context, _ profile.Caller, p profile.Profile) error {
	if f.refusal != nil {
		return f.refusal
	}
	f.server.Publish(p)
	return nil
}

// systemBus is the bus the commands find lys-power on. There is no
// session bus: they ask nothing of the shell.
func systemBus(t *testing.T) *dbustest.Bus {
	t.Helper()
	bus := dbustest.Start(t)
	bus.UseAsSystemBus(t)
	return bus
}

func servePower(t *testing.T, bus *dbustest.Bus, refusal error) {
	t.Helper()
	conn := bus.Conn(t)
	f := &fakeProfiles{refusal: refusal}
	server, unexport, err := profile.Export(conn, f, profile.Balanced)
	if err != nil {
		t.Fatal(err)
	}
	f.server = server
	t.Cleanup(unexport)
	dbusxtest.Own(t, conn, powerbus.Name)
}

func TestPowerCommandsAgainstLysPower(t *testing.T) {
	servePower(t, systemBus(t), nil)
	runSteps(t, []step{
		{[]string{"power", "status"}, "Active profile: balanced\n"},
		{[]string{"power", "list"}, "Available profiles:\n  power-saver\n  balanced *\n  performance\n"},
		{[]string{"power", "cycle"}, "Profile: performance\n"},
		{[]string{"power", "cycle"}, "Profile: power-saver\n"},
		{[]string{"power", "status"}, "Active profile: power-saver\n"},
		{[]string{"power", "set", "balanced"}, "Profile set to: balanced\n"},
		{[]string{"power", "set", "turbo"}, "Error: Failed to set profile: a power profile is one of [power-saver balanced performance], not \"turbo\"\n"},
		{[]string{"power", "status"}, "Active profile: balanced\n"},
	})
}

func TestARefusedSwitchSaysWhy(t *testing.T) {
	servePower(t, systemBus(t), profile.Refusal{Reason: "polkit does not authorize uid 1000"})
	runSteps(t, []step{
		{[]string{"power", "set", "performance"}, "Error: Failed to set profile: switch the power profile to performance: polkit does not authorize uid 1000\n"},
		{[]string{"power", "cycle"}, "Error: Failed to cycle profile: switch the power profile to performance: polkit does not authorize uid 1000\n"},
		{[]string{"power", "status"}, "Active profile: balanced\n"},
	})
}

func TestPowerCommandsWithoutAProfileSayWhichPartIsMissing(t *testing.T) {
	bus := systemBus(t)
	fail := func(want string) {
		t.Helper()
		steps := make([]step, 0, 4)
		for _, args := range [][]string{{"status"}, {"list"}, {"cycle"}, {"set", "balanced"}} {
			steps = append(steps, step{append([]string{"power"}, args...), want})
		}
		runSteps(t, steps)
	}
	fail("Error: lys-power is not running, so there is no power profile.\n")
	dbusxtest.Own(t, bus.Conn(t), powerbus.Name)
	fail("Error: lys-power sets no power profile on this machine.\n")
}

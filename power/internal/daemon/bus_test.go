package daemon_test

import (
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	"github.com/stubbedev/lys/lib/polkit"
	"github.com/stubbedev/lys/lib/polkit/polkittest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/introspect"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/device"
	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/power/internal/daemon"
	"github.com/stubbedev/lys/power/internal/pauser"
	"github.com/stubbedev/lys/power/nap"
	"github.com/stubbedev/lys/power/pause"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/power/profile"
	"github.com/stubbedev/lys/power/sleep"
)

var objects = map[string]dbus.ObjectPath{
	charge.Interface:  charge.ServicePath,
	device.Interface:  device.ServicePath,
	energy.Interface:  energy.ServicePath,
	nap.Interface:     nap.ServicePath,
	pause.Interface:   pause.ServicePath,
	profile.Interface: profile.ServicePath,
	sleep.Interface:   sleep.ServicePath,
}

// everyPolicy is a machine that has the hardware of every policy, and
// logind beside it.
func everyPolicy(t *testing.T) (*fixture, *dbustest.Bus) {
	t.Helper()
	f := newFixture(t)
	f.platformProfile(t, "balanced", "low-power balanced performance")
	f.cfg.CgroupDir = filepath.Join(f.root, "cgroup")
	return f, logindtest.Start(t, logindtest.Config{}).Bus
}

func runReady(t *testing.T, f *fixture, bus *dbustest.Bus) (stop func()) {
	t.Helper()
	readies := make(chan struct{}, 1)
	cancel, done := runFixtureOn(t, f, bus, func() error {
		readies <- struct{}{}
		return nil
	})
	waittest.For(t, readies, "lys-power to report ready")
	return func() {
		t.Helper()
		cancel()
		if err := waittest.For(t, done, "Run to end"); err != nil {
			t.Fatalf("Run ended with %v", err)
		}
	}
}

// reads asks each interface that answers a question.
func reads(t *testing.T, conn *dbus.Conn) map[string]error {
	t.Helper()
	ctx := t.Context()
	_, chargeErr := charge.NewClient(conn).State(ctx)
	_, deviceErr := device.NewClient(conn).WakeSources(ctx)
	_, energyErr := energy.NewClient(conn).Report(ctx)
	_, pauseErr := pause.NewClient(conn).State(ctx)
	_, profileErr := profile.NewClient(conn).Active(ctx)
	_, sleepErr := sleep.NewClient(conn).Sleeps(ctx)
	return map[string]error{
		charge.Interface: chargeErr, device.Interface: deviceErr, energy.Interface: energyErr, pause.Interface: pauseErr,
		profile.Interface: profileErr, sleep.Interface: sleepErr,
	}
}

func TestEveryInterfaceIsThereOnceTheOneNameIs(t *testing.T) {
	f, bus := everyPolicy(t)
	conn := bus.Conn(t)
	appeared := make(chan map[string]error, 1)
	if _, err := dbusx.WatchOwner(t.Context(), conn, powerbus.Name, func(dbus.Sequence) { appeared <- reads(t, conn) }); err != nil {
		t.Fatal(err)
	}
	stop := runReady(t, f, bus)
	for iface, err := range waittest.For(t, appeared, "lys-power's name") {
		if err != nil {
			t.Errorf("%s read as the name appeared: %v", iface, err)
		}
	}
	if unit, err := nap.ParseUnit("app-gone-1.scope"); err != nil {
		t.Error(err)
	} else if err := nap.NewClient(conn).SetTimerSlack(t.Context(), unit, nap.NappingSlack); err == nil || powerbus.Absent(err) {
		t.Errorf("SetTimerSlack of a unit that is not there = %v, want lys-power's own error", err)
	}
	names, err := dbusx.Names(t.Context(), conn)
	if err != nil {
		t.Fatal(err)
	}
	names = slices.DeleteFunc(names, func(n string) bool { return !strings.HasPrefix(n, "dev.stubbe.lys.") })
	if !slices.Equal(names, []string{powerbus.Name}) {
		t.Errorf("lys-power owns %q, want %q alone", names, powerbus.Name)
	}
	stop()
	for iface, err := range reads(t, conn) {
		if !errors.Is(err, dbusx.ErrNotRunning) {
			t.Errorf("%s read after lys-power ended: %v, want ErrNotRunning", iface, err)
		}
	}
}

func TestAPolicyTheMachineLacksIsUnavailableAndTheOthersAreServed(t *testing.T) {
	bus := dbustest.Start(t)
	runReady(t, newFixture(t), bus)
	off := []string{profile.Interface, sleep.Interface}
	conn := bus.Conn(t)
	for iface, err := range reads(t, conn) {
		if slices.Contains(off, iface) {
			if !errors.Is(err, dbusx.ErrUnavailable) || errors.Is(err, dbusx.ErrNotRunning) {
				t.Errorf("%s, which is off: %v, want ErrUnavailable", iface, err)
			}
		} else if err != nil {
			t.Errorf("%s: %v", iface, err)
		}
	}
	if err := profile.NewClient(conn).SetActive(t.Context(), profile.Balanced); !errors.Is(err, dbusx.ErrUnavailable) {
		t.Errorf("SetActive without a profile to set = %v, want ErrUnavailable", err)
	}
}

func TestAChargePolicyThatCouldNotBeEvaluatedIsFollowedOnceItCan(t *testing.T) {
	f := newFixture(t)
	f.write(t, f.cfg.LimitPath(), "87")
	bus := dbustest.Start(t)
	runReady(t, f, bus)
	conn := bus.Conn(t)
	if _, err := energy.NewClient(conn).Report(t.Context()); err != nil {
		t.Errorf("the energy report beside a charge policy that fails: %v", err)
	}
	states, failures := make(chan charge.State, 4), make(chan error, 4)
	watch, err := charge.NewClient(conn).Follow(t.Context(), func(s charge.State) { states <- s }, func(err error) { failures <- err })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Stop() })
	if err := waittest.For(t, failures, "the charge policy to be missing"); !errors.Is(err, dbusx.ErrUnavailable) {
		t.Errorf("following a charge policy that fails: %v, want ErrUnavailable", err)
	}
	f.write(t, f.cfg.LimitPath(), "90")
	if err := daemon.RequestFull(f.cfg.Paths, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, states, "the charge policy"); got.Limit != charge.Limit90 || got.Reason != charge.ReasonRequested {
		t.Errorf("the first state is %+v, want the full charge asked for at a limit of 90%%", got)
	}
}

func TestAProfileFollowedBeforeTheMachineHadAKnobIsAnnouncedOnceItHas(t *testing.T) {
	f := newFixture(t)
	bus := dbustest.Start(t)
	runReady(t, f, bus)
	client := profile.NewClient(bus.Conn(t))
	active, failures := make(chan profile.Profile, 4), make(chan error, 4)
	watch, err := client.Follow(t.Context(), func(p profile.Profile) { active <- p }, func(err error) { failures <- err })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Stop() })
	if err := waittest.For(t, failures, "the profile to be missing"); !errors.Is(err, dbusx.ErrUnavailable) {
		t.Errorf("following the profile without a knob: %v, want ErrUnavailable", err)
	}
	f.platformProfile(t, "balanced", "low-power balanced performance")
	if err := daemon.RequestFull(f.cfg.Paths, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, active, "the profile taken up"); got != profile.Performance {
		t.Errorf("the profile taken up is %s, want performance on AC", got)
	}
	if got, err := client.Active(t.Context()); err != nil || got != profile.Performance {
		t.Errorf("Active = %s, %v; want performance", got, err)
	}
}

func TestASecondLysPowerFindsTheNameTaken(t *testing.T) {
	bus := dbustest.Start(t)
	dbusxtest.Own(t, bus.Conn(t), powerbus.Name)
	_, done := runFixtureOn(t, newFixture(t), bus, func() error {
		t.Error("a second lys-power reported ready")
		return nil
	})
	if err := waittest.For(t, done, "Run to end"); !errors.Is(err, dbusx.ErrNameTaken) {
		t.Errorf("Run ended with %v, want ErrNameTaken", err)
	}
}

func TestACallerPolkitDoesNotAuthorizeIsRefusedByEachInterface(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("lys-power asks polkit about every caller but root")
	}
	f, bus := everyPolicy(t)
	authority := polkittest.New()
	t.Cleanup(authority.Serve(t, bus.Conn(t)))
	runReady(t, f, bus)
	conn, ctx := bus.Conn(t), t.Context()
	charging, before := charge.NewClient(conn), reads(t, conn)
	for _, err := range before {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, call := range []struct {
		name   string
		action polkit.Action
		do     func() error
	}{
		{"Charge1.SetLimit", daemon.ChargeAction, func() error { return charging.SetLimit(ctx, charge.Limit90) }},
		{"Charge1.ChargeFull", daemon.ChargeAction, func() error { return charging.ChargeFull(ctx) }},
		{"Charge1.SetDeparture", daemon.ChargeAction, func() error { return charging.SetDeparture(ctx, time.Now().Add(time.Hour)) }},
		{"Profile1.SetActive", daemon.ProfileAction, func() error { return profile.NewClient(conn).SetActive(ctx, profile.PowerSaver) }},
		{"Pause1.PickSystem", pauser.SystemAction, func() error { return pause.NewClient(conn).PickSystem(ctx, []string{"docker.service"}) }},
	} {
		asked := len(authority.Checks.Load())
		if err := call.do(); !errors.Is(err, dbusx.ErrRefused) {
			t.Errorf("%s = %v, want ErrRefused", call.name, err)
		}
		checks := authority.Checks.Load()[asked:]
		if len(checks) != 1 || checks[0].Action != call.action {
			t.Errorf("%s asked polkit %+v, want about %s once", call.name, checks, call.action)
		}
	}
	for _, path := range []string{f.cfg.LimitPath(), f.cfg.FullNowPath(), f.cfg.DeparturePath()} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("a refused call wrote %s: %v", path, err)
		}
	}
	if active, err := profile.NewClient(conn).Active(ctx); err != nil || active != profile.Performance {
		t.Errorf("after a refused switch the profile is %q, %v; want performance", active, err)
	}
	if st, err := pause.NewClient(conn).State(ctx); err != nil || len(st.Picks) != 0 {
		t.Errorf("after a refused pick the picks are %+v, %v; want none", st, err)
	}
}

func TestACallersNapReachesNoOtherUsersUnit(t *testing.T) {
	f, bus := everyPolicy(t)
	const unit = "app-other-1.scope"
	other := strconv.Itoa(os.Getuid() + 1)
	mine := strconv.Itoa(os.Getuid())
	for _, uid := range []string{mine, other} {
		if err := os.MkdirAll(filepath.Join(f.cfg.CgroupDir, "user.slice", "user-"+uid+".slice", "user@"+uid+".service"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	scope := filepath.Join(f.cfg.CgroupDir, "user.slice", "user-"+other+".slice", "user@"+other+".service", unit)
	task := filepath.Join(f.cfg.ProcDir, "42")
	for _, dir := range []string{scope, task} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	f.write(t, filepath.Join(scope, "cgroup.threads"), "42\n")
	f.write(t, filepath.Join(task, "status"), "Uid:\t"+other+"\t0\t0\t0\n")
	f.write(t, filepath.Join(task, "timerslack_ns"), "50000")
	runReady(t, f, bus)
	err := nap.NewClient(bus.Conn(t)).SetTimerSlack(t.Context(), unit, nap.NappingSlack)
	if err == nil || powerbus.Absent(err) || !strings.Contains(err.Error(), "no such unit in the user's manager") {
		t.Errorf("napping another user's unit = %v, want it unknown to the caller's manager", err)
	}
	if got, err := os.ReadFile(filepath.Join(task, "timerslack_ns")); err != nil || string(got) != "50000" {
		t.Errorf("another user's thread has slack %q, %v; want it untouched", got, err)
	}
}

type busRule struct {
	Attrs []xml.Attr `xml:",any,attr"`
}

type busPolicy struct {
	Attrs []xml.Attr `xml:",any,attr"`
	Allow []busRule  `xml:"allow"`
	Deny  []busRule  `xml:"deny"`
}

func written(attrs []xml.Attr) string {
	parts := make([]string, len(attrs))
	for i, a := range attrs {
		parts[i] = a.Name.Local + "=" + a.Value
	}
	return strings.Join(parts, " ")
}

// The policy file lets root alone own the name, and every user call each
// method lys-power serves and read each property: nothing else, neither
// a method that is not there nor writing a property.
func TestThePolicyFileAllowsWhatIsServedAndNothingElse(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "dist", powerbus.Name+".conf"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Policies []busPolicy `xml:"policy"`
	}
	if err := xml.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, p := range file.Policies {
		if len(p.Deny) != 0 {
			t.Errorf("the policy for %s denies %v", written(p.Attrs), p.Deny)
		}
		for _, rule := range p.Allow {
			got[written(p.Attrs)] = append(got[written(p.Attrs)], written(rule.Attrs))
		}
	}

	f, bus := everyPolicy(t)
	runReady(t, f, bus)
	conn := bus.Conn(t)
	to := "send_destination=" + powerbus.Name + " send_interface="
	calls := []string{
		to + dbusx.IntrospectableInterface,
		to + dbusx.PropertiesInterface + " send_member=Get",
		to + dbusx.PropertiesInterface + " send_member=GetAll",
	}
	for iface, path := range objects {
		var described string
		if err := conn.Object(powerbus.Name, path).Call(dbusx.MethodIntrospect, 0).Store(&described); err != nil {
			t.Fatalf("introspect %s: %v", path, err)
		}
		var node introspect.Node
		if err := xml.Unmarshal([]byte(described), &node); err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(node.Interfaces, func(served introspect.Interface) bool { return served.Name == iface })
		if i < 0 {
			t.Fatalf("%s does not serve %s:\n%s", path, iface, described)
		}
		for _, m := range node.Interfaces[i].Methods {
			calls = append(calls, to+iface+" send_member="+m.Name)
		}
	}
	want := map[string][]string{"user=root": {"own=" + powerbus.Name}, "context=default": calls}
	for who := range want {
		slices.Sort(want[who])
		slices.Sort(got[who])
		if !slices.Equal(got[who], want[who]) {
			t.Errorf("the policy for %s allows\n%s\nwant\n%s", who, strings.Join(got[who], "\n"), strings.Join(want[who], "\n"))
		}
	}
	if len(got) != len(want) {
		t.Errorf("policies for %d kinds of caller, want root and the default", len(got))
	}
}

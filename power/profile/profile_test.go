package profile_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/power/profile"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type handler struct {
	mu      sync.Mutex
	refuse  bool
	fail    error
	set     []profile.Profile
	callers []profile.Caller
}

func (h *handler) SetActive(_ context.Context, c profile.Caller, p profile.Profile) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.callers = append(h.callers, c)
	if h.refuse {
		return profile.Refusal{Reason: "polkit says no"}
	}
	if h.fail != nil {
		return h.fail
	}
	h.set = append(h.set, p)
	return nil
}

func (h *handler) heard() ([]profile.Profile, []profile.Caller) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.set), slices.Clone(h.callers)
}

func serve(t *testing.T, h profile.Handler, initial profile.Profile) (*dbustest.Bus, *profile.Server) {
	t.Helper()
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	server, unexport, err := profile.Export(conn, h, initial)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unexport)
	dbusxtest.Own(t, conn, powerbus.Name)
	return bus, server
}

func TestParseTakesOnlyTheThreeProfiles(t *testing.T) {
	t.Parallel()
	for _, p := range profile.All() {
		if got, err := profile.Parse(string(p)); err != nil || got != p {
			t.Errorf("Parse(%q) = %q, %v", p, got, err)
		}
	}
	for _, name := range []string{"", "turbo", "Balanced"} {
		if _, err := profile.Parse(name); err == nil {
			t.Errorf("Parse(%q) took it", name)
		}
	}
}

func TestNextStepsThroughEveryProfileAndStartsOver(t *testing.T) {
	t.Parallel()
	for p, want := range map[profile.Profile]profile.Profile{
		profile.PowerSaver:  profile.Balanced,
		profile.Balanced:    profile.Performance,
		profile.Performance: profile.PowerSaver,
	} {
		if got := p.Next(); got != want {
			t.Errorf("after %s comes %s, want %s", p, got, want)
		}
	}
}

func TestSetActiveReachesTheHandlerWithItsCaller(t *testing.T) {
	h := &handler{}
	bus, _ := serve(t, h, profile.Balanced)
	if err := profile.NewClient(bus.Conn(t)).SetActive(t.Context(), profile.PowerSaver); err != nil {
		t.Fatal(err)
	}
	set, callers := h.heard()
	if !slices.Equal(set, []profile.Profile{profile.PowerSaver}) {
		t.Errorf("set %v", set)
	}
	uid, pid := intconv.Must[uint32](os.Getuid()), intconv.Must[uint32](os.Getpid())
	if len(callers) != 1 || callers[0].UID != uid || callers[0].PID != pid {
		t.Errorf("callers %+v", callers)
	}
}

func TestAnUnknownProfileIsRefusedBeforeTheHandler(t *testing.T) {
	h := &handler{}
	bus, _ := serve(t, h, profile.Balanced)
	err := bus.Conn(t).Object(powerbus.Name, profile.ServicePath).Call(profile.Interface+"."+profile.SetActiveMethod, 0, "turbo").Err
	if dbusxtest.ErrorName(err) != dbusx.NameInvalidArgs {
		t.Errorf("turbo: %v", err)
	}
	if _, callers := h.heard(); len(callers) != 0 {
		t.Errorf("the handler heard %d refused calls", len(callers))
	}
}

func TestARefusalIsRefusedAndAFailureFails(t *testing.T) {
	refusing := &handler{refuse: true}
	bus, _ := serve(t, refusing, profile.Balanced)
	if err := profile.NewClient(bus.Conn(t)).SetActive(t.Context(), profile.Performance); dbusxtest.ErrorName(err) != dbusx.NameRefused || !errors.Is(err, dbusx.ErrRefused) {
		t.Errorf("a refused switch: %v", err)
	}
	failing := &handler{fail: errors.New("write platform_profile: device busy")}
	bus, _ = serve(t, failing, profile.Balanced)
	err := profile.NewClient(bus.Conn(t)).SetActive(t.Context(), profile.Performance)
	if dbusxtest.ErrorName(err) != dbusx.NameFailed {
		t.Errorf("a failed switch: %v", err)
	}
}

func TestTheActiveProfileCrossesTheBusAndChangesAreAnnounced(t *testing.T) {
	bus, server := serve(t, &handler{}, profile.Performance)
	client := profile.NewClient(bus.Conn(t))
	if got, err := client.Active(t.Context()); err != nil || got != profile.Performance {
		t.Fatalf("Active = %q, %v", got, err)
	}
	profiles := dbusxtest.Following(t, client.Follow)
	if got := waittest.For(t, profiles, "the profile now"); got != profile.Performance {
		t.Errorf("following starts with %q, want %q", got, profile.Performance)
	}
	for _, step := range []struct {
		publish []profile.Profile
		want    profile.Profile
	}{
		{[]profile.Profile{profile.PowerSaver}, profile.PowerSaver},
		{[]profile.Profile{profile.PowerSaver, profile.Balanced}, profile.Balanced},
	} {
		for _, p := range step.publish {
			server.Publish(p)
		}
		if got := waittest.For(t, profiles, "the profile announced"); got != step.want {
			t.Errorf("announced %q, want %q: an unchanged profile is not announced", got, step.want)
		}
	}
}

package nightlightipc

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/waittest"
)

// fakeControl records what it is asked, and fails with refusal.
type fakeControl struct {
	mu      sync.Mutex
	asked   []string
	refusal error
	// switched runs as the night light is switched.
	switched func(on bool)
}

func (c *fakeControl) ask(what string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = append(c.asked, what)
	return c.refusal
}

func (c *fakeControl) SetEnabled(on bool) error {
	if c.switched != nil {
		c.switched(on)
	}
	return c.ask(fmt.Sprintf("enabled %v", on))
}

func (c *fakeControl) Preview(kelvin uint32) error { return c.ask(fmt.Sprintf("preview %d", kelvin)) }

func (c *fakeControl) refuse(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refusal = err
}

func (c *fakeControl) requireAsked(t *testing.T, want ...string) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !slices.Equal(c.asked, want) {
		t.Errorf("asked for %q, want %q", c.asked, want)
	}
}

func serveControl(t *testing.T, control Control) (*Daemon, *Client) {
	t.Helper()
	d := NewDaemon(control)
	return d, serve(t, d)
}

func serve(t *testing.T, d *Daemon) *Client {
	t.Helper()
	bus := dbustest.Start(t)
	shellbustest.Serve(t, bus.Conn(t), d.Export)
	return NewClient(bus.Conn(t))
}

func TestASwitchIsPublishedBeforeItIsAnswered(t *testing.T) {
	var d *Daemon
	on := Status{Enabled: true, Temperature: 3400}
	control := &fakeControl{switched: func(enabled bool) {
		if enabled {
			d.Show(on)
			return
		}
		d.Show(Status{})
	}}
	d = NewDaemon(control)
	client := serve(t, d)
	for _, c := range []struct {
		on   bool
		want Status
	}{{true, on}, {false, Status{}}} {
		if err := client.SetEnabled(t.Context(), c.on); err != nil {
			t.Fatal(err)
		}
		if got, err := client.Status(t.Context()); err != nil || got != c.want {
			t.Errorf("once switched %v the night light is %+v, %v; want %+v", c.on, got, err, c.want)
		}
	}
	control.requireAsked(t, "enabled true", "enabled false")
}

func TestTheTemperatureIsAnnouncedWithTheSwitchAndOnlyWhenItMoves(t *testing.T) {
	d, client := serveControl(t, &fakeControl{})
	seen := dbusxtest.Following(t, client.Follow)
	requireNext := func(want Status) {
		t.Helper()
		if got := waittest.For(t, seen, "the night light"); got != want {
			t.Fatalf("followed %+v, want %+v", got, want)
		}
	}
	requireNext(Status{})
	d.Show(Status{})
	d.Show(Status{Enabled: true, Temperature: 6500})
	requireNext(Status{Enabled: true, Temperature: 6500})
	d.Show(Status{Enabled: true, Temperature: 6500})
	d.Show(Status{Enabled: true, Temperature: 6499})
	requireNext(Status{Enabled: true, Temperature: 6499})
	d.Show(Status{})
	requireNext(Status{})
}

func TestOnlyATemperatureInRangeIsPreviewed(t *testing.T) {
	control := &fakeControl{}
	_, client := serveControl(t, control)
	if err := client.Preview(t.Context(), 3200); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []uint32{0, MinTemp - 1, MaxTemp + 1} {
		if err := client.Preview(t.Context(), bad); !errors.Is(err, dbusx.ErrInvalidArgs) || !strings.Contains(err.Error(), "outside") {
			t.Errorf("Preview(%d) = %v, want the range refused", bad, err)
		}
	}
	control.requireAsked(t, "preview 3200")
	if status, err := client.Status(t.Context()); err != nil || status != (Status{}) {
		t.Errorf("a preview left the status %+v, %v", status, err)
	}
}

func TestWhatKeepsTheTintOffIsNamed(t *testing.T) {
	control := &fakeControl{}
	_, client := serveControl(t, control)
	for _, c := range []struct{ why, is error }{
		{dbusx.ErrUnavailable.Errorf("the compositor has no colour protocol"), dbusx.ErrUnavailable},
		{dbusx.ErrRefused.Errorf("another program has the colours"), dbusx.ErrRefused},
	} {
		control.refuse(c.why)
		for what, err := range map[string]error{
			"switching":  client.SetEnabled(t.Context(), true),
			"previewing": client.Preview(t.Context(), 3000),
		} {
			if !errors.Is(err, c.is) || !strings.Contains(err.Error(), c.why.Error()) {
				t.Errorf("%s: %v, want %q as %v", what, err, c.why, c.is)
			}
		}
	}
}

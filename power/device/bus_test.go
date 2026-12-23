package device_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/device"
	"github.com/stubbedev/lys/power/powerbus"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

type machine struct {
	knobs device.Knobs
	wake  device.WakeSources
	err   error
}

func (m machine) Knobs(context.Context) (device.Knobs, error) { return m.knobs, m.err }

func (m machine) WakeSources(context.Context) (device.WakeSources, error) { return m.wake, m.err }

func reach(t *testing.T, m machine) *device.Client {
	t.Helper()
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	unexport, err := device.Export(conn, m)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unexport)
	dbusxtest.Own(t, conn, powerbus.Name)
	return device.NewClient(bus.Conn(t))
}

func TestEveryWordCrossesTheBus(t *testing.T) {
	want := machine{
		knobs: device.Knobs{Mode: device.ModeAlways, Rivals: []device.Rival{device.TLP, device.AutoCpufreq, device.Tuned}},
		wake:  device.WakeSources{USB: device.WakeBattery},
	}
	for kind := device.RuntimePM; kind <= device.NVMeAPST; kind++ {
		want.knobs.Knobs = append(want.knobs.Knobs, device.Knob{Kind: kind, Subject: "1-1", Current: "on", Want: "auto", Reason: device.Managed})
	}
	for reason := device.Managed; reason <= device.APSTAbsent; reason++ {
		if reason.Explanation() == "" {
			t.Errorf("%s has no explanation", reason)
		}
		want.knobs.Knobs = append(want.knobs.Knobs, device.Knob{Kind: device.USBAutosuspend, Subject: "1-2", Current: "on", Reason: reason})
	}
	for kind := device.WakeACPI; kind <= device.WakeUSBUnplaced; kind++ {
		want.wake.Sources = append(want.wake.Sources, device.WakeSource{Kind: kind, Name: "XHC", Product: "Receiver", Deepest: "S3", Nodes: []string{"pci:0000:00:14.0"}})
	}
	client := reach(t, want)
	if got, err := client.Knobs(t.Context()); err != nil || !reflect.DeepEqual(got, want.knobs) {
		t.Errorf("the knobs: got %+v, %v; want %+v", got, err, want.knobs)
	}
	if got, err := client.WakeSources(t.Context()); err != nil || !reflect.DeepEqual(got, want.wake) {
		t.Errorf("the wake sources: got %+v, %v; want %+v", got, err, want.wake)
	}
}

func TestHardwareThatCannotBeReadIsAnError(t *testing.T) {
	client := reach(t, machine{err: errors.New("reading sysfs: input/output error")})
	_, knobs := client.Knobs(t.Context())
	_, wake := client.WakeSources(t.Context())
	for what, err := range map[string]error{"knobs": knobs, "wake sources": wake} {
		if dbusxtest.ErrorName(err) != dbusx.NameFailed || powerbus.Absent(err) {
			t.Errorf("%s: %v, want the failure of a running lys-power", what, err)
		}
	}
}

type knob struct{ Kind, Subject, Current, Want, Reason string }

type knobs struct {
	Mode   string
	Rivals []string
	Knobs  []knob
}

type source struct {
	Kind, Name, Product, Deepest string
	Nodes                        []string
}

type sources struct {
	USB     string
	Sources []source
}

type stranger struct {
	knobs   knobs
	sources sources
}

func (s stranger) ListKnobs() (knobs, *dbus.Error) { return s.knobs, nil }

func (s stranger) ListWakeSources() (sources, *dbus.Error) { return s.sources, nil }

func TestAWordNobodyDeclaredIsAnError(t *testing.T) {
	for name, tc := range map[string]stranger{
		"policy":  {knobs{Mode: "sometimes"}, sources{USB: "sometimes"}},
		"rival":   {knobs{Mode: "battery", Rivals: []string{"laptop-mode"}}, sources{USB: "sometimes"}},
		"kind":    {knobs{Mode: "battery", Knobs: []knob{{Kind: "fan", Reason: "managed"}}}, sources{USB: "keep", Sources: []source{{Kind: "serial"}}}},
		"reason":  {knobs{Mode: "battery", Knobs: []knob{{Kind: "runtime-pm", Reason: "tired"}}}, sources{USB: "keep", Sources: []source{{Kind: "serial"}}}},
		"nothing": {},
	} {
		t.Run(name, func(t *testing.T) {
			bus := dbustest.Start(t)
			conn := bus.Conn(t)
			unexport, err := dbusx.Service{Name: powerbus.Name, Path: device.ServicePath, Interface: device.Interface, Methods: tc}.Export(conn)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(unexport)
			dbusxtest.Own(t, conn, powerbus.Name)
			client := device.NewClient(bus.Conn(t))
			if got, err := client.Knobs(t.Context()); err == nil {
				t.Errorf("the knobs are %+v, want an error", got)
			}
			if got, err := client.WakeSources(t.Context()); err == nil {
				t.Errorf("the wake sources are %+v, want an error", got)
			}
		})
	}
}

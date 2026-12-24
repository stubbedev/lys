// Package bluetooth is the operations on Bluetooth: the adapter of the
// computer and the devices around it.
package bluetooth

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
)

// Noun is `lysctl bluetooth`.
func Noun(c *dial.Connections) op.Noun { return noun(onBlueZ(c)) }

func noun(on op.Service[radio]) op.Noun {
	return op.Noun{
		Name:    "bluetooth",
		Area:    op.System,
		Summary: "The Bluetooth adapter and the devices around it",
		Declare: func() []op.Operation {
			return []op.Operation{
				status(on), power(on), discoverable(on), name(on),
				list(on), show(on), scan(on), connect(on), disconnect(on), trust(on), rename(on), forget(on),
				watch(on),
			}
		},
	}
}

// Device is a Bluetooth device in reach, or one that was paired.
type Device struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	// Kind is what the device says it is, as in audio-headset.
	Kind      string `json:"kind,omitempty"`
	Connected bool   `json:"connected"`
	Paired    bool   `json:"paired"`
	Trusted   bool   `json:"trusted"`
	// Battery is in percent, nil for a device that does not tell.
	Battery *int `json:"battery,omitempty"`
	// Signal is in dBm, nil for a device that is not heard now.
	Signal *int `json:"signal_dbm,omitempty"`

	// itself is the name the device gives itself, whatever it was renamed to;
	// empty for one that gives none.
	itself string
}

func (d Device) isConnected() bool { return d.Connected }

func (d Device) called(name string) bool {
	return strings.EqualFold(d.Address, name) || strings.EqualFold(d.Name, name)
}

func (d Device) candidate() op.Candidate { return op.Candidate{Value: d.Address, Help: d.Name} }

func (d Device) state() op.Value {
	switch {
	case d.Connected:
		return op.Text("connected").In(op.Good)
	case d.Paired:
		return op.Text("paired")
	default:
		return op.Text("new").In(op.Muted)
	}
}

func (d Device) battery() op.Value {
	if d.Battery == nil {
		return op.Value{Number: true}
	}
	return op.Percent(*d.Battery)
}

func (d Device) signal() op.Value {
	if d.Signal == nil {
		return op.Value{Number: true}
	}
	return op.Value{Text: fmt.Sprintf("%d dBm", *d.Signal), Number: true}
}

func (d Device) answer() op.Document { return op.Answer(op.Text(d.Name), d.state(), d.battery()) }

var deviceFields = op.Fields[Device]{
	{Label: "Device", Value: func(d Device) op.Value { return op.Text(d.Name) }},
	{Label: "State", Value: Device.state},
	{Label: "Battery", Value: Device.battery},
	{Label: "Address", Value: func(d Device) op.Value { return op.Text(d.Address).In(op.Muted) }},
}

// moreFields is what show adds to the fields of a list.
var moreFields = op.Fields[Device]{
	{Label: "Trusted", Value: func(d Device) op.Value { return op.YesNo(d.Trusted) }},
	{Label: "Kind", Value: func(d Device) op.Value { return op.Text(d.Kind) }},
	{Label: "Signal", Value: Device.signal},
}

func (d Device) details() op.Document { return slices.Concat(deviceFields, moreFields).Record(d) }

// Status is the adapter of the computer and what is connected to it.
type Status struct {
	Powered      bool     `json:"powered"`
	Name         string   `json:"name"`
	Address      string   `json:"address"`
	Discoverable bool     `json:"discoverable"`
	Scanning     bool     `json:"scanning"`
	Connected    []Device `json:"connected"`
}

var statusFields = op.Fields[Status]{
	{Label: "Bluetooth", Value: func(s Status) op.Value { return switched.Value(s.Powered) }},
	{Label: "Connected", Value: Status.connected},
	{Label: "Name", Value: func(s Status) op.Value { return op.Text(s.Name) }},
	{Label: "Discoverable", Value: func(s Status) op.Value { return op.YesNo(s.Discoverable) }},
	{Label: "Scanning", Value: func(s Status) op.Value { return op.YesNo(s.Scanning) }},
	{Label: "Address", Value: func(s Status) op.Value { return op.Text(s.Address).In(op.Muted) }},
}

func (s Status) connected() op.Value {
	names := make([]string, len(s.Connected))
	for i, device := range s.Connected {
		names[i] = device.Name
	}
	return op.Text(strings.Join(names, ", "))
}

func (s Status) line() op.Document {
	return op.Answer(switched.Value(s.Powered), s.connected(), op.If(s.Scanning, op.Text("scanning").In(op.Muted)))
}

func status(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: "Show the adapter and what is connected",
		Run: func(ctx context.Context, r radio, _ op.None) (Status, error) {
			state, err := r.State(ctx)
			return state.Status, err
		},
		View: statusFields.Record,
	})
}

func watch(on op.Service[radio]) op.Operation {
	return op.Watch(on, op.WatchSpec[radio, op.None, Status]{
		Verb:    "watch",
		Summary: "Print the status now and whenever it changes",
		Run: func(ctx context.Context, r radio, _ op.None) iter.Seq2[Status, error] {
			return distinct.Of(r.Follow(ctx), State.status)
		},
		View: Status.line,
	})
}

// Power is whether the adapter is on.
type Power struct {
	Powered bool `json:"powered"`
}

func power(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, *op.Switch, Power]{
		Verb: "power", Effect: op.Write,
		Summary: "Print whether Bluetooth is on, or turn it on or off",
		Help:    "Without STATE the power is printed.",
		Params:  switchParams("Turn it on or off, or switch between the two"),
		Run: func(ctx context.Context, r radio, to *op.Switch) (Power, error) {
			powered, err := switched.Change(ctx, to, statusOf(r, func(s Status) bool { return s.Powered }), r.SetPowered)
			return Power{Powered: powered}, err
		},
		View: func(p Power) op.Document { return op.Answer(switched.Value(p.Powered)) },
	})
}

// Discoverable is whether other devices can find the computer.
type Discoverable struct {
	Discoverable bool `json:"discoverable"`
}

func discoverable(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, *op.Switch, Discoverable]{
		Verb: "discoverable", Effect: op.Write,
		Summary: "Print or set whether other devices can find this computer",
		Help:    "Without STATE it is printed. The adapter turns it off by itself after a while.",
		Params:  switchParams("Let them find it or not, or switch between the two"),
		Run: func(ctx context.Context, r radio, to *op.Switch) (Discoverable, error) {
			found, err := switched.Change(ctx, to, statusOf(r, func(s Status) bool { return s.Discoverable }), r.SetDiscoverable)
			return Discoverable{Discoverable: found}, err
		},
		View: func(d Discoverable) op.Document { return op.Answer(switched.Value(d.Discoverable)) },
	})
}

func switchParams(help string) func(**op.Switch) []op.Param {
	return func(to **op.Switch) []op.Param { return []op.Param{switched.Param(to, help)} }
}

func statusOf(r radio, what func(Status) bool) func(context.Context) (bool, error) {
	return func(ctx context.Context) (bool, error) {
		state, err := r.State(ctx)
		return what(state.Status), err
	}
}

// Name is what other devices see the computer as.
type Name struct {
	Name string `json:"name"`
}

func name(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, string, Name]{
		Verb: "name", Effect: op.Write,
		Summary: "Print or set the name other devices see",
		Help:    "Without NAME the name is printed.",
		Params: func(to *string) []op.Param {
			return []op.Param{op.OptionalArg("name", to, "What to call this computer")}
		},
		Run: func(ctx context.Context, r radio, to string) (Name, error) {
			if to != "" {
				return Name{Name: to}, r.SetName(ctx, to)
			}
			state, err := r.State(ctx)
			return Name{Name: state.Name}, err
		},
		View: func(n Name) op.Document { return op.Answer(op.Text(n.Name)) },
	})
}

func list(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, op.None, []Device]{
		Verb: "list", Effect: op.Read,
		Summary: "List the devices and mark the connected ones",
		Help:    "The devices are those that were paired and those heard of late; scan listens for more.",
		Run:     func(ctx context.Context, r radio, _ op.None) ([]Device, error) { return devices(ctx, r) },
		View:    deviceFields.Table("There are no devices.", Device.isConnected),
	})
}

func devices(ctx context.Context, r radio) ([]Device, error) {
	state, err := r.State(ctx)
	return state.Devices, err
}

const (
	scanTime = 10 * time.Second
	// longestScan leaves an operation the time to answer.
	longestScan = 20 * time.Second
)

func scan(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, time.Duration, []Device]{
		Verb: "scan", Effect: op.Write,
		Summary: "Listen for devices and list them",
		Help:    "A device tells of itself only while it is on and ready to pair.",
		Params: func(d *time.Duration) []op.Param {
			*d = scanTime
			return []op.Param{op.Flag("for", d, "How long to listen, at most "+longestScan.String())}
		},
		Run: func(ctx context.Context, r radio, d time.Duration) ([]Device, error) {
			if d <= 0 || d > longestScan {
				return nil, op.Errorf(op.Misused, "%s is not a time to listen for, which is at most %s", d, longestScan)
			}
			return r.Scan(ctx, d)
		},
		View: deviceFields.Table("No device was heard.", Device.isConnected),
	})
}

// deviceParam names a device, completed from those that fit.
func deviceParam(on op.Service[radio], into *string, fits func(Device) bool) op.Param {
	return op.Arg("device", into, "The name or the address of a device, as list shows them").
		Completing(named.Completing(on, func(ctx context.Context, r radio) ([]Device, error) {
			devices, err := devices(ctx, r)
			return slices.DeleteFunc(devices, func(d Device) bool { return !fits(d) }), err
		}, Device.candidate))
}

func anyDevice(Device) bool { return true }

// identity tells which device it is, for a question about it: a rename does not
// hide what the device calls itself.
func (d Device) identity() string {
	identity := strconv.Quote(d.Name)
	switch d.itself {
	case d.Name:
	case "":
		identity += ", which does not give its name"
	default:
		identity += ", which calls itself " + strconv.Quote(d.itself)
	}
	return identity + " (" + strings.Join(slices.DeleteFunc([]string{d.Kind, d.Address}, func(s string) bool { return s == "" }), ", ") + ")"
}

// admission is what connecting the device asks a person that a program does
// it for.
func (d Device) admission() string {
	switch {
	case d.Connected || d.Paired && d.Trusted:
		return ""
	case d.Paired:
		return "Connect " + d.identity() + "? It is paired, but not trusted."
	}
	return "Pair with " + d.identity() + "? From then on it connects without asking, and a keyboard or a mouse controls this computer."
}

func find(ctx context.Context, r radio, name string) (Device, error) {
	devices, err := devices(ctx, r)
	if err != nil {
		return Device{}, err
	}
	return named.One(named.Kind{Word: "device", Key: "address"}, devices, name, Device.called)
}

// onDevice declares an operation on one device: what is done to it and the
// device as it is then.
func onDevice(on op.Service[radio], spec op.Spec[radio, string, Device], fits func(Device) bool, do func(context.Context, radio, *Device) error) op.Operation {
	spec.Params = func(name *string) []op.Param { return []op.Param{deviceParam(on, name, fits)} }
	spec.Run = func(ctx context.Context, r radio, name string) (Device, error) {
		device, err := find(ctx, r, name)
		if err != nil {
			return Device{}, err
		}
		return device, do(ctx, r, &device)
	}
	return op.New(on, spec)
}

func show(on op.Service[radio]) op.Operation {
	return onDevice(on, op.Spec[radio, string, Device]{
		Verb: "show", Effect: op.Read,
		Summary: "Show a device, its battery and its signal",
		View:    Device.details,
	}, anyDevice, func(context.Context, radio, *Device) error { return nil })
}

func connect(on op.Service[radio]) op.Operation {
	return onDevice(on, op.Spec[radio, string, Device]{
		Verb: "connect", Effect: op.Write,
		Summary:      "Connect a device, pairing it first if it is new",
		Help:         "The desktop asks for the code when pairing needs one. A device that was never paired has to be ready to pair and heard by scan just before.",
		WaitsForUser: true,
		Consent: func(ctx context.Context, r radio, name *string) (string, error) {
			device, err := find(ctx, r, *name)
			if err != nil {
				return "", err
			}
			*name = device.Address
			return device.admission(), nil
		},
		View: Device.answer,
	}, func(d Device) bool { return !d.Connected }, func(ctx context.Context, r radio, d *Device) error {
		if d.Connected {
			return nil
		}
		d.Connected, d.Paired, d.Trusted = true, true, d.Trusted || !d.Paired
		return r.Connect(ctx, d.Address)
	})
}

func disconnect(on op.Service[radio]) op.Operation {
	return onDevice(on, op.Spec[radio, string, Device]{
		Verb: "disconnect", Effect: op.Write,
		Summary: "Disconnect a device, which stays paired",
		View:    Device.answer,
	}, Device.isConnected, func(ctx context.Context, r radio, d *Device) error {
		d.Connected, d.Battery = false, nil
		return r.Disconnect(ctx, d.Address)
	})
}

func forget(on op.Service[radio]) op.Operation {
	return onDevice(on, op.Spec[radio, string, Device]{
		Verb: "forget", Effect: op.Destructive,
		Summary: "Remove a device and its pairing",
		Help:    "To use the device again it has to be paired again.",
		Confirm: func(name string) string { return fmt.Sprintf("Forget %s and its pairing?", name) },
		View:    func(d Device) op.Document { return op.Answer(op.Text("forgot " + d.Name)) },
	}, func(d Device) bool { return d.Paired }, func(ctx context.Context, r radio, d *Device) error {
		return r.Forget(ctx, d.Address)
	})
}

// Trust is whether a device may connect without the desktop asking.
type Trust struct {
	Trusted bool `json:"trusted"`
}

type trustParams struct {
	Device string
	To     *op.Switch
}

func trust(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, trustParams, Trust]{
		Verb: "trust", Effect: op.Write,
		Summary: "Print or set whether a device connects without asking",
		Help:    "Without STATE it is printed.",
		Params: func(p *trustParams) []op.Param {
			return []op.Param{
				deviceParam(on, &p.Device, anyDevice),
				switched.Param(&p.To, "Trust it or not, or switch between the two"),
			}
		},
		Run: func(ctx context.Context, r radio, p trustParams) (Trust, error) {
			device, err := find(ctx, r, p.Device)
			if err != nil {
				return Trust{}, err
			}
			trusted, err := switched.Change(ctx, p.To,
				func(context.Context) (bool, error) { return device.Trusted, nil },
				func(ctx context.Context, trusted bool) error { return r.SetTrusted(ctx, device.Address, trusted) })
			return Trust{Trusted: trusted}, err
		},
		View: func(t Trust) op.Document { return op.Answer(switched.Value(t.Trusted)) },
	})
}

type renameParams struct {
	Device string
	Name   string
}

func rename(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, renameParams, Device]{
		Verb: "rename", Effect: op.Write,
		Summary: "Give a device a name of your own",
		Params: func(p *renameParams) []op.Param {
			return []op.Param{deviceParam(on, &p.Device, anyDevice), op.Arg("name", &p.Name, "What to call it")}
		},
		Run: func(ctx context.Context, r radio, p renameParams) (Device, error) {
			device, err := find(ctx, r, p.Device)
			if err != nil {
				return Device{}, err
			}
			device.Name = p.Name
			return device, r.Rename(ctx, device.Address, p.Name)
		},
		View: Device.answer,
	})
}

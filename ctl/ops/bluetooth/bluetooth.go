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
	"github.com/stubbedev/lys/ctl/locale"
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
		Summary: locale.Key("bluetooth-summary"),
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

func (d Device) candidate() op.Candidate {
	return op.Candidate{Value: d.Address, Help: locale.Verbatim(d.Name)}
}

func (d Device) state() op.Value {
	switch {
	case d.Connected:
		return op.Message(locale.Key("bluetooth-connected")).In(op.Good)
	case d.Paired:
		return op.Message(locale.Key("bluetooth-paired"))
	default:
		return op.Message(locale.Key("bluetooth-new")).In(op.Muted)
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
	{Label: "ctl-label-device", Value: func(d Device) op.Value { return op.Text(d.Name) }},
	{Label: "ctl-label-state", Value: Device.state},
	{Label: "bluetooth-label-battery", Value: Device.battery},
	{Label: "ctl-label-address", Value: func(d Device) op.Value { return op.Text(d.Address).In(op.Muted) }},
}

// moreFields is what show adds to the fields of a list.
var moreFields = op.Fields[Device]{
	{Label: "bluetooth-label-trusted", Value: func(d Device) op.Value { return op.YesNo(d.Trusted) }},
	{Label: "ctl-label-kind", Value: func(d Device) op.Value { return op.Text(d.Kind) }},
	{Label: "bluetooth-label-signal", Value: Device.signal},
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
	{Label: "bluetooth-label-bluetooth", Value: func(s Status) op.Value { return switched.Value(s.Powered) }},
	{Label: "bluetooth-label-connected", Value: Status.connected},
	{Label: "ctl-label-name", Value: func(s Status) op.Value { return op.Text(s.Name) }},
	{Label: "bluetooth-label-discoverable", Value: func(s Status) op.Value { return op.YesNo(s.Discoverable) }},
	{Label: "bluetooth-label-scanning", Value: func(s Status) op.Value { return op.YesNo(s.Scanning) }},
	{Label: "ctl-label-address", Value: func(s Status) op.Value { return op.Text(s.Address).In(op.Muted) }},
}

func (s Status) connected() op.Value {
	names := make([]string, len(s.Connected))
	for i, device := range s.Connected {
		names[i] = device.Name
	}
	return op.Text(strings.Join(names, ", "))
}

func (s Status) line() op.Document {
	return op.Answer(switched.Value(s.Powered), s.connected(), op.If(s.Scanning, op.Message(locale.Key("bluetooth-scanning")).In(op.Muted)))
}

func status(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: locale.Key("bluetooth-status"),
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
		Summary: locale.Key("bluetooth-watch"),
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
		Summary: locale.Key("bluetooth-power"),
		Help:    locale.Key("bluetooth-power-help"),
		Params:  switchParams("bluetooth-power-state"),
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
		Summary: locale.Key("bluetooth-discoverable"),
		Help:    locale.Key("bluetooth-discoverable-help"),
		Params:  switchParams("bluetooth-discoverable-state"),
		Run: func(ctx context.Context, r radio, to *op.Switch) (Discoverable, error) {
			found, err := switched.Change(ctx, to, statusOf(r, func(s Status) bool { return s.Discoverable }), r.SetDiscoverable)
			return Discoverable{Discoverable: found}, err
		},
		View: func(d Discoverable) op.Document { return op.Answer(switched.Value(d.Discoverable)) },
	})
}

func switchParams(help locale.Key) func(**op.Switch) []op.Param {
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
		Summary: locale.Key("bluetooth-name"),
		Help:    locale.Key("bluetooth-name-help"),
		Params: func(to *string) []op.Param {
			return []op.Param{op.OptionalArg("name", to, locale.Key("bluetooth-name-name"))}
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
		Summary: locale.Key("bluetooth-list"),
		Help:    locale.Key("bluetooth-list-help"),
		Run:     func(ctx context.Context, r radio, _ op.None) ([]Device, error) { return devices(ctx, r) },
		View:    deviceFields.Table(locale.Key("bluetooth-list-empty"), Device.isConnected),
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
		Summary: locale.Key("bluetooth-scan"),
		Help:    locale.Key("bluetooth-scan-help"),
		Params: func(d *time.Duration) []op.Param {
			*d = scanTime
			return []op.Param{op.Flag("for", d, locale.Say("bluetooth-scan-for", locale.Str("longest", longestScan.String())))}
		},
		Run: func(ctx context.Context, r radio, d time.Duration) ([]Device, error) {
			if d <= 0 || d > longestScan {
				return nil, op.Fail(op.Misused, "bluetooth-error-scan-time", locale.Str("time", d.String()), locale.Str("longest", longestScan.String()))
			}
			return r.Scan(ctx, d)
		},
		View: deviceFields.Table(locale.Key("bluetooth-scan-empty"), Device.isConnected),
	})
}

// deviceParam names a device, completed from those that fit.
func deviceParam(on op.Service[radio], into *string, fits func(Device) bool) op.Param {
	return op.Arg("device", into, locale.Key("bluetooth-param-device")).
		Completing(named.Completing(on, func(ctx context.Context, r radio) ([]Device, error) {
			devices, err := devices(ctx, r)
			return slices.DeleteFunc(devices, func(d Device) bool { return !fits(d) }), err
		}, Device.candidate))
}

func anyDevice(Device) bool { return true }

// identity tells which device it is, for a question about it: a rename does not
// hide what the device calls itself.
func (d Device) identity() locale.Text {
	name := locale.Str("name", strconv.Quote(d.Name))
	details := locale.Str("details", strings.Join(slices.DeleteFunc([]string{d.Kind, d.Address}, func(s string) bool { return s == "" }), ", "))
	switch d.itself {
	case d.Name:
		return locale.Say("bluetooth-identity", name, details)
	case "":
		return locale.Say("bluetooth-identity-nameless", name, details)
	default:
		return locale.Say("bluetooth-identity-renamed", name, locale.Str("itself", strconv.Quote(d.itself)), details)
	}
}

// admission is what connecting the device asks a person that a program does
// it for.
func (d Device) admission() locale.Text {
	switch {
	case d.Connected || d.Paired && d.Trusted:
		return nil
	case d.Paired:
		return locale.Say("bluetooth-consent-connect", locale.Said("device", d.identity()))
	}
	return locale.Say("bluetooth-consent-pair", locale.Said("device", d.identity()))
}

func find(ctx context.Context, r radio, name string) (Device, error) {
	devices, err := devices(ctx, r)
	if err != nil {
		return Device{}, err
	}
	return named.One(named.Kind{NoneCalled: "bluetooth-error-no-device", SeveralCalled: "bluetooth-error-several-devices"}, devices, name, Device.called)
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
		Summary: locale.Key("bluetooth-show"),
		View:    Device.details,
	}, anyDevice, func(context.Context, radio, *Device) error { return nil })
}

func connect(on op.Service[radio]) op.Operation {
	return onDevice(on, op.Spec[radio, string, Device]{
		Verb: "connect", Effect: op.Write,
		Summary:      locale.Key("bluetooth-connect"),
		Help:         locale.Key("bluetooth-connect-help"),
		WaitsForUser: true,
		Consent: func(ctx context.Context, r radio, name *string) (locale.Text, error) {
			device, err := find(ctx, r, *name)
			if err != nil {
				return nil, err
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
		Summary: locale.Key("bluetooth-disconnect"),
		View:    Device.answer,
	}, Device.isConnected, func(ctx context.Context, r radio, d *Device) error {
		d.Connected, d.Battery = false, nil
		return r.Disconnect(ctx, d.Address)
	})
}

func forget(on op.Service[radio]) op.Operation {
	return onDevice(on, op.Spec[radio, string, Device]{
		Verb: "forget", Effect: op.Destructive,
		Summary: locale.Key("bluetooth-forget"),
		Help:    locale.Key("bluetooth-forget-help"),
		Confirm: func(name string) locale.Text {
			return locale.Say("bluetooth-forget-confirm", locale.Str("device", name))
		},
		View: func(d Device) op.Document {
			return op.Answer(op.Message(locale.Say("bluetooth-forgot", locale.Str("device", d.Name))))
		},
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
		Summary: locale.Key("bluetooth-trust"),
		Help:    locale.Key("bluetooth-trust-help"),
		Params: func(p *trustParams) []op.Param {
			return []op.Param{
				deviceParam(on, &p.Device, anyDevice),
				switched.Param(&p.To, locale.Key("bluetooth-trust-state")),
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
		Summary: locale.Key("bluetooth-rename"),
		Params: func(p *renameParams) []op.Param {
			return []op.Param{deviceParam(on, &p.Device, anyDevice), op.Arg("name", &p.Name, locale.Key("bluetooth-rename-name"))}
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

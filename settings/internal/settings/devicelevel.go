package settings

import (
	"context"
	"fmt"
	"log"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/cava"
	"github.com/stubbedev/lys/ui/widget"
)

// deviceLevel is the live level of an audio device: the Sound page's meter,
// fed by a capture of the device at the meter's rate. The connection is made
// off the loop, and the capture lives until the page drops it.
type deviceLevel struct {
	onBox
	meter   *levelMeter
	state   *inlineState
	svc     *pulse.Service
	capture *pulse.Capture
	// want is the device to record, nil while there is none; held is the
	// one capture records.
	want   *pulse.CaptureTarget
	held   pulse.CaptureTarget
	closed bool
}

func newDeviceLevel(k *kit) *deviceLevel {
	t := locale.T()
	d := &deviceLevel{meter: newLevelMeter(k), state: k.inlineState()}
	d.root = rootBox{gapBox(widget.Column), owned{d}}
	d.meter.SetAccessibleName(t.Get("settings-device-level"))
	d.meter.SetTooltip(t.Get("settings-device-level"))
	d.root.Append(d.meter, false)
	asyncAlways(k, func() soundConnection {
		ctx, cancel := context.WithTimeout(context.Background(), soundTimeout)
		defer cancel()
		svc, err := k.sound(ctx)
		return soundConnection{svc, err}
	}, func(c soundConnection) {
		if d.closed {
			if c.svc != nil {
				_ = c.svc.Close()
			}
			return
		}
		if c.err != nil {
			log.Printf("settings: device level: %v", c.err)
			d.meter.SetVisible(false)
			d.state.Unavailable(symbolic.MicOff, t.Get("settings-sound-unreachable"), c.err)
			return
		}
		d.svc = c.svc
		d.record()
	})
	return d
}

// follow records want, or nothing for a device name refused by err.
func (d *deviceLevel) follow(want pulse.CaptureTarget, err error) {
	if err != nil {
		d.want = nil
		d.stop()
		d.fail(err)
		return
	}
	d.want = &want
	d.record()
}

func (d *deviceLevel) record() {
	if d.svc == nil || d.closed || d.want == nil || (d.capture != nil && d.held == *d.want) {
		return
	}
	d.stop()
	capture, err := d.svc.Capture(*d.want, meterSpec, d.meter.feed)
	if err != nil {
		d.fail(fmt.Errorf("settings: record %v for its level: %w", *d.want, err))
		return
	}
	d.capture, d.held = capture, *d.want
	d.state.Clear()
}

func (d *deviceLevel) stop() {
	if d.capture != nil {
		d.capture.Close()
		d.capture = nil
	}
	d.meter.SetValue(0)
}

func (d *deviceLevel) fail(err error) {
	log.Printf("settings: device level: %v", err)
	d.state.Error(locale.T().Get("settings-device-level-failed"), err, nil)
}

func (d *deviceLevel) close() {
	d.closed = true
	d.stop()
	if d.svc != nil {
		_ = d.svc.Close()
		d.svc = nil
	}
}

// levelledDevice is a device picker over s with the live level of the device
// it names below it: target is what a stored name records.
type levelledDevice struct {
	onBox
	slot   slot[string]
	pick   control
	level  *deviceLevel
	target func(name string) (pulse.CaptureTarget, error)
}

func newLevelledDevice(k *kit, s slot[string], target func(name string) (pulse.CaptureTarget, error), pick func(s slot[string]) control) *levelledDevice {
	c := &levelledDevice{slot: s, target: target, level: newDeviceLevel(k)}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.pick = pick(s.then(c.follow))
	c.root.Append(c.pick.widget(), false)
	c.root.Append(c.level.widget(), false)
	c.follow()
	return c
}

// fit holds the device picker in the card's control column, the level
// under it as wide and its dropdown ending on the column's end.
func (c *levelledDevice) fit() widget.ItemControlFit { return widget.ItemControlColumn }

// detail is why the level cannot be shown, under the row's text rather
// than in the control column, where its text would set the width of
// every field of the card.
func (c *levelledDevice) detail() widget.Widget { return c.level.state.widget() }

func (c *levelledDevice) follow() { c.level.follow(c.target(c.slot.shown())) }

func (c *levelledDevice) refresh() {
	c.pick.refresh()
	c.follow()
}

func (c *levelledDevice) close() { c.level.close() }

// microphoneTarget is what the recorder records for its microphone device:
// the default input while it names none.
func microphoneTarget(name string) (pulse.CaptureTarget, error) {
	if name == "" {
		return pulse.CaptureDefaultInput(), nil
	}
	return pulse.CaptureNamed(name)
}

// audioSourceEditor is cava's source picker with its live level below it.
func audioSourceEditor(k *kit, s slot[string], spec choiceSpec) control {
	return newLevelledDevice(k, s, cava.Target, func(s slot[string]) control { return newChoiceEditor(k, s, spec) })
}

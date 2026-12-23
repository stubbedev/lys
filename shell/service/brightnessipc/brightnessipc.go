// Package brightnessipc is dev.stubbe.lys.Brightness1: how bright each of
// the running shell's outputs is, for other processes.
package brightnessipc

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the brightness interface.
const Interface = "dev.stubbe.lys.Brightness1"

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.BrightnessPath, Interface: Interface}

// Level is how bright an output is, in percent.
type Level struct {
	Output  string
	Percent float64
}

const levels = dbusx.Plain[[]Level]("Levels")

const (
	daemonTimeout = 5 * time.Second
	// announcePace keeps a slider's drag or a fade, which moves a level
	// with every frame, to ten signals a second.
	announcePace = 100 * time.Millisecond
)

// Control is the brightness of the session's outputs. An output "" is the
// focused one.
type Control interface {
	// Levels is the level of each output a device drives, sorted by output.
	Levels(ctx context.Context) ([]Level, error)
	// Set changes output and returns its new level: ErrNotFound for an
	// output the session does not have, or when none has the focus, and
	// ErrUnavailable for one no device drives.
	Set(ctx context.Context, output string, change Change) (float64, error)
	// Watch runs changed after every change of the levels until stop, which
	// returns once it runs no more.
	Watch(changed func()) (stop func(), err error)
}

// Daemon is the dev.stubbe.lys.Brightness1 object.
type Daemon struct {
	control Control

	// publishing keeps an older reading of control from replacing a newer
	// one.
	publishing sync.Mutex
	levels     *dbusx.Published[[]Level, []Level]
}

// NewDaemon serves control.
func NewDaemon(control Control) *Daemon {
	return &Daemon{control: control, levels: dbusx.NewPublished(levels, []Level{})}
}

// Export serves the daemon on conn and announces its levels until the
// returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	stop, err := d.control.Watch(d.publish)
	if err != nil {
		return nil, err
	}
	d.publish()
	unexport, err := dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name:      Address.Interface,
		Methods:   d,
		Published: []dbusx.PublishedProperty{d.levels},
		Pace:      announcePace,
	})
	if err != nil {
		stop()
		return nil, err
	}
	return func() {
		stop()
		unexport()
	}, nil
}

func (d *Daemon) publish() {
	d.publishing.Lock()
	defer d.publishing.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), daemonTimeout)
	defer cancel()
	now, err := d.control.Levels(ctx)
	if err != nil {
		log.Printf("%v; %s keeps the levels it had", err, Interface)
		return
	}
	d.levels.Set(now)
}

// Set moves output, or the focused output for "", to percent and returns
// the level it then has: InvalidArgs for one outside 0..=100, and it
// fails as Control.Set does.
func (d *Daemon) Set(output string, percent float64) (float64, *dbus.Error) {
	return d.change(output, percent, Absolute)
}

// Adjust moves output, or the focused output for "", by percent of the
// full level, and answers as Set does.
func (d *Daemon) Adjust(output string, by float64) (float64, *dbus.Error) {
	return d.change(output, by, Step)
}

func (d *Daemon) change(output string, percent float64, parse func(float64) (Change, error)) (float64, *dbus.Error) {
	change, err := parse(percent)
	if err != nil {
		return 0, dbusx.InvalidArgs(err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), daemonTimeout)
	defer cancel()
	level, err := d.control.Set(ctx, output, change)
	if err != nil {
		return 0, dbusx.Refuse(err)
	}
	d.publish()
	return level, nil
}

// Client drives the running shell's brightness.
type Client struct{ remote dbusx.Remote }

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client { return &Client{remote: dbusx.NewRemote(conn, Address)} }

// Levels reads the level of each output a device drives, sorted by
// output.
func (c *Client) Levels(ctx context.Context) ([]Level, error) {
	return dbusx.Read(ctx, c.remote, levels)
}

// Follow has handle take the levels now and each new ones, and failed
// told as dbusx.Follow says.
func (c *Client) Follow(ctx context.Context, handle func([]Level), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, levels, handle, failed)
}

// Set changes output, or the focused output for "", and returns the level
// it then has; see Control.Set.
func (c *Client) Set(ctx context.Context, output string, change Change) (float64, error) {
	method := "Set"
	if change.relative {
		method = "Adjust"
	}
	level, err := dbusx.Ask[float64](ctx, c.remote, method, output, change.percent)
	if err != nil {
		return 0, fmt.Errorf("set the brightness of %s: %w", outputName(output), err)
	}
	return level, nil
}

func outputName(output string) string {
	if output == "" {
		return "the focused output"
	}
	return output
}

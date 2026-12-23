// Package recorderipc is dev.stubbe.lys.Recorder1: the running shell's
// screen recorder and its instant replay, for other processes.
package recorderipc

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the recorder's interface.
const Interface = "dev.stubbe.lys.Recorder1"

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.RecorderPath, Interface: Interface}

// State is what the recorder does.
type State string

// States. A recording starts while its output is picked and the start
// delay runs, and stops while its file is finished.
const (
	Idle      State = "idle"
	Starting  State = "starting"
	Recording State = "recording"
	Paused    State = "paused"
	Stopping  State = "stopping"
)

// Replay is the instant replay's lifecycle.
type Replay string

// Replays. An armed one keeps the last seconds in memory.
const (
	ReplayOff      Replay = "off"
	ReplayStarting Replay = "starting"
	ReplayArmed    Replay = "armed"
)

// Status is the recorder and its instant replay.
type Status struct {
	State State
	// File is the file being recorded, "" for none.
	File string
	// Started is when the recording began, PausedFor how long it was
	// paused before now or before the pause it is in, and PausedSince when
	// that one began. All are zero unless it is recording or paused.
	Started     time.Time
	PausedFor   time.Duration
	PausedSince time.Time
	Replay      Replay
	// ReplayBytes is the memory an armed replay holds.
	ReplayBytes uint64
}

// Elapsed is how much was recorded at now, without the pauses.
func (s Status) Elapsed(now time.Time) time.Duration {
	if s.Started.IsZero() {
		return 0
	}
	if !s.PausedSince.IsZero() {
		now = s.PausedSince
	}
	return max(now.Sub(s.Started)-s.PausedFor, 0)
}

var (
	state       = dbusx.Word("State", Idle, Starting, Recording, Paused, Stopping)
	file        = dbusx.Plain[string]("File")
	started     = dbusx.Moment("Started")
	pausedFor   = dbusx.Seconds("Paused")
	pausedSince = dbusx.Moment("PausedSince")
	replay      = dbusx.Word("Replay", ReplayOff, ReplayStarting, ReplayArmed)
	replayBytes = dbusx.Plain[uint64]("ReplayBytes")
)

var status = dbusx.Record[Status](func(s *Status) []dbusx.Followed {
	return []dbusx.Followed{
		dbusx.OnProperty(state, func(v State) { s.State = v }),
		dbusx.OnProperty(file, func(v string) { s.File = v }),
		dbusx.OnProperty(started, func(v time.Time) { s.Started = v }),
		dbusx.OnProperty(pausedFor, func(v time.Duration) { s.PausedFor = v }),
		dbusx.OnProperty(pausedSince, func(v time.Time) { s.PausedSince = v }),
		dbusx.OnProperty(replay, func(v Replay) { s.Replay = v }),
		dbusx.OnProperty(replayBytes, func(v uint64) { s.ReplayBytes = v }),
	}
})

// Recorder is the recorder served. Each call returns once what it asks
// for is done, with an error that is the dbusx one the caller gets.
type Recorder interface {
	Status() Status
	// Watch runs changed after every change until stop, which returns once
	// it runs no more.
	Watch(changed func()) (stop func())
	// Start returns the file once the recording began.
	Start() (file string, err error)
	// Stop returns the finished file.
	Stop() (file string, err error)
	Pause() error
	Resume() error
	StartReplay() error
	StopReplay() error
	// SaveReplay returns the file the last seconds are in.
	SaveReplay() (file string, err error)
}

// Daemon is the dev.stubbe.lys.Recorder1 object.
type Daemon struct {
	recorder Recorder

	publishing  sync.Mutex
	state       *dbusx.Published[State, string]
	file        *dbusx.Published[string, string]
	started     *dbusx.Published[time.Time, int64]
	pausedFor   *dbusx.Published[time.Duration, uint32]
	pausedSince *dbusx.Published[time.Time, int64]
	replay      *dbusx.Published[Replay, string]
	replayBytes *dbusx.Published[uint64, uint64]
}

// NewDaemon serves recorder.
func NewDaemon(recorder Recorder) *Daemon {
	now := recorder.Status()
	return &Daemon{
		recorder:    recorder,
		state:       dbusx.NewPublished(state, now.State),
		file:        dbusx.NewPublished(file, now.File),
		started:     dbusx.NewPublished(started, now.Started),
		pausedFor:   dbusx.NewPublished(pausedFor, now.PausedFor),
		pausedSince: dbusx.NewPublished(pausedSince, now.PausedSince),
		replay:      dbusx.NewPublished(replay, now.Replay),
		replayBytes: dbusx.NewPublished(replayBytes, now.ReplayBytes),
	}
}

func (d *Daemon) publish() {
	d.publishing.Lock()
	defer d.publishing.Unlock()
	now := d.recorder.Status()
	dbusx.Publish(
		d.state.To(now.State), d.file.To(now.File),
		d.started.To(now.Started), d.pausedFor.To(now.PausedFor), d.pausedSince.To(now.PausedSince),
		d.replay.To(now.Replay), d.replayBytes.To(now.ReplayBytes),
	)
}

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	unexport, err := dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name:      Address.Interface,
		Methods:   d,
		Published: []dbusx.PublishedProperty{d.state, d.file, d.started, d.pausedFor, d.pausedSince, d.replay, d.replayBytes},
	})
	if err != nil {
		return nil, err
	}
	stop := d.recorder.Watch(d.publish)
	d.publish()
	return func() {
		stop()
		unexport()
	}, nil
}

func (d *Daemon) answer(err error) *dbus.Error {
	d.publish()
	return dbusx.Refuse(err)
}

// Start begins a recording and returns its file: Busy while there is
// one, Cancelled when the user picks nothing to record or stops it before
// it began, Unavailable without a video encoder.
func (d *Daemon) Start() (string, *dbus.Error) {
	file, err := d.recorder.Start()
	return file, d.answer(err)
}

// Stop ends the recording and returns its file: NotFound when there is
// none, Busy while it is stopping, Cancelled when it had not begun, so
// that there is no file.
func (d *Daemon) Stop() (string, *dbus.Error) {
	file, err := d.recorder.Stop()
	return file, d.answer(err)
}

// Pause pauses the recording: NotFound when there is none.
func (d *Daemon) Pause() *dbus.Error { return d.answer(d.recorder.Pause()) }

// Resume goes on with a paused recording: NotFound when there is none.
func (d *Daemon) Resume() *dbus.Error { return d.answer(d.recorder.Resume()) }

// StartReplay arms the instant replay: Busy when it is armed already,
// Unavailable without a video encoder.
func (d *Daemon) StartReplay() *dbus.Error { return d.answer(d.recorder.StartReplay()) }

// StopReplay disarms the instant replay: NotFound when it is off.
func (d *Daemon) StopReplay() *dbus.Error { return d.answer(d.recorder.StopReplay()) }

// SaveReplay writes the replay's last seconds to a file and returns it:
// NotFound when the replay is off, Busy while another save writes.
func (d *Daemon) SaveReplay() (string, *dbus.Error) {
	file, err := d.recorder.SaveReplay()
	return file, d.answer(err)
}

// Client drives the running shell's recorder.
type Client struct{ remote dbusx.Remote }

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client { return &Client{remote: dbusx.NewRemote(conn, Address)} }

// Status reads what the recorder does.
func (c *Client) Status(ctx context.Context) (Status, error) { return status.Read(ctx, c.remote) }

// Follow has handle take the status now and each new one, and failed told
// as dbusx.Follow says.
func (c *Client) Follow(ctx context.Context, handle func(Status), failed func(error)) (*dbusx.Watch, error) {
	return status.Follow(ctx, c.remote, handle, failed)
}

// Start begins a recording and returns its file, once the user has picked
// what to record; see Daemon.Start.
func (c *Client) Start(ctx context.Context) (string, error) {
	return c.file(ctx, "start a recording", "Start")
}

// Stop ends the recording and returns its finished file; see Daemon.Stop.
func (c *Client) Stop(ctx context.Context) (string, error) {
	return c.file(ctx, "stop the recording", "Stop")
}

// Pause pauses the recording; see Daemon.Pause.
func (c *Client) Pause(ctx context.Context) error {
	return c.call(ctx, "pause the recording", "Pause")
}

// Resume goes on with a paused recording; see Daemon.Resume.
func (c *Client) Resume(ctx context.Context) error {
	return c.call(ctx, "resume the recording", "Resume")
}

// StartReplay arms the instant replay; see Daemon.StartReplay.
func (c *Client) StartReplay(ctx context.Context) error {
	return c.call(ctx, "arm the instant replay", "StartReplay")
}

// StopReplay disarms the instant replay; see Daemon.StopReplay.
func (c *Client) StopReplay(ctx context.Context) error {
	return c.call(ctx, "disarm the instant replay", "StopReplay")
}

// SaveReplay writes the last seconds to a file and returns it; see
// Daemon.SaveReplay.
func (c *Client) SaveReplay(ctx context.Context) (string, error) {
	return c.file(ctx, "save the instant replay", "SaveReplay")
}

func (c *Client) call(ctx context.Context, what, method string) error {
	if err := c.remote.Call(ctx, method, nil); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func (c *Client) file(ctx context.Context, what, method string) (string, error) {
	path, err := dbusx.Ask[string](ctx, c.remote, method)
	if err != nil {
		return "", fmt.Errorf("%s: %w", what, err)
	}
	return path, nil
}

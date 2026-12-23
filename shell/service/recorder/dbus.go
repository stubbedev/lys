package recorder

import (
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the recorder's interface.
const Interface = "dev.stubbe.lys.Recorder1"

// Address is where the shell serves the recorder.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.RecorderPath, Interface: Interface}

// Daemon is the dev.stubbe.lys.Recorder1 object.
type Daemon struct {
	state *State
}

// NewDaemon wraps the state for export.
func NewDaemon(state *State) *Daemon { return &Daemon{state: state} }

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name:    Address.Interface,
		Methods: d,
		Properties: dbusx.Getters{
			"Active":      func() any { return d.state.Snapshot().Active },
			"Paused":      func() any { return d.state.Snapshot().Paused },
			"Elapsed":     func() any { return d.state.Snapshot().ElapsedSecs },
			"File":        func() any { return d.state.Snapshot().OutputPath },
			"Replay":      func() any { return d.state.Snapshot().Replay.String() },
			"ReplayBytes": func() any { return d.state.Snapshot().ReplayBytes },
		},
	})
}

// Start begins a recording.
func (d *Daemon) Start() *dbus.Error {
	d.state.Start()
	return nil
}

// Stop finalizes the recording.
func (d *Daemon) Stop() *dbus.Error {
	d.state.Stop()
	return nil
}

// Toggle starts or stops.
func (d *Daemon) Toggle() *dbus.Error {
	d.state.Toggle()
	return nil
}

// Pause pauses the recording.
func (d *Daemon) Pause() *dbus.Error {
	d.state.SetPaused(true)
	return nil
}

// Resume resumes a paused recording.
func (d *Daemon) Resume() *dbus.Error {
	d.state.SetPaused(false)
	return nil
}

// ReplayStart arms the instant replay.
func (d *Daemon) ReplayStart() *dbus.Error {
	d.state.StartReplay()
	return nil
}

// ReplayStop disarms the instant replay.
func (d *Daemon) ReplayStop() *dbus.Error {
	d.state.StopReplay()
	return nil
}

// ReplaySave writes the replay's last seconds to a file and returns it.
func (d *Daemon) ReplaySave() (string, *dbus.Error) {
	path, err := d.state.SaveReplay()
	if err != nil {
		return "", dbusx.Failed(err.Error())
	}
	return path, nil
}

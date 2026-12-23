package recorder

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/recorderipc"
)

// NewDaemon serves state as dev.stubbe.lys.Recorder1.
func NewDaemon(state *State) *recorderipc.Daemon { return recorderipc.NewDaemon(served{state}) }

// served is the recorder as the bus drives it: each call waits for what it
// asked for.
type served struct{ state *State }

var ipcStates = map[Status]recorderipc.State{
	StatusIdle:      recorderipc.Idle,
	StatusStarting:  recorderipc.Starting,
	StatusRecording: recorderipc.Recording,
	StatusStopping:  recorderipc.Stopping,
}

func (r served) Status() recorderipc.Status {
	now := r.state.Snapshot()
	s := recorderipc.Status{
		State:   ipcStates[now.Status],
		Started: now.Started, PausedFor: now.PausedFor, PausedSince: now.PausedSince,
		Replay: now.Replay, ReplayBytes: now.ReplayBytes,
	}
	if now.Status == StatusRecording && now.Paused {
		s.State = recorderipc.Paused
	}
	if now.Status != StatusIdle {
		s.File = now.OutputPath
	}
	return s
}

func (r served) Watch(changed func()) func() {
	changes, stop := r.state.Changes()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range changes {
			changed()
		}
	}()
	return func() {
		stop()
		<-done
	}
}

func (r served) Start() (string, error) { return wait(r.state.begin(Extras{})) }

func (r served) Stop() (string, error) { return wait(r.state.end()) }

func (r served) Pause() error { return r.state.Pause() }

func (r served) Resume() error { return r.state.Resume() }

func (r served) StartReplay() error {
	_, err := wait(r.state.arm())
	return err
}

func (r served) StopReplay() error { return r.state.StopReplay() }

func (r served) SaveReplay() (string, error) { return r.state.SaveReplay() }

func wait(done <-chan outcome) (string, error) {
	o := <-done
	if errors.Is(o.err, ErrNoVideoEncoder) {
		return "", fmt.Errorf("%w: %w", dbusx.ErrUnavailable, o.err)
	}
	return o.file, o.err
}

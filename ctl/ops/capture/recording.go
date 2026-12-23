package capture

import (
	"context"
	"errors"
	"iter"
	"math"
	"time"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/recorderipc"
)

// Recording is what the recorder does: File is the one being recorded, ""
// for none, and Started when that began, nil until then.
type Recording struct {
	State   recorderipc.State  `json:"state"`
	File    string             `json:"file"`
	Started *time.Time         `json:"started"`
	Replay  recorderipc.Replay `json:"replay"`
}

func recordingOf(s recorderipc.Status) Recording {
	r := Recording{State: s.State, File: s.File, Replay: s.Replay}
	if !s.Started.IsZero() {
		r.Started = &s.Started
	}
	return r
}

func (r Recording) state() op.Value {
	value := op.Text(r.State)
	switch r.State {
	case recorderipc.Recording:
		return value.In(op.Active)
	case recorderipc.Paused:
		return value.In(op.Warn)
	default:
		return value.In(op.Muted)
	}
}

func (r Recording) view() op.Document {
	return op.Answer(r.state(), op.Text(r.File), op.Text("replay"), op.Text(r.Replay).In(op.Muted))
}

// Status is the recorder now, and how much was recorded.
type Status struct {
	Recording

	Seconds     int    `json:"seconds"`
	ReplayBytes uint64 `json:"replay_bytes"`
}

var statusFields = op.Fields[Status]{
	{Label: "State", Value: func(s Status) op.Value { return s.state() }},
	{Label: "File", Value: func(s Status) op.Value { return op.Text(s.File) }},
	{Label: "Recorded", Value: func(s Status) op.Value { return op.Duration(time.Duration(s.Seconds) * time.Second) }},
	{Label: "Replay", Value: func(s Status) op.Value { return op.Text(s.Replay) }},
	{Label: "Replay memory", Value: func(s Status) op.Value { return op.Bytes(s.ReplayBytes) }},
}

func status(on op.Service[recorder]) op.Operation {
	return op.New(on, op.Spec[recorder, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: "Show what is recorded, and the instant replay",
		Run: func(ctx context.Context, r recorder, _ op.None) (Status, error) {
			s, err := r.Status(ctx)
			if err != nil {
				return Status{}, err
			}
			recorded := int(math.Round(s.Elapsed(r.Now()).Seconds()))
			return Status{Recording: recordingOf(s), Seconds: recorded, ReplayBytes: s.ReplayBytes}, nil
		},
		View: statusFields.Record,
	})
}

func watch(on op.Service[recorder]) op.Operation {
	return op.Watch(on, op.WatchSpec[recorder, op.None, Recording]{
		Verb:    "watch",
		Summary: "Print what is recorded and the state of the instant replay, now and when they change",
		Run: func(ctx context.Context, r recorder, _ op.None) iter.Seq2[Recording, error] {
			return distinct.Of(r.Follow(ctx), recordingOf)
		},
		View: Recording.view,
	})
}

func start(on op.Service[recorder]) op.Operation {
	return op.New(on, op.Spec[recorder, op.None, File]{
		Verb: "start", Effect: op.Write, WaitsForUser: true,
		Summary: "Record the screen, and print the file once the recording has begun",
		Help:    "What to record is picked first, unless the settings name it. Closing that ends the command with status 4.",
		Run: func(ctx context.Context, r recorder, _ op.None) (File, error) {
			path, err := r.Start(ctx)
			return File{Path: path}, err
		},
		View: File.view,
	})
}

func stop(on op.Service[recorder]) op.Operation {
	return op.New(on, op.Spec[recorder, op.None, File]{
		Verb: "stop", Effect: op.Write, WaitsForUser: true,
		Summary: "Stop the recording, and print the file once it is finished",
		Run: func(ctx context.Context, r recorder, _ op.None) (File, error) {
			path, err := r.Stop(ctx)
			return File{Path: path}, err
		},
		View: File.view,
	})
}

func toggle(on op.Service[recorder]) op.Operation {
	return op.New(on, op.Spec[recorder, op.None, File]{
		Verb: "toggle", Effect: op.Write, WaitsForUser: true,
		Summary: "Stop the recording, or start one if there is none, and print its file",
		Run: func(ctx context.Context, r recorder, _ op.None) (File, error) {
			now, err := r.Status(ctx)
			if err != nil {
				return File{}, err
			}
			change := r.Stop
			if now.State == recorderipc.Idle {
				change = r.Start
			}
			path, err := change(ctx)
			return File{Path: path}, err
		},
		View: File.view,
	})
}

func pause(on op.Service[recorder]) op.Operation {
	return op.New(on, op.Spec[recorder, op.None, op.None]{
		Verb: "pause", Effect: op.Write,
		Summary: "Pause the recording",
		Run:     func(ctx context.Context, r recorder, _ op.None) (op.None, error) { return op.None{}, r.Pause(ctx) },
		View:    op.Done,
	})
}

func resume(on op.Service[recorder]) op.Operation {
	return op.New(on, op.Spec[recorder, op.None, op.None]{
		Verb: "resume", Effect: op.Write,
		Summary: "Go on with a paused recording",
		Run:     func(ctx context.Context, r recorder, _ op.None) (op.None, error) { return op.None{}, r.Resume(ctx) },
		View:    op.Done,
	})
}

// Replay is whether the instant replay keeps the last seconds.
type Replay struct {
	On bool `json:"replay"`
}

func (r Replay) view() op.Document { return op.Answer(switched.Value(r.On)) }

type replayParams struct{ State *op.Switch }

func replay(on op.Service[recorder]) op.Operation {
	return op.New(on, op.Spec[recorder, replayParams, Replay]{
		Verb: "replay", Effect: op.Write,
		Summary: "Print, set or toggle the instant replay",
		Help:    "While it is on, the last seconds of an output are kept in memory, for save-replay to write to a file.",
		Params: func(p *replayParams) []op.Param {
			return []op.Param{switched.Param(&p.State, "Whether to keep the last seconds, instead of printing it")}
		},
		Run: func(ctx context.Context, r recorder, p replayParams) (Replay, error) {
			armed, err := switched.Change(ctx, p.State, func(ctx context.Context) (bool, error) {
				now, err := r.Status(ctx)
				return now.Replay != recorderipc.ReplayOff, err
			}, func(ctx context.Context, arm bool) error { return setReplay(ctx, r, arm) })
			return Replay{On: armed}, err
		},
		View: Replay.view,
	})
}

// setReplay arms or disarms the replay; one that is so already is done.
func setReplay(ctx context.Context, r recorder, arm bool) error {
	change, already := r.StopReplay, dbusx.ErrNotFound
	if arm {
		change, already = r.StartReplay, dbusx.ErrBusy
	}
	if err := change(ctx); !errors.Is(err, already) {
		return err
	}
	return nil
}

func saveReplay(on op.Service[recorder]) op.Operation {
	return op.New(on, op.Spec[recorder, op.None, File]{
		Verb: "save-replay", Effect: op.Write, WaitsForUser: true,
		Summary: "Write the last seconds that the instant replay kept to a file, and print it",
		Run: func(ctx context.Context, r recorder, _ op.None) (File, error) {
			path, err := r.SaveReplay(ctx)
			return File{Path: path}, err
		},
		View: File.view,
	})
}

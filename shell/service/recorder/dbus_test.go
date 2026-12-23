package recorder_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/recorder"
	"github.com/stubbedev/lys/shell/service/recorder/recordertest"
	"github.com/stubbedev/lys/shell/service/recorderipc"
)

func serveRecorder(t *testing.T, engine *recordertest.Engine) (*recorderipc.Client, *recorder.State) {
	t.Helper()
	s, _ := newState(t, engine, func(c *config.RecorderConfig) { c.OutputFormat = config.RecorderFormatMkv })
	bus := dbustest.Start(t)
	shellbustest.Serve(t, bus.Conn(t), recorder.NewDaemon(s).Export)
	return recorderipc.NewClient(bus.Conn(t)), s
}

type answer struct {
	file string
	err  error
}

func ask(call func() (string, error)) <-chan answer {
	answered := make(chan answer, 1)
	go func() {
		file, err := call()
		answered <- answer{file, err}
	}()
	return answered
}

func TestTheRecorderAnswersOnceItsWorkIsDone(t *testing.T) {
	client, _ := serveRecorder(t, &recordertest.Engine{WriteOutput: true})
	ctx := t.Context()
	require := func(when string, want recorderipc.State, file string) {
		t.Helper()
		got, err := client.Status(ctx)
		if err != nil || got.State != want || got.File != file || got.Started.IsZero() != (file == "") || got.PausedSince.IsZero() != (want != recorderipc.Paused) {
			t.Errorf("%s the recorder is %+v, %v; want %s of %q", when, got, err, want, file)
		}
	}
	require("before", recorderipc.Idle, "")
	file, err := client.Start(ctx)
	if err != nil || file == "" {
		t.Fatalf("start = %q, %v", file, err)
	}
	require("once started", recorderipc.Recording, file)
	if _, err := client.Start(ctx); !errors.Is(err, dbusx.ErrBusy) {
		t.Errorf("a second start = %v, want Busy", err)
	}
	for range 2 {
		if err := client.Pause(ctx); err != nil {
			t.Error(err)
		}
	}
	require("once paused", recorderipc.Paused, file)
	if err := client.Resume(ctx); err != nil {
		t.Error(err)
	}
	require("once resumed", recorderipc.Recording, file)
	if finished, err := client.Stop(ctx); err != nil || finished != file {
		t.Errorf("stop = %q, %v; want %q", finished, err, file)
	}
	require("once stopped", recorderipc.Idle, "")
}

func TestARecorderWithNothingToDoSaysSo(t *testing.T) {
	client, _ := serveRecorder(t, &recordertest.Engine{})
	ctx := t.Context()
	for name, call := range map[string]func() error{
		"Stop":       func() error { _, err := client.Stop(ctx); return err },
		"Pause":      func() error { return client.Pause(ctx) },
		"Resume":     func() error { return client.Resume(ctx) },
		"StopReplay": func() error { return client.StopReplay(ctx) },
		"SaveReplay": func() error { _, err := client.SaveReplay(ctx); return err },
	} {
		if err := call(); !errors.Is(err, dbusx.ErrNotFound) {
			t.Errorf("%s = %v, want NotFound", name, err)
		}
	}
}

func TestAFailedStartIsAnsweredWithItsReason(t *testing.T) {
	noEncoder := fmt.Errorf("recorder: %w: llvmpipe encodes no H.264", recorder.ErrNoVideoEncoder)
	for name, tc := range map[string]struct {
		engine *recordertest.Engine
		want   error
	}{
		"the picker closed": {&recordertest.Engine{OpenErr: recorder.ErrPickerCancelled}, dbusx.ErrCancelled},
		"no encoder":        {&recordertest.Engine{StartErr: noEncoder}, dbusx.ErrUnavailable},
	} {
		client, _ := serveRecorder(t, tc.engine)
		if file, err := client.Start(t.Context()); !errors.Is(err, tc.want) || file != "" {
			t.Errorf("%s: start = %q, %v; want %v", name, file, err, tc.want)
		}
		if got, err := client.Status(t.Context()); err != nil || got.State != recorderipc.Idle {
			t.Errorf("%s: the recorder is %+v, %v", name, got, err)
		}
	}
	client, _ := serveRecorder(t, &recordertest.Engine{StartErr: noEncoder})
	if err := client.StartReplay(t.Context()); !errors.Is(err, dbusx.ErrUnavailable) {
		t.Errorf("a replay without an encoder = %v, want Unavailable", err)
	}
	client, _ = serveRecorder(t, &recordertest.Engine{})
	if _, err := client.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if file, err := client.Stop(t.Context()); err == nil || file != "" {
		t.Errorf("a stop that left no file = %q, %v", file, err)
	}
}

func TestStoppingAStartCancelsBoth(t *testing.T) {
	client, s := serveRecorder(t, &recordertest.Engine{Gate: make(chan struct{})})
	started := ask(func() (string, error) { return client.Start(t.Context()) })
	waittest.Until(t, func() bool { return s.Snapshot().Status == recorder.StatusStarting }, "the start waiting for the picker")
	stopped := ask(func() (string, error) { return client.Stop(t.Context()) })
	for name, answered := range map[string]<-chan answer{"start": started, "stop": stopped} {
		if got := waittest.For(t, answered, "the "+name+" answered"); !errors.Is(got.err, dbusx.ErrCancelled) || got.file != "" {
			t.Errorf("%s = %q, %v; want Cancelled", name, got.file, got.err)
		}
	}
	if got, err := client.Status(t.Context()); err != nil || got.State != recorderipc.Idle {
		t.Errorf("the recorder is %+v, %v after a cancelled start", got, err)
	}
}

func TestTheInstantReplayOverTheBus(t *testing.T) {
	engine := &recordertest.Engine{}
	client, s := serveRecorder(t, engine)
	ctx := t.Context()
	if err := client.StartReplay(ctx); err != nil {
		t.Fatal(err)
	}
	if err := client.StartReplay(ctx); !errors.Is(err, dbusx.ErrBusy) {
		t.Errorf("arming twice = %v, want Busy", err)
	}
	rp := armedReplay(t, engine, s)
	statuses := make(chan recorderipc.Status, 16)
	watch, err := client.Follow(ctx, func(s recorderipc.Status) { statuses <- s }, func(err error) { t.Error(err) })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = watch.Stop() }()
	if got := waittest.For(t, statuses, "the status now"); got.Replay != recorderipc.ReplayArmed || got.State != recorderipc.Idle {
		t.Errorf("following starts with %+v", got)
	}
	rp.Keyframe(5 << 20)
	for waittest.For(t, statuses, "the replay's memory").ReplayBytes != 5<<20 {
	}
	release := rp.HoldSave()
	saved := ask(func() (string, error) { return client.SaveReplay(ctx) })
	waittest.Until(t, func() bool { return s.Snapshot().ReplaySaving }, "the save writing")
	if _, err := client.SaveReplay(ctx); !errors.Is(err, dbusx.ErrBusy) {
		t.Errorf("a save during a save = %v, want Busy", err)
	}
	release()
	if got := waittest.For(t, saved, "the save answered"); got.err != nil || got.file == "" {
		t.Errorf("save = %q, %v", got.file, got.err)
	}
	if err := client.StopReplay(ctx); err != nil {
		t.Error(err)
	}
	for waittest.For(t, statuses, "the replay off").Replay != recorderipc.ReplayOff {
	}
}

func TestAFollowerMeetsAStartedRecordingWhole(t *testing.T) {
	client, _ := serveRecorder(t, &recordertest.Engine{WriteOutput: true})
	statuses := make(chan recorderipc.Status, 16)
	watch, err := client.Follow(t.Context(), func(s recorderipc.Status) { statuses <- s }, func(err error) { t.Error(err) })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = watch.Stop() }()
	file, err := client.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for {
		got := waittest.For(t, statuses, "the recording")
		if got.State != recorderipc.Recording {
			continue
		}
		if got.File != file || got.Started.IsZero() {
			t.Errorf("a recording is announced as %+v, want file %q and its start", got, file)
		}
		return
	}
}

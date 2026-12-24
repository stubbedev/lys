package recorder_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/recorder"
	"github.com/stubbedev/lys/shell/service/recorder/recordertest"
)

// hookLog records the toasts and notifications.
type hookLog struct {
	mu      sync.Mutex
	toasts  []string
	notices []string
	saved   []string
	apps    []string
}

func (h *hookLog) hooks() recorder.Hooks {
	return recorder.Hooks{
		Toast: func(label, _ string, _ uint32) {
			h.mu.Lock()
			h.toasts = append(h.toasts, label)
			h.mu.Unlock()
		},
		Notify: func(n desktopnotify.Notice) {
			h.mu.Lock()
			h.apps = append(h.apps, n.AppName)
			h.notices = append(h.notices, n.Summary+": "+n.Body)
			h.mu.Unlock()
		},
		Saved: func(summary, path, _ string) {
			h.mu.Lock()
			h.saved = append(h.saved, summary+": "+path)
			h.mu.Unlock()
		},
	}
}

// savedSnapshot is the files announced as saved, which open on a click,
// apart from the plain notices.
func (h *hookLog) savedSnapshot() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.saved)
}

// wantFailure requires a failure notice and toast saying summary, in
// the shell's words, with errText, the error, in the log alone.
func wantFailure(t *testing.T, what string, h *hookLog, logged *logtest.Log, summary, errText string) {
	t.Helper()
	toasts, notices := h.snapshot()
	if !slices.Contains(toasts, summary) || !slices.Contains(notices, summary+": ") {
		t.Errorf("%s: toasts %q, notices %q, want %q alone", what, toasts, notices, summary)
	}
	if !strings.Contains(logged.String(), errText) {
		t.Errorf("%s: log %q, want %q", what, logged.String(), errText)
	}
}

func (h *hookLog) snapshot() ([]string, []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.toasts), slices.Clone(h.notices)
}

func newState(t *testing.T, engine *recordertest.Engine, edit func(*config.RecorderConfig)) (*recorder.State, *hookLog) {
	t.Helper()
	cfg := config.Defaults().Recorder
	cfg.OutputDirectory = filepath.Join(t.TempDir(), "videos")
	cfg.StartDelayMs = 0
	if edit != nil {
		edit(&cfg)
	}
	log := &hookLog{}
	s := recorder.NewState(engine, func() config.RecorderConfig { return cfg }, log.hooks(), time.Now)
	finishesFirst(t, s)
	return s, log
}

// finishesFirst has the test's cleanup wait for a recording that is stopping:
// Stop returns before the file is finished, in a folder made before this call,
// which is removed after it.
func finishesFirst(t *testing.T, s *recorder.State) {
	t.Helper()
	t.Cleanup(func() {
		waittest.Until(t, func() bool { return s.Snapshot().Status != recorder.StatusStopping }, "the stopped recording to be finished")
	})
}

func TestRecordPauseStopSaves(t *testing.T) {
	// The gate holds the start at the portal session, so the claim
	// Start makes is what the snapshot shows, however fast the rest runs.
	gate := make(chan struct{})
	engine := &recordertest.Engine{WriteOutput: true, Gate: gate}
	s, log := newState(t, engine, func(c *config.RecorderConfig) {
		c.OutputFormat = config.RecorderFormatMp4
		c.Microphone, c.MicrophoneDevice, c.SystemAudio = true, "mic0", true
		c.WebcamEnabled, c.WebcamX, c.WebcamY, c.WebcamSize = true, 10, 90, 25
	})
	s.Start()
	if snap := s.Snapshot(); snap.Status != recorder.StatusStarting || !snap.Preparing || snap.Active {
		t.Fatalf("after Start = %+v, want a synchronous Starting claim", snap)
	}
	close(gate)
	waittest.Until(t, func() bool { return s.Snapshot().Active }, "the state to be recording")
	snap := s.Snapshot()
	if snap.Preparing || snap.Status != recorder.StatusRecording || filepath.Ext(snap.OutputPath) != ".mp4" {
		t.Fatalf("recording snapshot = %+v", snap)
	}
	rec := engine.Recordings()[0]
	opts := rec.Opts
	if opts.Format != config.RecorderFormatMp4 || !opts.Microphone || opts.MicrophoneDevice != "mic0" || !opts.SystemAudio ||
		opts.Webcam == nil || opts.Webcam.X != 10 || opts.Webcam.Y != 90 || opts.Webcam.Size != 25 {
		t.Errorf("options = %+v (webcam %+v)", opts, opts.Webcam)
	}
	if _, err := os.Stat(filepath.Dir(opts.OutputPath)); err != nil {
		t.Errorf("output dir not created: %v", err)
	}

	for range 2 { // the second changes nothing: not forwarded
		if err := s.Pause(); err != nil {
			t.Fatal(err)
		}
	}
	if got := rec.Paused(); !slices.Equal(got, []bool{true}) || !s.Snapshot().Paused {
		t.Errorf("pause calls = %v", got)
	}
	if err := s.Resume(); err != nil {
		t.Fatal(err)
	}

	release := rec.HoldStop()
	s.Stop()
	if snap := s.Snapshot(); snap.Active || snap.Status != recorder.StatusStopping {
		t.Errorf("right after Stop = %+v, want inactive and stopping", snap)
	}
	release()
	waittest.Until(t, func() bool { return s.Snapshot().Status == recorder.StatusIdle }, "the state to be idle")
	if rec.Stops() != 1 || engine.Sessions()[0].Closed() != 1 {
		t.Errorf("stops %d, session closes %d", rec.Stops(), engine.Sessions()[0].Closed())
	}
	waittest.Until(t, func() bool { return len(log.savedSnapshot()) == 1 }, "the saved notice")
	toasts, notices := log.snapshot()
	if !slices.Contains(toasts, shelllocale.T("recorder-toast-starting")) || !slices.Contains(toasts, shelllocale.T("recorder-toast-stopped")) {
		t.Errorf("toasts = %q", toasts)
	}
	if saved := log.savedSnapshot(); saved[0] != shelllocale.T("recorder-notification-saved")+": "+opts.OutputPath {
		t.Errorf("saved notice = %q", saved[0])
	}
	if len(notices) != 0 {
		t.Errorf("a saved recording also went out as a plain notice, which opens nothing: %q", notices)
	}
}

// A stop that leaves no file reports a failure, not "saved".
func TestStopWithoutOutputReportsFailure(t *testing.T) {
	logged := logtest.Tee(t)
	engine := &recordertest.Engine{}
	s, log := newState(t, engine, nil)
	s.Start()
	waittest.Until(t, func() bool { return s.Snapshot().Active }, "the state to be recording")
	s.Stop()
	waittest.Until(t, func() bool { _, n := log.snapshot(); return len(n) == 1 }, "the failure notice")
	wantFailure(t, "a stop without output", log, logged, shelllocale.T("recorder-toast-failed"), "produced no output file")
}

func TestStartClaimIsSynchronousAndStopCancelsTheStart(t *testing.T) {
	gate := make(chan struct{})
	engine := &recordertest.Engine{Gate: gate}
	s, _ := newState(t, engine, nil)
	s.Start()
	s.Start() // a rapid second start is a no-op
	s.Stop()  // cancels the start held at the picker
	waittest.Until(t, func() bool { return s.Snapshot().Status == recorder.StatusIdle }, "the state to be idle")
	close(gate)
	// The cancelled start reset to idle as its last step, so nothing
	// can record for it now.
	if len(engine.Recordings()) != 0 {
		t.Error("a cancelled start still recorded")
	}
	// Idle again: a new start proceeds.
	s.Start()
	waittest.Until(t, func() bool { return s.Snapshot().Active }, "the state to be recording")
	s.Stop()
	waittest.Until(t, func() bool { return s.Snapshot().Status == recorder.StatusIdle }, "the state to be idle")
}

// A start that fails at the picker or at the encoder settles to Idle
// with the reason as the module's error state, logged and notified; the
// next start clears it.
func TestFailedStartsResetWithTheirReason(t *testing.T) {
	logged := logtest.Tee(t)
	noEncoder := fmt.Errorf("recorder: %w: llvmpipe encodes no H.264", recorder.ErrNoVideoEncoder)
	for name, engine := range map[string]*recordertest.Engine{
		"picker":  {OpenErr: recorder.ErrPickerCancelled},
		"encoder": {StartErr: noEncoder},
	} {
		s, log := newState(t, engine, nil)
		s.Start()
		waittest.Until(t, func() bool { _, n := log.snapshot(); return len(n) == 1 }, name+" failure")
		snap := s.Snapshot()
		if snap.Status != recorder.StatusIdle || snap.Preparing || snap.Active {
			t.Errorf("%s: snapshot = %+v", name, snap)
		}
		want := recorder.ErrPickerCancelled.Error()
		if name == "encoder" {
			want = noEncoder.Error()
			if engine.Sessions()[0].Closed() != 1 {
				t.Error("an encoder failure leaked the session")
			}
		}
		if snap.Error != shelllocale.T("recorder-toast-failed") || strings.Contains(snap.Error, want) {
			t.Errorf("%s: error state %q, want the summary without %q", name, snap.Error, want)
		}
		if !strings.Contains(logged.String(), want) {
			t.Errorf("%s: log %q, want %q", name, logged.String(), want)
		}
		if _, n := log.snapshot(); n[0] != shelllocale.T("recorder-toast-failed")+": " {
			t.Errorf("%s: notice %q, want the summary without %q", name, n[0], want)
		}
		log.mu.Lock()
		app := log.apps[0]
		log.mu.Unlock()
		if want := shelllocale.T("notification-source-recorder"); app != want || app == identity.Name {
			t.Errorf("%s: notified as %q, want %q", name, app, want)
		}
		engine.OpenErr, engine.StartErr = nil, nil
		s.Start()
		if got := s.Snapshot().Error; got != "" {
			t.Errorf("%s: a new start kept the error %q", name, got)
		}
		waittest.Until(t, func() bool { return s.Snapshot().Active }, name+" recording")
		s.Stop()
		waittest.Until(t, func() bool { return s.Snapshot().Status == recorder.StatusIdle }, name+" idle")
	}
}

// A recording whose file cannot be finalized is a failure with that
// reason, never "saved", even when part of the file exists.
func TestStopFailureIsReported(t *testing.T) {
	logged := logtest.Tee(t)
	engine := &recordertest.Engine{WriteOutput: true, StopErr: errors.New("recorder: finalize: no space left on device")}
	s, log := newState(t, engine, nil)
	s.Start()
	waittest.Until(t, func() bool { return s.Snapshot().Active }, "the state to be recording")
	s.Stop()
	waittest.Until(t, func() bool { _, n := log.snapshot(); return len(n) == 1 }, "the failure notice")
	wantFailure(t, "a failed stop", log, logged, shelllocale.T("recorder-toast-failed"), "no space left")
	if snap := s.Snapshot(); snap.Status != recorder.StatusIdle || snap.Error != shelllocale.T("recorder-toast-failed") {
		t.Errorf("after a failed stop = %+v", snap)
	}
}

func TestUnexpectedTerminationTearsDown(t *testing.T) {
	engine := &recordertest.Engine{}
	s, log := newState(t, engine, nil)
	s.Start()
	waittest.Until(t, func() bool { return s.Snapshot().Active }, "the state to be recording")
	rec := engine.Recordings()[0]
	rec.Fail(errors.New("disk full"))
	waittest.Until(t, func() bool { return s.Snapshot().Status == recorder.StatusIdle }, "the state to be idle")
	if rec.Stops() != 1 {
		t.Errorf("stops = %d", rec.Stops())
	}
	if _, n := log.snapshot(); len(n) != 1 || n[0] != shelllocale.T("recorder-toast-failed")+": " {
		t.Errorf("notices = %q, want the summary without the reason", n)
	}
	// A stale report from a finished recording is ignored.
	s.Start()
	waittest.Until(t, func() bool { return s.Snapshot().Active }, "recording again")
	rec.Fail(errors.New("late")) // the report is handled before Fail returns
	if !s.Snapshot().Active {
		t.Error("a stale termination stopped the new recording")
	}
	s.Stop()
}

func TestElapsedSkipsPausedSeconds(t *testing.T) {
	var now atomic.Int64
	at := func(seconds int64) { now.Store(1000 + seconds) }
	at(0)
	cfg := config.Defaults().Recorder
	cfg.OutputDirectory, cfg.StartDelayMs = t.TempDir(), 0
	s := recorder.NewState(&recordertest.Engine{WriteOutput: true}, func() config.RecorderConfig { return cfg }, recorder.Hooks{}, func() time.Time { return time.Unix(now.Load(), 0) })
	finishesFirst(t, s)
	require := func(when string, elapsed, pausedFor time.Duration, pausedSince time.Time) {
		t.Helper()
		snap := s.Snapshot()
		if snap.Elapsed != elapsed || snap.PausedFor != pausedFor || !snap.PausedSince.Equal(pausedSince) || !snap.Started.Equal(time.Unix(1000, 0)) {
			t.Errorf("%s: %+v, want %v recorded, %v paused, since %v", when, snap, elapsed, pausedFor, pausedSince)
		}
	}
	s.Start()
	waittest.Until(t, func() bool { return s.Snapshot().Active }, "the state to be recording")
	at(2)
	require("after two seconds", 2*time.Second, 0, time.Time{})
	if err := s.Pause(); err != nil {
		t.Fatal(err)
	}
	at(5)
	require("paused for three", 2*time.Second, 0, time.Unix(1002, 0))
	if err := s.Resume(); err != nil {
		t.Fatal(err)
	}
	at(6)
	require("a second after the resume", 3*time.Second, 3*time.Second, time.Time{})
	s.Stop()
	if snap := s.Snapshot(); snap.Elapsed != 0 || !snap.Started.IsZero() || snap.PausedFor != 0 {
		t.Errorf("a stopped recording still counts: %+v", snap)
	}
}

func TestSubscribersAreToldOfRecordedSecondsOnly(t *testing.T) {
	s, _ := newState(t, &recordertest.Engine{WriteOutput: true}, nil)
	ticks := make(chan time.Time)
	recorder.DriveElapsed(s, ticks)
	s.Start()
	waittest.Until(t, func() bool { return s.Snapshot().Active }, "the state to be recording")
	changes, stop := s.Changes()
	defer stop()
	ticks <- time.Time{}
	ticks <- time.Time{} // the first is handled
	waittest.For(t, changes, "a recorded second")
	if err := s.Pause(); err != nil {
		t.Fatal(err)
	}
	ticks <- time.Time{}
	for len(changes) > 0 {
		<-changes
	}
	ticks <- time.Time{}
	ticks <- time.Time{} // the one before is handled
	if len(changes) != 0 {
		t.Error("a paused second was told")
	}
	s.Stop()
}

func TestToggle(t *testing.T) {
	engine := &recordertest.Engine{}
	s, _ := newState(t, engine, nil)
	s.Toggle()
	waittest.Until(t, func() bool { return s.Snapshot().Active }, "the state to be recording")
	s.Toggle()
	waittest.Until(t, func() bool { return s.Snapshot().Status == recorder.StatusIdle }, "the state to be idle")
}

func TestOutputPath(t *testing.T) {
	now := time.Date(2026, 10, 1, 9, 8, 7, 0, time.Local)
	if got, err := recorder.OutputPath("/custom", config.RecorderFormatMp4, now); err != nil || got != "/custom/lys-shell-20261001-090807.mp4" {
		t.Errorf("configured = %q, %v", got, err)
	}
	if got, err := recorder.OutputPath("", config.RecorderFormatMkv, now); !errors.Is(err, recorder.ErrNoOutputDirectory) || got != "" {
		t.Errorf("no directory = %q, %v; want ErrNoOutputDirectory", got, err)
	}
}

func TestTheVideosDirectoryIsXDGsThenHomesAndNoneIsAnError(t *testing.T) {
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	for _, c := range []struct {
		vars map[string]string
		want string
	}{
		{map[string]string{xdg.VideosDirEnv: "/vids", "HOME": "/home/u"}, "/vids"},
		{map[string]string{"HOME": "/home/u"}, "/home/u/Videos"},
	} {
		if got, err := recorder.VideosDir(env(c.vars)); err != nil || got != c.want {
			t.Errorf("%v: %q, %v; want %q", c.vars, got, err, c.want)
		}
	}
	if got, err := recorder.VideosDir(env(nil)); !errors.Is(err, recorder.ErrNoOutputDirectory) || got != "" {
		t.Errorf("an empty environment = %q, %v; want ErrNoOutputDirectory, not the working directory", got, err)
	}
	cfg := config.Defaults().Recorder
	if got := recorder.WithVideosDir(cfg, "/vids").OutputDirectory; got != "/vids" {
		t.Errorf("an unset output directory resolves to %q", got)
	}
	cfg.OutputDirectory = "/mine"
	if got := recorder.WithVideosDir(cfg, "/vids").OutputDirectory; got != "/mine" {
		t.Errorf("a configured output directory became %q", got)
	}
}

func TestARecordingWithNoOutputDirectoryFailsToStart(t *testing.T) {
	logged := logtest.Tee(t)
	engine := &recordertest.Engine{}
	s, log := newState(t, engine, func(c *config.RecorderConfig) { c.OutputDirectory = "" })
	s.Start()
	waittest.Until(t, func() bool { _, n := log.snapshot(); return len(n) == 1 }, "the failure notice")
	if snap := s.Snapshot(); snap.Status != recorder.StatusIdle || snap.Active || snap.Error != shelllocale.T("recorder-toast-failed") {
		t.Errorf("snapshot = %+v, want idle with the failure", snap)
	}
	if len(engine.Sessions()) != 0 {
		t.Error("a recording with nowhere to go opened a capture session")
	}
	if !strings.Contains(logged.String(), recorder.ErrNoOutputDirectory.Error()) {
		t.Errorf("log %q, want the missing directory", logged.String())
	}
}

func TestBuildOptionsWithoutWebcam(t *testing.T) {
	cfg := config.Defaults().Recorder
	cfg.WebcamEnabled = false
	cfg.OutputDirectory = "/v"
	if opts, err := recorder.BuildOptions(cfg, time.Now()); err != nil || opts.Webcam != nil {
		t.Error("webcam disabled still overlays")
	}
}

func TestSessionCloseFailureFailsTheStoppedRecording(t *testing.T) {
	logged := logtest.Tee(t)
	closeErr := errors.New("recorder: close the compositor connection capturing DP-1: broken pipe")
	engine := &recordertest.Engine{WriteOutput: true, CloseErr: closeErr}
	s, log := newState(t, engine, nil)
	s.Start()
	waittest.Until(t, func() bool { return s.Snapshot().Active }, "the state to be recording")
	s.Stop()
	waittest.Until(t, func() bool { _, n := log.snapshot(); return len(n) == 1 }, "the failure notice")
	toasts, _ := log.snapshot()
	wantFailure(t, "a failed close", log, logged, shelllocale.T("recorder-toast-failed"), closeErr.Error())
	if slices.Contains(toasts, shelllocale.T("recorder-toast-stopped")) {
		t.Errorf("toasts = %q: a recording whose session failed to close was reported saved", toasts)
	}
	if snap := s.Snapshot(); snap.Status != recorder.StatusIdle || snap.Error != shelllocale.T("recorder-toast-failed") {
		t.Errorf("after the failed close = %+v", snap)
	}
	if got := engine.Sessions()[0].Closed(); got != 1 {
		t.Errorf("session closes %d, want 1", got)
	}
}

func TestSessionCloseFailureJoinsTheFailedStart(t *testing.T) {
	startErr := errors.New("recorder: a 64x48 H.264 encoder: out of memory")
	closeErr := errors.New("recorder: close the compositor connection capturing DP-1: broken pipe")
	engine := &recordertest.Engine{StartErr: startErr, CloseErr: closeErr}
	logged := logtest.Tee(t)
	s, log := newState(t, engine, nil)
	s.Start()
	waittest.Until(t, func() bool { _, n := log.snapshot(); return len(n) == 1 }, "the failure notice")
	if snap := s.Snapshot(); snap.Status != recorder.StatusIdle || snap.Error != shelllocale.T("recorder-toast-failed") {
		t.Errorf("after the failed start = %+v, want idle with the summary", snap)
	}
	if got := logged.String(); !strings.Contains(got, startErr.Error()) || !strings.Contains(got, closeErr.Error()) {
		t.Errorf("log = %q, want both the start and the close error", got)
	}
}

func TestSessionCloseFailureOfATerminatedRecordingIsLogged(t *testing.T) {
	logged := logtest.Tee(t)
	closeErr := errors.New("recorder: close the compositor connection capturing DP-1: broken pipe")
	engine := &recordertest.Engine{CloseErr: closeErr}
	s, _ := newState(t, engine, nil)
	s.Start()
	waittest.Until(t, func() bool { return s.Snapshot().Active }, "the state to be recording")
	engine.Recordings()[0].Fail(errors.New("disk full"))
	waittest.Until(t, func() bool { return s.Snapshot().Status == recorder.StatusIdle }, "the state to be idle")
	if got := logged.String(); !strings.Contains(got, "end the terminated recording: "+closeErr.Error()) {
		t.Errorf("log = %q, want the close error of the terminated recording", got)
	}
	if got := s.Snapshot().Error; got != shelllocale.T("recorder-toast-failed") {
		t.Errorf("error state %q, want the summary", got)
	}
	if got := logged.String(); !strings.Contains(got, "terminated unexpectedly: disk full") {
		t.Errorf("log = %q, want the termination reason", got)
	}
}

func TestARecordingWithExtrasTurnsOnTheConfiguredMicrophoneAndWebcam(t *testing.T) {
	for _, c := range []struct {
		extras          recorder.Extras
		microphone, cam bool
	}{
		{recorder.Extras{}, false, false},
		{recorder.Extras{Microphone: true}, true, false},
		{recorder.Extras{Webcam: true}, false, true},
	} {
		engine := &recordertest.Engine{}
		s, _ := newState(t, engine, func(cfg *config.RecorderConfig) {
			cfg.MicrophoneDevice, cfg.WebcamDevice = "mic0", "/dev/video2"
		})
		s.StartWith(c.extras)
		waittest.Until(t, func() bool { return s.Snapshot().Active }, "the state to be recording")
		opts := engine.Recordings()[0].Opts
		if opts.Microphone != c.microphone || (opts.Webcam != nil) != c.cam {
			t.Errorf("%+v: options %+v (webcam %+v)", c.extras, opts, opts.Webcam)
		}
		if c.microphone && opts.MicrophoneDevice != "mic0" || c.cam && opts.Webcam.Device != "/dev/video2" {
			t.Errorf("%+v: not the configured devices: %+v (webcam %+v)", c.extras, opts, opts.Webcam)
		}
		s.Stop()
		waittest.Until(t, func() bool { return s.Snapshot().Status == recorder.StatusIdle }, "the recording stopped")
	}
}

func TestTheRecordersOwnFilesAreItsRecordings(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 30, 0, 0, time.UTC)
	for _, format := range config.RecorderFormats {
		for _, path := range []func(string, config.RecorderFormat, time.Time) (string, error){recorder.OutputPath, recorder.ReplayPath} {
			saved, err := path("/videos", format, now)
			if err != nil || !recorder.IsRecording(filepath.Base(saved)) {
				t.Errorf("%s (%v) is not a recording", saved, err)
			}
		}
	}
	for _, name := range []string{"holiday.mkv", "lys-shell-notes.txt", "lys-shell-.mp4", "Screenshot_2026.png", "lys-shell-20261214.webm"} {
		if recorder.IsRecording(name) {
			t.Errorf("%s is a recording", name)
		}
	}
}

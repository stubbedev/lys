// Package recorder is the screen recorder service: the lifecycle state
// machine (idle, starting, recording, stopping), the elapsed timer,
// options from the modules.recorder config, and the engine. The engine
// asks the share picker for an output, has the compositor copy its
// frames into a buffer on the GPU behind it, encodes them to H.264 on
// that GPU's video encoder with an optional webcam overlay, mixes the
// microphone and the desktop's audio into Opus, and muxes both into MP4
// or Matroska.
package recorder

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/shell/internal/desktopnotify"
)

// Status is the lifecycle gate, updated
// synchronously so rapid clicks never double-start.
type Status int

// Statuses.
const (
	StatusIdle Status = iota
	StatusStarting
	StatusRecording
	StatusStopping
)

// String names the status.
func (s Status) String() string {
	switch s {
	case StatusStarting:
		return "starting"
	case StatusRecording:
		return "recording"
	case StatusStopping:
		return "stopping"
	}
	return "idle"
}

// Toast and notification constants.
const (
	toastIcon      = "ld-circle-dot-symbolic"
	errorIcon      = "ld-alert-triangle-symbolic"
	savedIcon      = "ld-video-symbolic"
	startToastMS   = 1000
	stopToastMS    = 1500
	elapsedTick    = time.Second
	outputDirPerms = 0o755
)

// Session is a negotiated capture source, held across the start delay
// and closed when the recording ends.
type Session interface {
	// Start records the source with opts; term reports an unexpected
	// end (a source disconnect, a full disk), never a requested Stop.
	Start(opts Options, term func(err error)) (Recording, error)
	// StartReplay records the source with opts into a ring holding the
	// last span; onKey runs after each keyframe enters it.
	StartReplay(opts Options, span time.Duration, term func(err error), onKey func()) (Replay, error)
	Close() error
}

// Recording is one running capture.
type Recording interface {
	// SetPaused pauses or resumes the capture: paused time is cut from
	// the file.
	SetPaused(paused bool)
	// Stop drains the encoders and finalizes the file, blocking until
	// it is written; the error says what of it could not be.
	Stop() error
}

// Replay is one armed instant replay.
type Replay interface {
	// Save writes what the ring holds to path as format without
	// stopping the capture.
	Save(path string, format config.RecorderFormat) error
	// Bytes is the memory the ring holds.
	Bytes() uint64
	// Stop ends the capture and frees the ring.
	Stop() error
}

// Engine opens capture sessions.
type Engine interface {
	// OpenSession negotiates the source, showing the picker when no
	// choice is remembered; ctx cancels it.
	OpenSession(ctx context.Context, cursor capture.CursorMode) (Session, error)
	// OpenOutput opens the output named output, or the focused one for
	// config.ReplayOutputFocused, without asking.
	OpenOutput(output string, cursor capture.CursorMode) (Session, error)
}

// Hooks are the user-facing reports: an OSD toast, a desktop
// notification, and Saved, the notification for a file saved at path,
// which opens it. Nil hooks are skipped.
type Hooks struct {
	Toast  func(label, icon string, durationMS uint32)
	Notify func(desktopnotify.Notice)
	Saved  func(summary, path, icon string)
}

// Change is the state the bar module, the dropdown, and the daemon
// read.
type Change struct {
	Status      Status
	Active      bool
	Paused      bool
	Preparing   bool
	ElapsedSecs uint32
	OutputPath  string
	// Error says, in the shell's words, that the last recording failed
	// to start or ended on its own, "" once a new one starts; what
	// failed is the log's.
	Error string
	// Replay is the instant replay's state, ReplayBytes the memory its
	// ring holds while armed, ReplaySaving whether a save is writing.
	Replay       ReplayStatus
	ReplayBytes  uint64
	ReplaySaving bool
}

// State is the recorder service. Safe for concurrent use.
type State struct {
	engine Engine
	config func() config.RecorderConfig
	hooks  Hooks
	now    func() time.Time

	mu          sync.Mutex
	status      Status
	active      bool
	paused      bool
	preparing   bool
	elapsed     uint32
	output      string
	failed      bool
	recording   Recording
	session     Session
	cancelStart context.CancelFunc
	// gen numbers each start, so a late termination report from an
	// earlier recording is ignored.
	gen       uint64
	timerStop chan struct{}
	changes   *feed.Feed[Change]
	// newTicker starts the elapsed-seconds clock: time.NewTicker's
	// channel and stop, a hand-driven one in tests.
	newTicker func(time.Duration) (<-chan time.Time, func())

	replayStatus  ReplayStatus
	replay        Replay
	replaySession Session
	replaySave    *replaySave
	// replayGen numbers each arming, so a late report from an earlier
	// one is ignored.
	replayGen uint64
	// replayWanted is the last modules.recorder.replay.enable applied.
	replayWanted bool
}

// NewState builds the service over an engine, reading options from
// cfg at each start and naming the files it saves by the wall time now
// reads.
func NewState(engine Engine, cfg func() config.RecorderConfig, hooks Hooks, now func() time.Time) *State {
	return &State{engine: engine, config: cfg, hooks: hooks, now: now, changes: feed.New[Change](8), newTicker: systemTicker}
}

// systemTicker is a time.Ticker as the channel and stop newTicker
// hands out.
func systemTicker(d time.Duration) (<-chan time.Time, func()) {
	t := time.NewTicker(d)
	return t.C, t.Stop
}

// Changes delivers a snapshot on every change and elapsed second to
// every subscriber; stop ends the feed.
func (s *State) Changes() (<-chan Change, func()) { return s.changes.Subscribe() }

// Snapshot reads the current state.
func (s *State) Snapshot() Change {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *State) snapshotLocked() Change {
	c := Change{
		Status:       s.status,
		Active:       s.active,
		Paused:       s.paused,
		Preparing:    s.preparing,
		ElapsedSecs:  s.elapsed,
		OutputPath:   s.output,
		Replay:       s.replayStatus,
		ReplaySaving: s.replaySave != nil,
	}
	if s.replay != nil {
		c.ReplayBytes = s.replay.Bytes()
	}
	if s.failed {
		c.Error = i18n.T("recorder-toast-failed")
	}
	return c
}

func (s *State) notify() { s.changes.Publish(s.Snapshot()) }

// Toggle keys off the lifecycle, not active: during the start delay a
// toggle cancels the pending start.
func (s *State) Toggle() {
	s.mu.Lock()
	idle := s.status == StatusIdle
	s.mu.Unlock()
	if idle {
		s.Start()
	} else {
		s.Stop()
	}
}

// Extras are what one recording takes beyond the configuration: the
// microphone and the webcam, each the device the configuration names.
type Extras struct {
	Microphone, Webcam bool
}

// on is cfg with the extras switched on; an extra not asked for keeps
// cfg's own setting.
func (x Extras) on(cfg config.RecorderConfig) config.RecorderConfig {
	cfg.Microphone = cfg.Microphone || x.Microphone
	cfg.WebcamEnabled = cfg.WebcamEnabled || x.Webcam
	return cfg
}

// Start begins a recording with the current config. The Idle→Starting
// claim is synchronous, so a second call while one is in flight is a
// no-op; the rest (picker, delay, recording) runs off the caller.
func (s *State) Start() { s.StartWith(Extras{}) }

// StartWith begins a recording as Start does, with extras on.
func (s *State) StartWith(extras Extras) {
	s.mu.Lock()
	if s.status != StatusIdle {
		s.mu.Unlock()
		return
	}
	s.status = StatusStarting
	s.preparing = true
	s.failed = false
	ctx, cancel := context.WithCancel(context.Background())
	s.cancelStart = cancel
	s.gen++
	gen := s.gen
	s.mu.Unlock()
	s.notify()
	go s.runStart(ctx, gen, extras)
}

// runStart starts a recording: the output directory, the capture session
// (first, so the picker answers the click), the announced start delay,
// then the recording.
func (s *State) runStart(ctx context.Context, gen uint64, extras Extras) {
	cfg := extras.on(s.config())
	opts, err := BuildOptions(cfg, s.now())
	if err != nil {
		s.failStart(err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(opts.OutputPath), outputDirPerms); err != nil {
		s.failStart(err)
		return
	}
	session, err := s.engine.OpenSession(ctx, opts.Cursor)
	if ctx.Err() != nil {
		if session != nil {
			closeCancelled(session)
		}
		s.resetIdle()
		return
	}
	if err != nil {
		s.failStart(err)
		return
	}
	s.toast(i18n.T("recorder-toast-starting"), toastIcon, startToastMS)
	select {
	case <-ctx.Done():
		closeCancelled(session)
		s.resetIdle()
		return
	case <-time.After(time.Duration(cfg.StartDelayMs) * time.Millisecond):
	}
	rec, err := session.Start(opts, func(err error) { s.unexpectedStop(gen, err) })
	if err != nil {
		s.failStart(errors.Join(err, session.Close()))
		return
	}
	s.commit(ctx, rec, session, opts.OutputPath)
}

// commit moves to Recording, unless a stop cancelled the
// start meanwhile, which tears the fresh recording back down.
func (s *State) commit(ctx context.Context, rec Recording, session Session, path string) {
	s.mu.Lock()
	if s.status != StatusStarting || ctx.Err() != nil {
		s.mu.Unlock()
		if err := endCapture(rec, session); err != nil {
			log.Printf("recorder: end a recording cancelled while starting: %v", err)
		}
		s.resetIdle()
		return
	}
	s.status = StatusRecording
	s.recording, s.session = rec, session
	s.output = path
	s.elapsed = 0
	s.paused = false
	s.active = true
	s.preparing = false
	s.startTimerLocked()
	s.mu.Unlock()
	s.notify()
}

func closeCancelled(session Session) {
	if err := session.Close(); err != nil {
		log.Printf("recorder: close the session of a cancelled start: %v", err)
	}
}

func endCapture(c interface{ Stop() error }, session Session) error {
	return errors.Join(c.Stop(), session.Close())
}

// failStart logs a failed start and settles to Idle with its error.
func (s *State) failStart(err error) {
	log.Printf("recorder: failed to start recording: %v", err)
	s.fail()
}

// fail settles to Idle in the failed state and reports it; the caller
// has logged what failed.
func (s *State) fail() {
	s.mu.Lock()
	s.failed = true
	s.mu.Unlock()
	s.resetIdle()
	s.showError(i18n.T("recorder-toast-failed"))
}

// unexpectedStop handles a recording that stopped by itself: a live recording that died
// on its own is torn down and reported.
func (s *State) unexpectedStop(gen uint64, err error) {
	s.mu.Lock()
	if s.status != StatusRecording || s.gen != gen {
		s.mu.Unlock()
		return
	}
	s.status = StatusStopping
	rec, session := s.recording, s.session
	s.mu.Unlock()
	log.Printf("recorder: recording terminated unexpectedly: %v", err)
	if err := endCapture(rec, session); err != nil {
		log.Printf("recorder: end the terminated recording: %v", err)
	}
	s.fail()
}

// Stop stops the recording, or cancels one still starting. Only the
// first call from Starting or Recording does work. From Recording the
// UI flips to stopped at once, the blocking finalize runs off the
// caller, and the status settles to Idle after it.
func (s *State) Stop() {
	s.mu.Lock()
	prev := s.status
	if prev == StatusIdle || prev == StatusStopping {
		s.mu.Unlock()
		return
	}
	s.status = StatusStopping
	if s.cancelStart != nil {
		s.cancelStart()
	}
	if prev == StatusStarting {
		// The in-flight start sees the cancellation and resets.
		s.mu.Unlock()
		s.notify()
		return
	}
	s.stopTimerLocked()
	s.active, s.paused, s.elapsed = false, false, 0
	rec, session, path := s.recording, s.session, s.output
	s.recording, s.session = nil, nil
	s.mu.Unlock()
	s.notify()
	go func() {
		if err := endCapture(rec, session); err != nil {
			log.Printf("recorder: end the recording to %s: %v", path, err)
			s.fail()
			return
		}
		s.mu.Lock()
		s.status = StatusIdle
		s.mu.Unlock()
		s.notify()
		if info, err := os.Stat(path); err == nil && info.Size() > 0 {
			s.toast(i18n.T("recorder-toast-stopped"), toastIcon, stopToastMS)
			if s.hooks.Saved != nil {
				s.hooks.Saved(i18n.T("recorder-notification-saved"), path, savedIcon)
			}
			return
		}
		log.Printf("recorder: recording produced no output file: %s", path)
		s.showError(i18n.T("recorder-toast-failed"))
	}()
}

// SetPaused pauses or resumes an active recording.
func (s *State) SetPaused(paused bool) {
	s.mu.Lock()
	rec := s.recording
	if !s.active || rec == nil || s.paused == paused {
		s.mu.Unlock()
		return
	}
	rec.SetPaused(paused)
	s.paused = paused
	s.mu.Unlock()
	s.notify()
}

// resetIdle returns to Idle, dropping the recording, its session, and its timer.
func (s *State) resetIdle() {
	s.mu.Lock()
	s.stopTimerLocked()
	s.status = StatusIdle
	s.preparing, s.active, s.paused = false, false, false
	s.elapsed = 0
	s.recording, s.session = nil, nil
	s.mu.Unlock()
	s.notify()
}

// startTimerLocked counts recorded seconds, skipping paused ones.
// The caller holds mu.
func (s *State) startTimerLocked() {
	stop := make(chan struct{})
	s.timerStop = stop
	newTicker := s.newTicker
	go func() {
		ticks, stopTicks := newTicker(elapsedTick)
		defer stopTicks()
		for {
			select {
			case <-stop:
				return
			case <-ticks:
				s.mu.Lock()
				if s.timerStop != stop || !s.active {
					s.mu.Unlock()
					return
				}
				if s.paused {
					s.mu.Unlock()
					continue
				}
				s.elapsed++
				s.mu.Unlock()
				s.notify()
			}
		}
	}()
}

func (s *State) stopTimerLocked() {
	if s.timerStop != nil {
		close(s.timerStop)
		s.timerStop = nil
	}
}

func (s *State) toast(label, icon string, ms uint32) {
	if s.hooks.Toast != nil {
		s.hooks.Toast(label, icon, ms)
	}
}

// showError reports summary, what failed in the shell's words, as a
// toast and as a desktop notification's summary; the error's own text
// is the log's, never either's.
func (s *State) showError(summary string) {
	s.toast(summary, errorIcon, stopToastMS)
	if s.hooks.Notify != nil {
		s.hooks.Notify(desktopnotify.Notice{AppName: i18n.T("notification-source-recorder"), Summary: summary, Icon: errorIcon})
	}
}

func cursorMode(shown bool) capture.CursorMode {
	if shown {
		return capture.CursorPainted
	}
	return capture.CursorHidden
}

// BuildOptions is the recording's options from the config, the output
// named for now; a config without an output directory is
// ErrNoOutputDirectory.
func BuildOptions(cfg config.RecorderConfig, now time.Time) (Options, error) {
	path, err := OutputPath(cfg.OutputDirectory, cfg.OutputFormat, now)
	if err != nil {
		return Options{}, err
	}
	opts := Options{
		OutputPath:       path,
		Format:           cfg.OutputFormat,
		Framerate:        cfg.Framerate,
		Cursor:           cursorMode(cfg.ShowCursor),
		Microphone:       cfg.Microphone,
		MicrophoneDevice: cfg.MicrophoneDevice,
		SystemAudio:      cfg.SystemAudio,
	}
	if cfg.WebcamEnabled {
		opts.Webcam = &Webcam{
			Device: cfg.WebcamDevice,
			X:      uint32(cfg.WebcamX),
			Y:      uint32(cfg.WebcamY),
			Size:   uint32(cfg.WebcamSize),
		}
	}
	return opts, nil
}

// OutputPath is lys-shell-<local timestamp>.<format> in dir; a
// format's name is its extension.
func OutputPath(dir string, format config.RecorderFormat, now time.Time) (string, error) {
	return outputFile(dir, recordingPrefix+now.Format("20060102-150405"), format)
}

// ReplayPath is where a replay saved at now goes: lys-shell-replay-<local
// timestamp to the millisecond>.<format>, beside the recordings, so two
// saves in one second never replace each other.
func ReplayPath(dir string, format config.RecorderFormat, now time.Time) (string, error) {
	return outputFile(dir, recordingPrefix+"replay-"+now.Format("20060102-150405.000"), format)
}

// recordingPrefix starts the name of every file the recorder saves.
const recordingPrefix = identity.Name + "-"

// IsRecording reports whether name is one the recorder saves a
// recording or a replay as: OutputPath's and ReplayPath's, in any
// format.
func IsRecording(name string) bool {
	stem, ok := strings.CutPrefix(name, recordingPrefix)
	return ok && slices.ContainsFunc(config.RecorderFormats, func(f config.RecorderFormat) bool {
		ext := "." + string(f)
		return len(stem) > len(ext) && strings.HasSuffix(stem, ext)
	})
}

// ErrNoOutputDirectory is a recording with nowhere to go: no
// output-directory configured and no videos directory found.
var ErrNoOutputDirectory = errors.New("recorder: no output directory: set modules.recorder.output-directory, XDG_VIDEOS_DIR or HOME")

func outputFile(dir, stem string, format config.RecorderFormat) (string, error) {
	if dir == "" {
		return "", ErrNoOutputDirectory
	}
	return filepath.Join(dir, stem+"."+string(format)), nil
}

// VideosDir is videos_dir as getenv reads it: $XDG_VIDEOS_DIR, else
// $HOME/Videos, else ErrNoOutputDirectory.
func VideosDir(getenv func(string) string) (string, error) {
	if dir := getenv("XDG_VIDEOS_DIR"); dir != "" {
		return dir, nil
	}
	if home := getenv("HOME"); home != "" {
		return filepath.Join(home, "Videos"), nil
	}
	return "", ErrNoOutputDirectory
}

// WithVideosDir is cfg with an empty output-directory standing for
// videos, the videos directory.
func WithVideosDir(cfg config.RecorderConfig, videos string) config.RecorderConfig {
	if cfg.OutputDirectory == "" {
		cfg.OutputDirectory = videos
	}
	return cfg
}

// FormatElapsed renders H:MM:SS above the hour, M:SS within.
func FormatElapsed(totalSecs uint32) string {
	hours := totalSecs / 3600
	minutes := (totalSecs % 3600) / 60
	seconds := totalSecs % 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%d:%02d", minutes, seconds)
}

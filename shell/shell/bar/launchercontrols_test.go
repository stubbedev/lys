package bar

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/config/configtest"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/recorder"
)

type fakeDND struct{ on bool }

func (f *fakeDND) DND() bool      { return f.on }
func (f *fakeDND) SetDND(on bool) { f.on = on }

type fakeRadio struct {
	on      bool
	readErr error
	setErr  error
}

func (f *fakeRadio) Enabled(context.Context) (bool, error) { return f.on, f.readErr }
func (f *fakeRadio) SetEnabled(_ context.Context, on bool) error {
	if f.setErr != nil {
		return f.setErr
	}
	f.on = on
	return nil
}

type fakeRecorder struct {
	active        bool
	replay        recorder.ReplayStatus
	saveErr       error
	starts, stops int
	extras        []recorder.Extras
	saves         int
}

func (f *fakeRecorder) Snapshot() recorder.Change {
	return recorder.Change{Active: f.active, Replay: f.replay}
}
func (f *fakeRecorder) Start() { f.starts++ }
func (f *fakeRecorder) StartWith(extras recorder.Extras) {
	f.starts++
	f.extras = append(f.extras, extras)
}
func (f *fakeRecorder) Stop() { f.stops++ }
func (f *fakeRecorder) SaveReplay() (string, error) {
	f.saves++
	return "/videos/replay.mkv", f.saveErr
}

type fakeOutputs struct {
	pulse.Source
	outputs []pulse.OutputDevice
	current pulse.DeviceKey
	noneErr error
	set     []pulse.DeviceKey
}

func (f *fakeOutputs) OutputDevices() []pulse.OutputDevice { return f.outputs }
func (f *fakeOutputs) DefaultSink(context.Context) (pulse.OutputDevice, error) {
	return pulse.OutputDevice{Key: f.current}, f.noneErr
}

func (f *fakeOutputs) SetDefault(_ context.Context, key pulse.DeviceKey) error {
	f.set = append(f.set, key)
	return nil
}

func titlesOf(controls []search.Control) []string {
	out := make([]string, len(controls))
	for i, c := range controls {
		out[i] = c.Title
	}
	return out
}

func runNow(t *testing.T, c search.Control) error {
	t.Helper()
	now, ok := c.Effect.(search.RunNow)
	if !ok {
		t.Fatalf("%s runs %T", c.Title, c.Effect)
	}
	return now(context.Background())
}

func TestDoNotDisturbSaysWhatChoosingItDoes(t *testing.T) {
	dnd := &fakeDND{}
	s := controlSources{dnd: dnd}
	row := s.toggles(context.Background())[0]
	if row.Title != "Turn On Do Not Disturb" {
		t.Errorf("off: %q", row.Title)
	}
	if err := runNow(t, row); err != nil || !dnd.on {
		t.Errorf("err %v, on %v", err, dnd.on)
	}
	row = s.toggles(context.Background())[0]
	if row.Title != "Turn Off Do Not Disturb" {
		t.Errorf("on: %q", row.Title)
	}
	if err := runNow(t, row); err != nil || dnd.on {
		t.Errorf("err %v, on %v", err, dnd.on)
	}
}

func TestWifiTogglesAndReportsItsFailure(t *testing.T) {
	radio := &fakeRadio{on: true}
	s := controlSources{wifi: radio}
	row := s.toggles(context.Background())[0]
	if row.Title != "Turn Off Wi-Fi" {
		t.Errorf("title %q", row.Title)
	}
	radio.setErr = errors.New("denied")
	if err := runNow(t, row); !errors.Is(err, radio.setErr) {
		t.Errorf("err = %v", err)
	}
	radio.setErr = nil
	if err := runNow(t, row); err != nil || radio.on {
		t.Errorf("err %v, on %v", err, radio.on)
	}
}

func TestWifiWhoseStateCannotBeReadOffersNoRow(t *testing.T) {
	s := controlSources{wifi: &fakeRadio{readErr: errors.New("no NetworkManager")}}
	if got := s.toggles(context.Background()); len(got) != 0 {
		t.Errorf("rows %q", titlesOf(got))
	}
}

func TestBluetoothFollowsItsAdapter(t *testing.T) {
	bt := newFakeBluetooth(bluetooth.State{Available: true, Enabled: true})
	s := controlSources{bluetooth: bt}
	row := s.toggles(context.Background())[0]
	if row.Title != "Turn Off Bluetooth" {
		t.Errorf("title %q", row.Title)
	}
	if err := runNow(t, row); err != nil || !slices.Contains(bt.calls, "disable") {
		t.Errorf("err %v, calls %q", err, bt.calls)
	}
	bt.setState(bluetooth.State{Available: true})
	row = s.toggles(context.Background())[0]
	if err := runNow(t, row); err != nil || !slices.Contains(bt.calls, "enable") {
		t.Errorf("err %v, calls %q", err, bt.calls)
	}
	bt.setState(bluetooth.State{})
	if got := s.toggles(context.Background()); len(got) != 0 {
		t.Errorf("no adapter, rows %q", titlesOf(got))
	}
}

func TestAudioOutputsOfferEveryOneButTheCurrent(t *testing.T) {
	speakers := pulse.OutputDevice{Key: pulse.DeviceKey{Index: 1}, Name: "speakers", Description: "Speakers"}
	headset := pulse.OutputDevice{Key: pulse.DeviceKey{Index: 2}, Name: "headset"}
	audio := &fakeOutputs{outputs: []pulse.OutputDevice{speakers, headset}, current: speakers.Key}
	s := controlSources{audio: audio}
	rows := s.toggles(context.Background())
	if got, want := titlesOf(rows), []string{"Switch Audio to \u2068headset\u2069"}; !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if err := runNow(t, rows[0]); err != nil || !slices.Equal(audio.set, []pulse.DeviceKey{headset.Key}) {
		t.Errorf("err %v, set %v", err, audio.set)
	}
	audio.current, audio.noneErr = pulse.DeviceKey{}, pulse.ErrNoDefaultDevice
	if got, want := titlesOf(s.toggles(context.Background())), []string{"Switch Audio to \u2068Speakers\u2069", "Switch Audio to \u2068headset\u2069"}; !slices.Equal(got, want) {
		t.Errorf("no default: rows %q, want %q", got, want)
	}
}

func TestAudioOutputsOfferNoOutputWithNothingPluggedIn(t *testing.T) {
	speakers := pulse.OutputDevice{Key: pulse.DeviceKey{Index: 1}, Name: "speakers", Description: "Speakers"}
	hdmi := pulse.OutputDevice{Key: pulse.DeviceKey{Index: 2}, Name: "hdmi", Description: "HDMI"}
	hdmi.Device = unplug(hdmi.Device)
	audio := &fakeOutputs{outputs: []pulse.OutputDevice{speakers, hdmi}, current: speakers.Key}
	s := controlSources{audio: audio}
	if got := titlesOf(s.toggles(context.Background())); len(got) != 0 {
		t.Errorf("rows %q, want none: the HDMI sink has no display", got)
	}
	hdmi.Ports[0].Available = true
	audio.outputs = []pulse.OutputDevice{speakers, hdmi}
	if got, want := titlesOf(s.toggles(context.Background())), []string{"Switch Audio to \u2068HDMI\u2069"}; !slices.Equal(got, want) {
		t.Errorf("plugged: rows %q, want %q", got, want)
	}
}

func TestMediaControlsFollowTheActivePlayer(t *testing.T) {
	s := controlSources{media: newFakeMedia()}
	if got := s.mediaControls(context.Background()); len(got) != 0 {
		t.Errorf("no player, rows %q", titlesOf(got))
	}
	playing := mpris.Player{BusName: "org.mpris.MediaPlayer2.x", Identity: "X", Title: "Song", Artist: "Band", State: mpris.StatePlaying, CanGoNext: true}
	media := newFakeMedia(playing)
	s = controlSources{media: media}
	rows := s.mediaControls(context.Background())
	if got, want := titlesOf(rows), []string{"Pause Media", "Next Track"}; !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if rows[0].Subtitle != "Song · Band" {
		t.Errorf("subtitle %q", rows[0].Subtitle)
	}
	if err := runNow(t, rows[1]); err != nil || len(media.calls) != 1 {
		t.Errorf("err %v, calls %q", err, media.calls)
	}
	paused := mpris.Player{BusName: "org.mpris.MediaPlayer2.y", Identity: "Y", State: mpris.StatePaused, CanGoPrevious: true}
	rows = controlSources{media: newFakeMedia(paused)}.mediaControls(context.Background())
	if got, want := titlesOf(rows), []string{"Play Media", "Previous Track"}; !slices.Equal(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
	if rows[0].Subtitle != "Y" {
		t.Errorf("subtitle %q", rows[0].Subtitle)
	}
}

func TestMediaControlsOfferNothingForAPlayerThatRefusesControl(t *testing.T) {
	refusing, controllable := refusingAndControllablePlayers()
	if rows := (controlSources{media: newFakeMedia(refusing)}).mediaControls(context.Background()); len(rows) != 0 {
		t.Errorf("a player refusing control offered rows %q", titlesOf(rows))
	}
	media := newFakeMedia(controllable)
	rows := controlSources{media: media}.mediaControls(context.Background())
	if got, want := titlesOf(rows), []string{"Pause Media", "Next Track", "Previous Track"}; !slices.Equal(got, want) {
		t.Fatalf("a controllable player offered rows %q, want %q", got, want)
	}
	for _, row := range rows {
		if err := runNow(t, row); err != nil {
			t.Errorf("%s: %v", row.Title, err)
		}
	}
	if got, want := media.Calls(), []string{"play-pause " + controllable.BusName, "next " + controllable.BusName, "previous " + controllable.BusName}; !slices.Equal(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}
}

func TestMediaControlsOfferNoPlayOrPauseThatThePlayerRefuses(t *testing.T) {
	refused, offered := []string{"Next Track"}, []string{"Pause Media", "Next Track"}
	for _, tc := range []struct {
		name   string
		player mpris.Player
		want   []string
	}{
		{"playing, no pause", mpris.Player{State: mpris.StatePlaying, RefusesPause: true}, refused},
		{"playing, no play", mpris.Player{State: mpris.StatePlaying, RefusesPlay: true}, offered},
		{"paused, no play", mpris.Player{State: mpris.StatePaused, RefusesPlay: true}, refused},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.player.CanGoNext = true
			if got := titlesOf(controlSources{media: newFakeMedia(tc.player)}.mediaControls(t.Context())); !slices.Equal(got, tc.want) {
				t.Errorf("rows %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCaptureWaitsForThePanelToClose(t *testing.T) {
	var shots []config.ScreenshotMode
	picks := 0
	rec := &fakeRecorder{}
	s := controlSources{
		screenshot: func(mode config.ScreenshotMode, _ string) { shots = append(shots, mode) },
		recorder:   rec,
		recording:  config.RecorderConfig{Microphone: true, WebcamEnabled: true},
		pickColor:  func() { picks++ },
	}
	rows := s.captureControls(context.Background())
	want := []string{"Screenshot Region", "Screenshot Screen", "Screenshot Window", "Start Recording", "Pick Color"}
	if got := titlesOf(rows); !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if len(shots) != 0 || rec.starts != 0 || picks != 0 {
		t.Error("listing started something")
	}
	for _, r := range rows {
		closed, ok := r.Effect.(search.RunOnceClosed)
		if !ok {
			t.Fatalf("%s runs %T, with the panel on the screen", r.Title, r.Effect)
		}
		closed()
	}
	if !slices.Equal(shots, []config.ScreenshotMode{config.ScreenshotRegion, config.ScreenshotOutput, config.ScreenshotWindow}) || rec.starts != 1 || picks != 1 {
		t.Errorf("shots %q, starts %d, picks %d", shots, rec.starts, picks)
	}
}

func TestARunningRecordingOffersToStop(t *testing.T) {
	rec := &fakeRecorder{active: true}
	rows := controlSources{recorder: rec}.captureControls(context.Background())
	if got, want := titlesOf(rows), []string{"Stop Recording"}; !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if err := runNow(t, rows[0]); err != nil || rec.stops != 1 || rec.starts != 0 {
		t.Errorf("err %v, stops %d, starts %d", err, rec.stops, rec.starts)
	}
}

func TestNoServicesOfferNoRows(t *testing.T) {
	var s controlSources
	ctx := context.Background()
	if n := len(s.toggles(ctx)) + len(s.mediaControls(ctx)) + len(s.captureControls(ctx)); n != 0 {
		t.Errorf("rows = %d", n)
	}
}

func TestAServiceStartingAfterTheShellReachesTheNextSession(t *testing.T) {
	var ctx ModuleContext
	cfg := config.Defaults()
	deps := panelDeps(func() *config.Config { return cfg }, func() ModuleContext { return ctx }, panelExtras{})
	if got := deps().Toggles(context.Background()); len(got) != 0 {
		t.Fatalf("no service, rows %q", titlesOf(got))
	}
	ctx.Bluetooth = newFakeBluetooth(bluetooth.State{Available: true})
	got := deps().Toggles(context.Background())
	if want := []string{"Turn On Bluetooth"}; !slices.Equal(titlesOf(got), want) {
		t.Errorf("rows %q, want %q", titlesOf(got), want)
	}
}

func TestAPickedColorIsHandedOver(t *testing.T) {
	var got []string
	copied := func(hex string) { got = append(got, hex) }
	deliverPickedColor(func() (string, bool, error) { return "rgb(255, 0, 0)", true, nil }, copied)
	if !slices.Equal(got, []string{"rgb(255, 0, 0)"}) {
		t.Errorf("picked: %q", got)
	}
}

func TestCancellingOrFailingToPickCopiesNothing(t *testing.T) {
	copied := func(hex string) { t.Errorf("copied %s", hex) }
	deliverPickedColor(func() (string, bool, error) { return "", false, nil }, copied)
	deliverPickedColor(func() (string, bool, error) { return "#FFFFFF", false, errors.New("busy") }, copied)
}

func TestTheWallpaperRowOpensThePickerOnceThePanelHasGone(t *testing.T) {
	var ctx ModuleContext
	cfg := config.Defaults()
	opened := 0
	deps := panelDeps(func() *config.Config { return cfg }, func() ModuleContext { return ctx }, panelExtras{})
	if got := titlesOf(deps().Toggles(context.Background())); slices.Contains(got, "Choose Wallpaper") {
		t.Fatalf("a shell without a wallpaper service offers the picker: %q", got)
	}
	deps = panelDeps(func() *config.Config { return cfg }, func() ModuleContext { return ctx }, panelExtras{openWallpapers: func() { opened++ }})
	rows := deps().Toggles(context.Background())
	i := slices.IndexFunc(rows, func(c search.Control) bool { return c.Title == "Choose Wallpaper" })
	if i < 0 {
		t.Fatalf("rows %q, want the wallpaper picker", titlesOf(rows))
	}
	run, ok := rows[i].Effect.(search.RunOnceClosed)
	if !ok {
		t.Fatalf("the wallpaper row runs %T, want it once the panel has closed", rows[i].Effect)
	}
	run()
	if opened != 1 {
		t.Errorf("the picker opened %d times, want 1", opened)
	}
}

func TestAToneTypedFromTheActionsBecomesTheConfiguredDefault(t *testing.T) {
	var set []config.Write
	refused := errors.New("config: save: read-only file system")
	var saveErr error
	cfg := config.Defaults()
	ctx := headless(t, ModuleContext{WriteConfig: func(changes []config.Change, done func(error)) {
		set = append(set, configtest.Written(cfg, changes)...)
		done(saveErr)
	}})
	cfg.Launcher.Emoji.SkinTone = config.SkinToneMediumLight
	d := panelDeps(func() *config.Config { return cfg }, func() ModuleContext { return ctx }, panelExtras{})()
	if d.SkinTone != modes.ToneMediumLight {
		t.Errorf("the session's tone = %d", d.SkinTone)
	}
	var heard []error
	d.SetSkinTone(modes.ToneDark, func(err error) { heard = append(heard, err) })
	if len(set) != 1 || set[0] != (config.Write{Path: "launcher.emoji.skin-tone", Value: "dark"}) {
		t.Errorf("config writes %v", set)
	}
	saveErr = refused
	d.SetSkinTone(modes.ToneLight, func(err error) { heard = append(heard, err) })
	if len(heard) != 2 || heard[0] != nil || !errors.Is(heard[1], refused) {
		t.Errorf("the saves heard %v, want nil then the refusal", heard)
	}
	if none := panelDeps(func() *config.Config { return cfg }, func() ModuleContext { return ModuleContext{} }, panelExtras{})(); none.SetSkinTone != nil {
		t.Error("a shell without a config service offers to keep a tone")
	}
	svc := config.Load(t.TempDir(), config.DiscardDiagnostics)
	t.Cleanup(svc.Close)
	if err := svc.SetByPath(set[0].Path, set[0].Value); err != nil || svc.Config().Launcher.Emoji.SkinTone != config.SkinToneDark {
		t.Errorf("the written path: %v, tone %q", err, svc.Config().Launcher.Emoji.SkinTone)
	}
}

func TestReadingRowsReadTextAndCodes(t *testing.T) {
	var reads []config.ScreenReading
	s := controlSources{readScreen: func(k config.ScreenReading) { reads = append(reads, k) }}
	rows := s.captureControls(context.Background())
	if got, want := titlesOf(rows), []string{"Copy Text from Screen", "Scan QR Code"}; !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if len(reads) != 0 {
		t.Fatal("listing read the screen")
	}
	for _, r := range rows {
		closed, ok := r.Effect.(search.RunOnceClosed)
		if !ok {
			t.Fatalf("%s runs %T, with the panel on the screen", r.Title, r.Effect)
		}
		closed()
	}
	if !slices.Equal(reads, []config.ScreenReading{config.ScreenReadText, config.ScreenReadQR}) {
		t.Fatalf("reads %v", reads)
	}

	if rows := (controlSources{}).captureControls(context.Background()); len(rows) != 0 {
		t.Fatalf("without a reader rows %q, want none", titlesOf(rows))
	}
}

func TestTheWallpaperPickersSaveIsHeardOnTheLoop(t *testing.T) {
	refused := errors.New("config: save: read-only file system")
	var queued []func()
	var writes []string
	write := savedOnLoop(func(changes []config.Change, done func(error)) {
		for _, c := range changes {
			writes = append(writes, c.Path)
		}
		done(refused)
	}, func(fn func()) { queued = append(queued, fn) })
	var heard []error
	write([]config.Change{config.Set("wallpaper", map[string]any{"wallpaper": "/w/a.png"})}, func(err error) { heard = append(heard, err) })
	if len(heard) != 0 || len(queued) != 1 {
		t.Fatalf("the outcome came off the loop: heard %v, %d queued", heard, len(queued))
	}
	queued[0]()
	if !slices.Equal(writes, []string{"wallpaper"}) || len(heard) != 1 || !errors.Is(heard[0], refused) {
		t.Errorf("writes %v, heard %v; want the refusal once on the loop", writes, heard)
	}
}

func TestRecordingWithTheMicrophoneOrTheWebcamIsOfferedWhereTheConfigLeavesThemOff(t *testing.T) {
	rec := &fakeRecorder{}
	rows := controlSources{recorder: rec}.captureControls(context.Background())
	want := []string{shelllocale.T("launcher-control-record-start"), shelllocale.T("launcher-control-record-microphone"), shelllocale.T("launcher-control-record-webcam")}
	if got := titlesOf(rows); !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	for _, r := range rows[1:] {
		closed, ok := r.Effect.(search.RunOnceClosed)
		if !ok {
			t.Fatalf("%s runs %T, with the panel on the screen", r.Title, r.Effect)
		}
		closed()
	}
	if want := []recorder.Extras{{Microphone: true}, {Webcam: true}}; !slices.Equal(rec.extras, want) {
		t.Errorf("started with %+v, want %+v", rec.extras, want)
	}
	on := controlSources{recorder: rec, recording: config.RecorderConfig{Microphone: true}}.captureControls(context.Background())
	if got := titlesOf(on); slices.Contains(got, shelllocale.T("launcher-control-record-microphone")) {
		t.Errorf("a microphone always recorded is offered again: %q", got)
	}
	if got := titlesOf(controlSources{recorder: &fakeRecorder{active: true}}.captureControls(context.Background())); len(got) != 1 {
		t.Errorf("while recording %q, want Stop Recording alone", got)
	}
}

func TestTheInstantReplayIsSavedOnlyWhileArmed(t *testing.T) {
	for _, status := range []recorder.ReplayStatus{recorder.ReplayOff, recorder.ReplayStarting} {
		rows := controlSources{recorder: &fakeRecorder{replay: status}}.captureControls(context.Background())
		if slices.Contains(titlesOf(rows), shelllocale.T("launcher-control-replay-save")) {
			t.Errorf("replay %s offers a save", status)
		}
	}
	rec := &fakeRecorder{replay: recorder.ReplayArmed}
	rows := controlSources{recorder: rec}.captureControls(context.Background())
	save := rows[slices.Index(titlesOf(rows), shelllocale.T("launcher-control-replay-save"))]
	if err := runNow(t, save); err != nil || rec.saves != 1 {
		t.Errorf("save: %v, %d saves", err, rec.saves)
	}
	rec.saveErr = recorder.ErrReplaySaving
	if err := runNow(t, save); !errors.Is(err, recorder.ErrReplaySaving) {
		t.Errorf("a refused save: %v", err)
	}
}

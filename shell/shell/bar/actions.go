package bar

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/shell/internal/audiolevel"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/shell/service/brightnessipc"
	"github.com/stubbedev/lys/shell/service/recorder"
	"github.com/stubbedev/lys/shell/service/sessionctl"
	"github.com/stubbedev/lys/shell/shell/powermenu"
)

// runClickAction dispatches one binding: brightness steps and toggles
// drive every backlight natively, the shell's builtins run in-process,
// and everything else shells out.
func runClickAction(ctx ModuleContext, action config.ClickAction) {
	switch action.Kind {
	case config.ClickNone:
	case config.ClickDropdown:
		log.Printf("click: dropdown %q not available yet", action.Dropdown)
	case config.ClickShell:
		runCommandLine(ctx, action.Command)
	case config.ClickBrightness:
		stepBrightness(ctx, action.Brightness)
	case config.ClickBrightnessToggle:
		toggleBrightness(ctx)
	case config.ClickShellBuiltin:
		runBuiltin(ctx, action.Builtin)
	case config.ClickScreenshot:
		if ctx.Screenshot == nil {
			log.Printf("click: %s: no screenshot host", action)
			return
		}
		ctx.Screenshot(action.Screenshot.Mode, action.Screenshot.Output)
	case config.ClickScreenRead:
		if ctx.ReadScreen == nil {
			log.Printf("click: %s: no screenshot host", action)
			return
		}
		ctx.ReadScreen(action.Reading)
	}
}

// runBuiltin applies b to the running shell's own state; a service the
// shell runs without leaves it undone, and says so.
func runBuiltin(ctx ModuleContext, b config.ShellBuiltin) {
	switch b {
	case config.ShellBuiltinIdleToggle, config.ShellBuiltinIdleToggleIndefinite:
		if ctx.IdleInhibit == nil {
			log.Printf("click: %s: no idle inhibitor", b)
			return
		}
		length := ctx.IdleInhibit.Duration()
		if b == config.ShellBuiltinIdleToggleIndefinite {
			length = inhibitduration.Duration{}
		}
		ctx.IdleInhibit.Toggle(length)
	case config.ShellBuiltinDndToggle:
		if ctx.Notifications == nil {
			log.Printf("click: %s: no notification service", b)
			return
		}
		ctx.Notifications.ToggleDND()
	case config.ShellBuiltinFocusEnd:
		if ctx.Focus == nil {
			log.Printf("click: %s: no Focus sessions", b)
			return
		}
		ctx.Focus.End()
	default:
		run, ok := recorderBuiltins[b]
		if !ok {
			log.Printf("click: unknown builtin %s", b)
			return
		}
		if ctx.Recorder == nil {
			log.Printf("click: %s: no recorder", b)
			return
		}
		run(ctx.Recorder)
	}
}

// recorderBuiltins is what each recorder builtin does to the recorder.
var recorderBuiltins = map[config.ShellBuiltin]func(*recorder.State){
	config.ShellBuiltinRecorderToggle: (*recorder.State).Toggle,
	config.ShellBuiltinRecorderStart:  (*recorder.State).Start,
	config.ShellBuiltinRecorderStop:   (*recorder.State).Stop,
	config.ShellBuiltinRecorderPause:  logged("pause the recording", (*recorder.State).Pause),
	config.ShellBuiltinRecorderResume: logged("resume the recording", (*recorder.State).Resume),
}

func logged(what string, do func(*recorder.State) error) func(*recorder.State) {
	return func(r *recorder.State) {
		if err := do(r); err != nil {
			log.Printf("click: %s: %v", what, err)
		}
	}
}

// powerRunner runs the power menu's commands: a built-in in process,
// off the loop, with a failure toasted on it, and a suspend sleeping as
// the live config's idle.suspend-action says; a user's command through
// the shell.
type powerRunner struct {
	session sessionctl.Session
	sleep   func() config.SleepAction
	invoke  func(func())
	toast   func(label, icon string)
	// runShell runs a user's command line (ModuleContext.RunShell).
	runShell func(line string)
}

func (r powerRunner) run(a powermenu.Action, cmd config.PowerCommand) {
	if line, ok := cmd.Shell(); ok {
		r.runShell(line)
		return
	}
	b, ok := cmd.Builtin()
	if !ok {
		return
	}
	go func() {
		err := r.builtin(context.Background(), b)
		if err == nil {
			return
		}
		log.Printf("power menu: %v", err)
		if r.toast != nil {
			r.invoke(func() { r.toast(shelllocale.T("launcher-failed", i18n.Str("what", a.Label())), a.Icon()) })
		}
	}()
}

func (r powerRunner) builtin(ctx context.Context, b config.PowerBuiltin) error {
	switch b {
	case config.PowerBuiltinLock:
		return r.session.SignalLock(ctx)
	case config.PowerBuiltinLogout:
		return r.session.Logout(ctx)
	case config.PowerBuiltinSuspend:
		return r.session.Suspend(ctx, r.sleep().PowerAction())
	case config.PowerBuiltinReboot:
		return r.session.Reboot(ctx)
	case config.PowerBuiltinPowerOff:
		return r.session.PowerOff(ctx)
	}
	return fmt.Errorf("unknown power built-in %d", uint8(b))
}

// runCommandLine runs the `lysctl audio` lines the shell can run itself
// in-process, and any other command line through the shell.
func runCommandLine(ctx ModuleContext, line string) {
	b, ok, err := parseAudioBuiltin(line)
	switch {
	case err != nil:
		log.Printf("click: %s: %v", line, err)
	case ok:
		runAudioBuiltin(ctx, line, b)
	default:
		ctx.RunShell(line)
	}
}

// audioTarget is the device a `lysctl audio` line acts on.
type audioTarget int

const (
	audioSpeaker audioTarget = iota
	audioMic
)

// device is the target's default device.
func (t audioTarget) device(ctx context.Context, src pulse.Source) (pulse.Device, error) {
	if t == audioMic {
		dev, err := src.DefaultSource(ctx)
		return dev.Device, err
	}
	dev, err := src.DefaultSink(ctx)
	return dev.Device, err
}

// audioBuiltin is a `lysctl audio` line the bar runs in-process: a mute
// toggle, or a volume level, on the speaker or the microphone.
type audioBuiltin struct {
	target audioTarget
	// level is the volume to reach; nil toggles the mute.
	level *audiolevel.Level
}

// parseAudioBuiltin reads a command line; ok is false for one the bar does
// not run in-process (one that prints, sets a mute or names a device, and
// any other command), and err names a level that does not parse.
func parseAudioBuiltin(line string) (b audioBuiltin, ok bool, err error) {
	args := strings.Fields(line)
	if len(args) < 2 || args[0] != identity.Name || args[1] != "audio" {
		return audioBuiltin{}, false, nil
	}
	args = slices.DeleteFunc(args[2:], func(arg string) bool {
		input := arg == "--input" || arg == "-i"
		if input {
			b.target = audioMic
		}
		return input
	})
	if slices.Equal(args, []string{"mute", "toggle"}) {
		return b, true, nil
	}
	if len(args) != 2 || args[0] != "volume" || strings.HasPrefix(args[1], "--") {
		return audioBuiltin{}, false, nil
	}
	level, err := audiolevel.Parse(args[1])
	if err != nil {
		return audioBuiltin{}, false, err
	}
	b.level = &level
	return b, true, nil
}

// runAudioBuiltin applies b off the loop; cmd names it in the log.
func runAudioBuiltin(ctx ModuleContext, cmd string, b audioBuiltin) {
	src := ctx.Pulse
	if src == nil {
		log.Printf("click: %s: no audio source", cmd)
		return
	}
	go func() {
		if err := applyAudioBuiltin(context.Background(), src, b); err != nil {
			log.Printf("click: %s: %v", cmd, err)
		}
	}()
}

// applyAudioBuiltin toggles the target's mute or moves its volume.
func applyAudioBuiltin(ctx context.Context, src pulse.Source, b audioBuiltin) error {
	dev, err := b.target.device(ctx, src)
	if err != nil {
		return err
	}
	if b.level == nil {
		return src.SetDeviceMute(ctx, dev.Key, !dev.Muted)
	}
	next := b.level.Apply(dev.Volume.AveragePercentage())
	return src.SetDeviceVolume(ctx, dev.Key, pulse.VolumeFromPercentage(next, dev.Volume.Channels()))
}

// stepBrightness moves every backlight by delta percent, floored at
// the configured minimum (the dimmer can never scroll fully dark; 0%
// is reserved for the toggle).
func stepBrightness(ctx ModuleContext, delta int32) {
	if ctx.Brightness == nil {
		return
	}
	change := brightnessipc.Relative(delta)
	floor := float64(ctx.Config.Brightness.MinBrightness)
	go func() {
		devices, err := ctx.Brightness.Devices(context.Background())
		if err != nil || len(devices) == 0 {
			return
		}
		for _, device := range devices {
			if err := ctx.Brightness.Set(context.Background(), device.Name, brightness.Target(change, device, floor)); err != nil {
				log.Printf("click: brightness %s: %v", device.Name, err)
			}
		}
	}()
}

// toggleBrightness decides one target state from the whole set (any
// monitor lit means blackout all, all dark restores all) so the
// monitors stay in lockstep.
func toggleBrightness(ctx ModuleContext) {
	if ctx.Brightness == nil {
		return
	}
	go func() {
		devices, err := ctx.Brightness.Devices(context.Background())
		if err != nil || len(devices) == 0 {
			return
		}
		goDark := false
		for _, device := range devices {
			if device.Brightness > 0 {
				goDark = true
				break
			}
		}
		for _, device := range devices {
			target := 0.0
			if !goDark {
				target = 100
			}
			if err := ctx.Brightness.Set(context.Background(), device.Name, target); err != nil {
				log.Printf("click: brightness toggle %s: %v", device.Name, err)
			}
		}
	}()
}

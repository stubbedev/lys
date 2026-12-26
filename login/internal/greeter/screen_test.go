package greeter

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/shell/lockview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/login/internal/accounts"
	"github.com/stubbedev/lys/login/internal/auth"
	"github.com/stubbedev/lys/login/internal/greeterstate"
	"github.com/stubbedev/lys/login/internal/layouts"
	loginscreen "github.com/stubbedev/lys/login/internal/screen"
	"github.com/stubbedev/lys/login/internal/sessions"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// fakeHandle is one greetd conversation the screen spawned.
type fakeHandle struct {
	username  string
	answers   []string
	cancelled bool
	emit      func(auth.Event)
}

func (h *fakeHandle) Answer(s string) { h.answers = append(h.answers, s) }
func (h *fakeHandle) Cancel()         { h.cancelled = true }

// rig is a screen over fakes: no greetd, no compositor.
// fakeWall is a wall clock a test moves.
type fakeWall struct {
	r *rig
}

func (w *fakeWall) Now() time.Time { return w.r.clockNow }

func (w *fakeWall) Arm(at time.Time, fn func()) {
	w.r.armedAt, w.r.armed = at, fn
	w.r.arms++
}

func (w *fakeWall) Disarm() { w.r.armed = nil }

type rig struct {
	avatar     image.Image
	loadAvatar func(string) (image.Image, error)
	prepared   *lockview.PendingBackdrop
	offLoop    func(func())
	treeFocus  bool
	// focusAsked is every widget focus was asked for, taken or refused.
	focusAsked []widget.Widget
	scale      int
	invoke     func(func())
	save       func(path, value string)
	clockNow   time.Time
	armedAt    time.Time
	armed      func()
	arms       int
	s          *screen
	convs      []*fakeHandle
	starts     []auth.Start
	presented  []func()
	// rendering holds what waits for the renderer while it opens; nil
	// runs it at once, as with none opening.
	rendering  *[]func()
	timeout    chan time.Time
	connectErr error
	focused    widget.Widget
	keyboard   bool
	quit       int
	powerMu    sync.Mutex
	power      []logind.PowerAction
	onPower    func(logind.PowerAction)
	// background is what the background image decodes to; nil fails
	// the decode.
	background image.Image
	// decode, when set, decodes the background image file in place of
	// background.
	decode func(*memory.Shared, string) (imagedecode.Decoded, error)
	// outputs are the device sizes the greeter shows on.
	outputs []image.Point
	// forgotten are the rasters the renderer was told to drop.
	forgotten      []render.ImageID
	steps          []int
	noLayoutSwitch bool
	a11y           fakeA11y
	noReader       bool
	splash         *splashFrame
	// output is the connector the greeter's window is on.
	output string
	// frame are the outputs the hand-over frame records; nil derives them
	// from outputs and scale, named Virtual-1, Virtual-2, ...
	frame []splashframe.Output
	// saveFrame, when set, records the hand-over frame in place of the
	// default write.
	saveFrame func(string, splashframe.GreeterFrame) error
	// framePath is the path the hand-over frame was recorded at, and
	// frameDir the directory the default write put it in.
	framePath, frameDir string
}

func newRig(t *testing.T, edit func(*Init)) *rig {
	t.Helper()
	return buildRig(t, edit, &rig{outputs: []image.Point{{1920, 1080}}, timeout: make(chan time.Time), scale: 1})
}

// buildRig builds r's screen over its fakes, with Init edited by edit.
func buildRig(t *testing.T, edit func(*Init), r *rig) *rig {
	t.Helper()
	face := treetest.Font(t)
	state := filepath.Join(t.TempDir(), "last-session")
	init := Init{
		Config: config.Defaults(),
		Sessions: []sessions.Session{
			{ID: "niri", Name: "Niri", Exec: []string{"niri-session"}},
			{ID: "sway", Name: "Sway", Exec: []string{"sway"}},
			{ID: "plasma-x11", Kind: sessions.X11, Name: "Plasma (X11)", Exec: []string{"startx", "/usr/bin/env", "startplasma-x11"}},
		},
		Users:      []accounts.User{{Name: "ada", DisplayName: "Ada", Home: "/home/ada"}, {Name: "bob", DisplayName: "Bob", Home: "/home/bob"}},
		StatePath:  state,
		SessionEnv: []string{posixlocale.LangEnv + "=C"},
	}
	init.Config.Login.Greeter.ShowUserList = true
	init.Config.Login.Greeter.ShowPowerButtons = true
	if edit != nil {
		edit(&init)
	}
	nextLayout := func(n int) { r.steps = append(r.steps, n) }
	if r.noLayoutSwitch {
		nextLayout = nil
	}
	r.s = newScreen(init, face, Stylesheet(init.Config), deps{
		connect: func(start auth.Start) (auth.Conversation, error) {
			if r.connectErr != nil {
				return nil, r.connectErr
			}
			r.starts = append(r.starts, start)
			return nil, nil
		},
		spawn: func(_ auth.Conversation, username string, onEvent func(auth.Event)) authHandle {
			h := &fakeHandle{username: username, emit: onEvent}
			r.convs = append(r.convs, h)
			return h
		},
		invoke: func(fn func()) {
			if r.invoke != nil {
				r.invoke(fn)
				return
			}
			fn()
		},
		saveLast: func(path, value string) error {
			if r.save != nil {
				r.save(path, value)
			}
			return greeterstate.SaveLast(path, value)
		},
		focus: func(w widget.Widget) {
			r.focusAsked = append(r.focusAsked, w)
			if !r.treeFocus || holds(r.s.root, w) {
				r.focused = w
			}
		},
		focused:      func() widget.Widget { return r.focused },
		keyboardHeld: func() bool { return r.keyboard },
		quit:         func() { r.quit++ },
		whenPresented: func(fn func()) error {
			r.presented = append(r.presented, fn)
			return nil
		},
		rendererSettled: func(fn func()) {
			if r.rendering == nil {
				fn()
				return
			}
			*r.rendering = append(*r.rendering, fn)
		},
		after: func(time.Duration) <-chan time.Time { return r.timeout },
		wall:  &fakeWall{r: r},
		now: func() time.Time {
			if r.clockNow.IsZero() {
				r.clockNow = time.Date(2026, 3, 5, 9, 7, 0, 0, time.UTC)
			}
			return r.clockNow
		},
		power: func(action logind.PowerAction) {
			if r.onPower != nil {
				r.onPower(action)
			}
			r.powerMu.Lock()
			defer r.powerMu.Unlock()
			r.power = append(r.power, action)
		},
		backdrops: lockview.Backdrops{Decode: func(mem *memory.Shared, path string) (imagedecode.Decoded, error) {
			if r.decode != nil {
				return r.decode(mem, path)
			}
			if r.background == nil {
				return imagedecode.Decoded{}, errors.New("none")
			}
			return imagedecode.Decoded{Image: r.background}, nil
		}},
		outputs: func() []image.Point { return r.outputs },
		forget:  func(id render.ImageID) { r.forgotten = append(r.forgotten, id) },
		loadAvatar: func(path string) (image.Image, error) {
			if r.loadAvatar != nil {
				return r.loadAvatar(path)
			}
			if r.avatar == nil {
				return nil, errors.New("none")
			}
			return r.avatar, nil
		},
		outputScale: func() int { return r.scale },
		prepared:    r.prepared,
		offLoop: func(fn func()) {
			if r.offLoop != nil {
				r.offLoop(fn)
				return
			}
			fn()
		},
		nextLayout: nextLayout,
		labelLayouts: func(names []string) ([]layouts.Layout, error) {
			out := make([]layouts.Layout, len(names))
			for i, name := range names {
				out[i] = layouts.Layout{Label: strings.ToUpper(name[:2]), Name: name}
			}
			return out, nil
		},
		a11y: r.a11y.deps(!r.noReader, !r.noLayoutSwitch),
		splash: func() (splashFrame, error) {
			if r.splash == nil {
				return splashFrame{}, fs.ErrNotExist
			}
			return *r.splash, nil
		},
		windowOutput: func() string { return r.output },
		frameOutputs: func() []splashframe.Output {
			if r.frame != nil {
				return r.frame
			}
			out := make([]splashframe.Output, len(r.outputs))
			for i, size := range r.outputs {
				out[i] = splashframe.Output{Name: fmt.Sprintf("Virtual-%d", i+1), Size: size, Scale: r.scale}
			}
			return out
		},
		saveFrame: func(path string, f splashframe.GreeterFrame) error {
			if r.saveFrame != nil {
				return r.saveFrame(path, f)
			}
			r.framePath = path
			if r.frameDir == "" {
				r.frameDir = t.TempDir()
			}
			return splashframe.SaveGreeterFrame(filepath.Join(r.frameDir, "greeter-frame.json"), f)
		},
	})
	t.Cleanup(r.s.saving.Wait)
	return r
}

// powerActions waits for n power actions to have run and returns them sorted:
// each runs on its own goroutine.
func (r *rig) powerActions(t *testing.T, n int) []logind.PowerAction {
	t.Helper()
	var got []logind.PowerAction
	waittest.Until(t, func() bool {
		r.powerMu.Lock()
		got = slices.Sorted(slices.Values(r.power))
		r.powerMu.Unlock()
		return len(got) >= n
	}, fmt.Sprintf("%d power actions to run", n))
	return got
}

func (r *rig) conv(t *testing.T) *fakeHandle {
	t.Helper()
	if len(r.convs) == 0 {
		t.Fatal("no conversation started")
	}
	return r.convs[len(r.convs)-1]
}

func prompt(kind auth.PromptKind, text string) auth.Event {
	return auth.Event{Kind: auth.EventPrompt, Prompt: auth.Prompt{Kind: kind, Text: text}}
}

func TestGreeterStartsRevealedAndFocused(t *testing.T) {
	r := newRig(t, nil)
	r.s.start()
	if !r.s.prompt.Reveal.Revealed() {
		t.Error("the prompt does not reveal")
	}
	if r.focused != r.s.prompt.Username {
		t.Error("with nobody remembered the username takes focus")
	}
	if r.s.prompt.Username.Placeholder() != "Username" {
		t.Errorf("placeholder = %q, want the localized one", r.s.prompt.Username.Placeholder())
	}

	r = newRig(t, func(i *Init) { i.LastUser = "ada"; i.LastSession = "sway" })
	r.s.start()
	if r.s.prompt.Username.Text() != "ada" || r.focused != r.s.prompt.Entry {
		t.Error("a remembered user pre-fills and the password takes focus")
	}
	if r.s.selectedSession().ID != "sway" {
		t.Errorf("selected session = %q, want the remembered sway", r.s.selectedSession().ID)
	}
}

// readyLines runs fn and returns the readiness lines it logged.
func readyLines(t *testing.T, fn func()) []string {
	t.Helper()
	logs := logtest.Capture(t)
	fn()
	var lines []string
	for line := range strings.Lines(logs.String()) {
		if strings.Contains(line, "greeter: ready:") {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestGreeterAnnouncesReadyOnceFormShownAndKeyboardHeld(t *testing.T) {
	for _, tc := range []struct {
		name  string
		edit  func(*Init)
		field string
	}{
		{"nobody remembered", nil, "the username field"},
		{"a remembered user", func(i *Init) { i.LastUser = "ada" }, "the password field"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, tc.edit)
			r.s.start()
			r.keyboard = true
			lines := readyLines(t, func() {
				r.s.markPresented()
				r.s.announceReady()
				r.s.markPresented()
			})
			if len(lines) != 1 || !strings.Contains(lines[0], tc.field) {
				t.Errorf("logged %q, want one line naming %s", lines, tc.field)
			}
		})
	}
}

func TestGreeterAnnouncesReadyWhicheverComesLast(t *testing.T) {
	r := newRig(t, nil)
	r.s.start()
	lines := readyLines(t, func() {
		r.s.markPresented()
		r.keyboard = true
		r.s.announceReady()
	})
	if len(lines) != 1 {
		t.Errorf("a keyboard arriving after the first frame logged %q, want one line", lines)
	}
}

func TestGreeterIsNotReadyWithoutTheFrameTheKeyboardOrTheField(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*rig)
	}{
		{"no frame on screen", func(r *rig) { r.s.start(); r.keyboard = true; r.s.announceReady() }},
		{"no keyboard from the compositor", func(r *rig) { r.s.start(); r.s.markPresented() }},
		{"no field focused", func(r *rig) { r.keyboard = true; r.s.markPresented() }},
		{"focus off the form", func(r *rig) {
			r.s.start()
			r.keyboard = true
			r.focused = r.s.drop
			r.s.markPresented()
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, nil)
			if lines := readyLines(t, func() { tc.setup(r) }); len(lines) != 0 {
				t.Errorf("logged %q before the form takes keys", lines)
			}
		})
	}
}

func TestGreeterLoginSucceeds(t *testing.T) {
	r := newRig(t, nil)
	r.s.prompt.Username.SetText(" ada ")
	r.s.submit("hunter2")
	h := r.conv(t)
	if h.username != "ada" || r.s.prompt.Username.Enabled() || r.s.prompt.Entry.Enabled() {
		t.Fatalf("a submit starts a conversation for the trimmed user with the form locked: %+v", h)
	}
	if got := r.starts[0].Session().Env; !slices.Equal(got, []string{logind.SessionTypeEnv + "=wayland", posixlocale.LangEnv + "=C"}) {
		t.Errorf("session env = %v", got)
	}
	// The command is read when greetd starts the session: a change of
	// mind mid-login is what runs.
	r.s.drop.OnSelect(1)
	if got := r.starts[0].Session().Cmd; !slices.Equal(got, []string{"sway"}) {
		t.Errorf("session command = %v, want the picked sway", got)
	}
	h.emit(prompt(auth.PromptSecret, "Password:"))
	if !slices.Equal(h.answers, []string{"hunter2"}) {
		t.Fatalf("answers = %v, want the stashed password", h.answers)
	}
	h.emit(auth.Event{Kind: auth.EventSuccess})
	if r.quit != 1 {
		t.Error("success did not hand over to greetd")
	}
}

func TestGreeterRemembersTheLoginBeforeTheSessionStarts(t *testing.T) {
	r := newRig(t, nil)
	r.s.prompt.Username.SetText(" ada ")
	r.s.drop.OnSelect(1)
	r.s.submit("hunter2")
	if got := greeterstate.LoadLast(greeterstate.LastUserPath(r.s.init.StatePath)); got != "" {
		t.Fatalf("user %q remembered before the login succeeded", got)
	}
	presented := make(chan struct{})
	r.s.d.whenPresented = func(fn func()) error {
		fn()
		close(presented)
		return nil
	}
	r.s.prompt.Reveal.Finish()
	r.starts[0].Before()
	<-presented
	if got := greeterstate.LoadLast(r.s.init.StatePath); got != "sway" {
		t.Errorf("remembered session = %q; the display manager may end the greeter as soon as the session starts", got)
	}
	if got := greeterstate.LoadLast(greeterstate.LastUserPath(r.s.init.StatePath)); got != "ada" {
		t.Errorf("remembered user = %q; the display manager may end the greeter as soon as the session starts", got)
	}
}

func TestGreeterRemembersNothingOfAFailedLogin(t *testing.T) {
	r := newRig(t, nil)
	r.s.prompt.Username.SetText("ada")
	r.s.submit("wrong")
	r.conv(t).emit(auth.Event{Kind: auth.EventFailure, Reason: "no"})
	if got := greeterstate.LoadLast(greeterstate.LastUserPath(r.s.init.StatePath)); got != "" {
		t.Errorf("a failed login remembered user %q", got)
	}
	if got := greeterstate.LoadLast(r.s.init.StatePath); got != "" {
		t.Errorf("a failed login remembered session %q", got)
	}
}

func TestGreeterSecondPromptAndInfo(t *testing.T) {
	r := newRig(t, nil)
	r.s.prompt.Username.SetText("ada")
	r.s.submit("pw")
	h := r.conv(t)
	h.emit(prompt(auth.PromptSecret, "Password:"))
	h.emit(prompt(auth.PromptInfo, "Checking"))
	if r.s.prompt.Error.Text() != "Checking" {
		t.Errorf("info = %q", r.s.prompt.Error.Text())
	}
	h.emit(prompt(auth.PromptVisible, "OTP:"))
	if !r.s.awaiting || !r.s.prompt.Entry.Enabled() || r.focused != r.s.prompt.Entry || r.s.prompt.Error.Text() != "OTP:" {
		t.Fatal("a second prompt re-enables the entry and waits")
	}
	r.s.submit("123456")
	if !slices.Equal(h.answers, []string{"pw", "123456"}) || r.s.prompt.Entry.Enabled() {
		t.Errorf("answers = %v; the entry locks again while greetd works", h.answers)
	}
	// A stray submit while greetd works is ignored.
	r.s.submit("again")
	if len(r.convs) != 1 || len(h.answers) != 2 {
		t.Error("a submit mid-conversation started or answered something")
	}
}

func TestGreeterFailureRearms(t *testing.T) {
	r := newRig(t, nil)
	r.s.prompt.Username.SetText("ada")
	r.s.submit("wrong")
	first := r.conv(t)
	first.emit(auth.Event{Kind: auth.EventFailure, Reason: "pam_authenticate: AUTH_ERR", Refusal: auth.RefusalCredentials})
	if r.s.prompt.Error.Text() != loginscreen.RefusalText(auth.RefusalCredentials) || !r.s.prompt.Entry.Enabled() || r.s.prompt.Username.Text() != "ada" {
		t.Fatal("a failure shows the reason, keeps the user and re-arms the form")
	}
	if r.quit != 0 {
		t.Error("a failure quit")
	}
	r.s.submit("right")
	if len(r.convs) != 2 {
		t.Fatal("the next submit did not start a fresh conversation")
	}
	// The dead conversation's late events change nothing.
	first.emit(auth.Event{Kind: auth.EventSuccess})
	if r.quit != 0 {
		t.Error("a stale conversation's success was taken")
	}
}

func TestGreeterRefusesAnEmptyUserAndANoGreetd(t *testing.T) {
	r := newRig(t, nil)
	r.s.submit("pw")
	if len(r.convs) != 0 || r.s.prompt.Error.Text() != "Enter a username" || r.focused != r.s.prompt.Username {
		t.Error("an empty username starts nothing and asks for one")
	}
	r.connectErr = errors.New("no GREETD_SOCK")
	r.s.prompt.Username.SetText("ada")
	r.s.submit("pw")
	if len(r.convs) != 0 || r.s.prompt.Error.Text() != "greetd unavailable" || !r.s.prompt.Entry.Enabled() {
		t.Errorf("no greetd: message %q, entry enabled %v", r.s.prompt.Error.Text(), r.s.prompt.Entry.Enabled())
	}
}

func TestGreeterUserRowAndPower(t *testing.T) {
	r := newRig(t, nil)
	if len(r.s.users) != 2 {
		t.Fatalf("user buttons = %d", len(r.s.users))
	}
	r.s.users[1].Button.OnClick()
	if r.s.prompt.Username.Text() != "bob" || r.focused != r.s.prompt.Entry || !slices.Contains(r.s.users[1].Button.Classes(), "selected") || slices.Contains(r.s.users[0].Button.Classes(), "selected") {
		t.Error("a user click fills the name, marks it and focuses the password")
	}
	many := make([]accounts.User, lockview.MaxListedUsers+1)
	for i := range many {
		many[i] = accounts.User{Name: "u", DisplayName: "U"}
	}
	if r := newRig(t, func(i *Init) { i.Users = many }); len(r.s.users) != 0 {
		t.Error("more users than the cap still listed")
	}
	if r := newRig(t, func(i *Init) { i.Config.Login.Greeter.ShowUserList = false }); len(r.s.users) != 0 {
		t.Error("show-user-list off still listed users")
	}
	// The power buttons run logind's power actions, each named under
	// its button.
	var buttons []*widget.Button
	for _, w := range treetest.WithClass(r.s.root, "lock-power-button") {
		buttons = append(buttons, w.(*widget.Button))
	}
	for _, b := range buttons {
		b.OnClick()
	}
	if got := r.powerActions(t, 3); !slices.Equal(got, []logind.PowerAction{logind.Suspend, logind.Reboot, logind.PowerOff}) {
		t.Errorf("power actions = %v", got)
	}
	if got := treetest.Labels(r.s.power); !slices.Equal(got, []string{"Sleep", "Restart", "Shut down"}) {
		t.Errorf("power names = %q", got)
	}
	for _, b := range buttons {
		if !slices.Contains(b.Classes(), css.Ghost) || !slices.Contains(b.Classes(), css.Icon) || slices.Contains(b.Classes(), "flat") {
			t.Errorf("power button classes = %v, want lys-ui's ghost icon button", b.Classes())
		}
	}
}

// TestGreeterUserButtonsAreLysUi pins the user row on lys-ui's parts:
// each user is a ghost button, never the old flat one, and the avatar
// is lys-ui's Avatar with the user's initials.
func TestGreeterUserButtonsAreLysUi(t *testing.T) {
	r := newRig(t, nil)
	for i, ub := range r.s.users {
		if !slices.Contains(ub.Button.Classes(), css.Ghost) || slices.Contains(ub.Button.Classes(), "flat") {
			t.Errorf("user %d button classes = %v", i, ub.Button.Classes())
		}
		want := ub.user.DisplayName[:1]
		if got := ub.Tile.Initials(); got != want {
			t.Errorf("user %d avatar initials = %q, want %q", i, got, want)
		}
	}
}

func TestGreeterSessionPickerAndCaps(t *testing.T) {
	if r := newRig(t, func(i *Init) { i.Sessions = i.Sessions[:1] }); r.s.drop.Visible() {
		t.Error("a single session still shows the picker")
	}
	r := newRig(t, nil)
	if !r.s.drop.Visible() {
		t.Error("two sessions hide the picker")
	}
	r.s.setCapsLock(true)
	if !r.s.prompt.Caps.Visible() || r.s.prompt.Caps.Text() != "Caps Lock is on" || !slices.Contains(r.s.prompt.Caps.Classes(), css.Warning) {
		t.Error("caps lock on shows the warning")
	}
	r.s.setCapsLock(false)
	if r.s.prompt.Caps.Visible() {
		t.Error("caps lock off keeps the warning")
	}
}

func TestThePickerNamesTheCommandLinesOwnSession(t *testing.T) {
	for want, s := range map[string]sessions.Session{"Custom": {ID: "custom"}, "Sway": {ID: "sway", Name: "Sway"}} {
		if got := sessionLabel(s); got != want {
			t.Errorf("%+v is labelled %q, want %q", s, got, want)
		}
	}
}

func TestGreeterLeavesOnlyItsBackgroundBeforeTheSessionStarts(t *testing.T) {
	r := newRig(t, nil)
	r.s.start()
	r.s.prompt.Reveal.Finish()
	left := 0
	r.s.leave(func() { left++ })
	if r.s.prompt.Reveal.Revealed() || !treetest.Contains(r.s.prompt.Reveal, r.s.power) {
		t.Fatal("the prompt and the power buttons stay up as the session starts")
	}
	if len(r.presented) != 0 {
		t.Fatal("asked for the frame before the prompt finished fading out")
	}
	r.s.prompt.Reveal.Finish()
	if len(r.presented) != 1 || left != 0 {
		t.Fatalf("%d presentation waits, left %d; want one wait for the frame without the prompt", len(r.presented), left)
	}
	r.presented[0]()
	if left != 1 {
		t.Errorf("left %d times once that frame was presented, want 1", left)
	}
}

func TestGreeterHandOverWaitsForThePresentedFrameOrTheTimeout(t *testing.T) {
	r := newRig(t, noAnimations)
	r.s.start()
	r.s.d.whenPresented = func(fn func()) error { fn(); return nil }
	r.s.handOver()

	r = newRig(t, noAnimations)
	r.s.start()
	close(r.timeout)
	r.s.handOver()
	if len(r.presented) != 1 {
		t.Errorf("%d presentation waits, want the one the timeout cut short", len(r.presented))
	}
}

func TestGreeterHandingOverStaysUpAfterTheLogin(t *testing.T) {
	r := newRig(t, func(i *Init) { i.HandOver = true })
	r.s.prompt.Username.SetText("ada")
	r.s.submit("hunter2")
	r.conv(t).emit(auth.Event{Kind: auth.EventSuccess})
	if r.quit != 0 {
		t.Error("the greeter quit and its compositor would draw a frame without it")
	}
}

func TestGreeterShowsThePromptAgainWhenTheSessionDoesNotStart(t *testing.T) {
	r := newRig(t, nil)
	r.s.start()
	r.s.prompt.Username.SetText("ada")
	r.s.submit("hunter2")
	r.s.leave(func() {})
	r.conv(t).emit(auth.Event{Kind: auth.EventFailure, Reason: "no session"})
	if !r.s.prompt.Reveal.Revealed() {
		t.Error("a session that failed to start left the login prompt hidden")
	}
}

// An X11 session is registered as one, or the desktop inside startx
// believes logind and looks for a Wayland compositor. Picked mid-login,
// its command and its type move together.
func TestAnX11SessionStartsWithItsOwnType(t *testing.T) {
	r := newRig(t, nil)
	r.s.prompt.Username.SetText("ada")
	r.s.submit("hunter2")
	r.s.drop.OnSelect(2)
	got := r.starts[0].Session()
	if !slices.Equal(got.Cmd, []string{"startx", "/usr/bin/env", "startplasma-x11"}) {
		t.Errorf("cmd = %v", got.Cmd)
	}
	if !slices.Equal(got.Env, []string{logind.SessionTypeEnv + "=x11", posixlocale.LangEnv + "=C"}) {
		t.Errorf("env = %v", got.Env)
	}
}

func TestGreeterShowsNoRawReason(t *testing.T) {
	for _, refusal := range []auth.Refusal{auth.RefusalCredentials, auth.RefusalExpired, auth.RefusalTooManyAttempts, auth.RefusalDenied, auth.RefusalUnknown} {
		r := newRig(t, nil)
		r.s.prompt.Username.SetText("ada")
		r.s.submit("pw")
		r.conv(t).emit(auth.Event{Kind: auth.EventFailure, Reason: "pam_acct_mgmt: ACCT_EXPIRED", Refusal: refusal})
		if got, want := r.s.prompt.Error.Text(), loginscreen.RefusalText(refusal); got != want {
			t.Errorf("refusal %d shows %q, want %q", refusal, got, want)
		}
	}
}

func TestGreeterKeepsAModuleErrorOverTheRefusal(t *testing.T) {
	r := newRig(t, nil)
	r.s.prompt.Username.SetText("ada")
	r.s.submit("pw")
	first := r.conv(t)
	first.emit(auth.Event{Kind: auth.EventPrompt, Prompt: auth.Prompt{Kind: auth.PromptError, Text: "The account is locked"}})
	first.emit(auth.Event{Kind: auth.EventFailure, Refusal: auth.RefusalCredentials})
	if got := r.s.prompt.Error.Text(); got != "The account is locked" {
		t.Errorf("message = %q, want the module's", got)
	}
	r.s.submit("pw")
	second := r.conv(t)
	second.emit(auth.Event{Kind: auth.EventFailure, Refusal: auth.RefusalCredentials})
	if got, want := r.s.prompt.Error.Text(), loginscreen.RefusalText(auth.RefusalCredentials); got != want {
		t.Errorf("the next attempt = %q, want %q: the module error outlived its attempt", got, want)
	}
}

func TestGreeterInfoPromptDoesNotOutliveTheRefusal(t *testing.T) {
	r := newRig(t, nil)
	r.s.prompt.Username.SetText("ada")
	r.s.submit("pw")
	c := r.conv(t)
	c.emit(auth.Event{Kind: auth.EventPrompt, Prompt: auth.Prompt{Kind: auth.PromptInfo, Text: "Last login: never"}})
	c.emit(auth.Event{Kind: auth.EventFailure, Refusal: auth.RefusalCredentials})
	if got, want := r.s.prompt.Error.Text(), loginscreen.RefusalText(auth.RefusalCredentials); got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}

func TestGreeterRevealsByTheConfiguredAnimation(t *testing.T) {
	zoom := config.AnimationZoom
	r := newRig(t, func(i *Init) { i.Config.Animations.Lock.Enter = &zoom })
	r.s.start()
	if got := r.s.prompt.Reveal.Transition(); got != widget.RevealZoom {
		t.Errorf("the prompt reveals by %v, want the configured zoom", got)
	}
	r = newRig(t, func(i *Init) {
		i.Config.Animations.Lock.Enter = &zoom
		i.Config.Animations.Enabled = false
	})
	r.s.start()
	if got := r.s.prompt.Reveal.Transition(); got != widget.RevealNone {
		t.Errorf("with animations off the prompt reveals by %v", got)
	}
}

func TestGreeterUsernameEntryOnlyWithoutAListedUser(t *testing.T) {
	r := newRig(t, nil)
	r.s.start()
	if !r.s.prompt.Username.Visible() {
		t.Fatal("with nobody picked the entry takes the name")
	}
	r.s.users[0].Button.OnClick()
	if r.s.prompt.Username.Visible() || r.s.prompt.Username.Text() != "ada" || r.focused != r.s.prompt.Entry {
		t.Error("a picked user takes the entry's place and fills it")
	}
	r.s.users[1].Button.OnClick()
	if r.s.prompt.Username.Visible() || r.s.prompt.Username.Text() != "bob" || slices.Contains(r.s.users[0].Button.Classes(), "selected") {
		t.Error("picking another user moves the pick")
	}
	r.s.users[1].Button.OnClick()
	if !r.s.prompt.Username.Visible() || r.s.prompt.Username.Text() != "" || r.focused != r.s.prompt.Username || slices.Contains(r.s.users[1].Button.Classes(), "selected") {
		t.Error("picking the user again clears the pick and hands the name back to the entry")
	}
	picked := len(r.convs)
	for _, c := range r.convs {
		if !c.cancelled {
			t.Errorf("the conversation for %s outlived its pick", c.username)
		}
	}
	r.s.submit("hunter2")
	if len(r.convs) != picked || r.s.auth != nil {
		t.Error("cleared, a login started without a name")
	}

	if r := newRig(t, func(i *Init) { i.LastUser = "ada" }); r.s.prompt.Username.Visible() {
		t.Error("a remembered listed user still shows the entry")
	}
	r = newRig(t, func(i *Init) { i.LastUser = "carol" })
	r.s.start()
	if !r.s.prompt.Username.Visible() || r.s.prompt.Username.Text() != "carol" {
		t.Error("a remembered user the list leaves out must stay in the entry")
	}
	r = newRig(t, func(i *Init) { i.LastUser = "ada"; i.Config.Login.Greeter.ShowUserList = false })
	if !r.s.prompt.Username.Visible() {
		t.Error("without the list the entry is the only way to name a user")
	}
}

// fakeLayerSession is a session listing outputs, with a layer shell or
// without one.
type fakeLayerSession struct {
	shell   *wlr.ZwlrLayerShellV1
	outputs []*app.Output
	watch   func(added, removed func(*app.Output)) func()
}

func (f fakeLayerSession) LayerShell() *wlr.ZwlrLayerShellV1 { return f.shell }

func (f fakeLayerSession) Outputs() []*app.Output { return f.outputs }

func (f fakeLayerSession) WatchOutputs(added, removed func(*app.Output)) func() {
	return f.watch(added, removed)
}

func TestCoverOutputsEveryOutputAndLaterOnes(t *testing.T) {
	a, b, c := &app.Output{}, &app.Output{}, &app.Output{}
	var covered []*app.Output
	var added func(*app.Output)
	stopped := false
	sess := fakeLayerSession{shell: &wlr.ZwlrLayerShellV1{}, outputs: []*app.Output{a, b}, watch: func(add, _ func(*app.Output)) func() {
		added = add
		return func() { stopped = true }
	}}
	stop := coverOutputs(coverable(sess), func(o *app.Output) { covered = append(covered, o) })
	if !slices.Equal(covered, []*app.Output{a, b}) {
		t.Fatalf("covered %d outputs, want the 2 there", len(covered))
	}
	added(c)
	if !slices.Equal(covered, []*app.Output{a, b, c}) {
		t.Fatal("an output plugged in later is not covered as one")
	}
	stop()
	if !stopped {
		t.Error("the watch outlives the greeter")
	}
}

func TestCoverOutputsWithoutALayerShellLeavesThemToTheWindow(t *testing.T) {
	var covered int
	sess := fakeLayerSession{outputs: []*app.Output{{}}, watch: func(_, _ func(*app.Output)) func() {
		t.Error("watching outputs nothing can cover")
		return func() {}
	}}
	stop := coverOutputs(coverable(sess), func(*app.Output) { covered++ })
	stop()
	if covered != 0 {
		t.Errorf("covered %d outputs with no layer shell", covered)
	}
}

func TestCoverIsTheBackgroundAlone(t *testing.T) {
	r := newRig(t, nil)
	out := &app.Output{}
	cfg := r.s.coverOn(out, treetest.Font(t), nil)
	if cfg.Output != out || cfg.Layer != app.LayerBackground || cfg.Keyboard != app.KeyboardNone {
		t.Errorf("cover on %p layer %v keyboard %v", cfg.Output, cfg.Layer, cfg.Keyboard)
	}
	if want := app.AnchorTop | app.AnchorBottom | app.AnchorLeft | app.AnchorRight; cfg.Anchor != want {
		t.Errorf("anchor %v, want every edge", cfg.Anchor)
	}
	if len(treetest.WithClass(cfg.Root, "lock-bg")) != 1 {
		t.Error("the cover does not paint the background")
	}
	if len(treetest.All[*widget.Entry](cfg.Root)) != 0 || len(treetest.WithClass(cfg.Root, "lock-credentials")) != 0 {
		t.Error("a cover is no second form")
	}
}

func TestTheGreeterClockWakesOncePerMinuteAndFollowsAJump(t *testing.T) {
	r := newRig(t, nil)
	r.s.clock.Arm()
	if r.arms != 1 || !r.armedAt.Equal(r.clockNow.Add(time.Minute)) {
		t.Fatalf("armed %d times for %v, want one wake for the minute after %v", r.arms, r.armedAt, r.clockNow)
	}
	r.clockNow = r.armedAt
	r.armed()
	if r.arms != 2 {
		t.Errorf("%d wakes armed after one fired, want the next one", r.arms)
	}
	r.clockNow = r.clockNow.Add(7 * time.Hour)
	r.armed()
	want := r.s.init.Config.Login.ClockFormat.Layout().Format(r.clockNow)
	if got := r.s.prompt.Clock.Text(); got != want {
		t.Errorf("after a jump the clock shows %q, want %q", got, want)
	}
}

func TestThePowerRowHasNoGlass(t *testing.T) {
	r := newRig(t, nil)
	if len(treetest.WithClass(r.s.power, "lock-power")) != 1 {
		t.Fatal("no .lock-power row")
	}
	for _, glass := range []string{css.LiquidGlass, css.Glass} {
		if len(treetest.WithClass(r.s.power, glass)) != 0 {
			t.Errorf("the power row holds a %q surface", glass)
		}
	}
}

func TestAPowerActionNeverRunsOnTheLoop(t *testing.T) {
	r := newRig(t, nil)
	loop := testbuild.GoroutineID()
	var onLoop atomic.Int32
	entered, release := make(chan struct{}, 3), make(chan struct{})
	r.onPower = func(logind.PowerAction) {
		if testbuild.GoroutineID() == loop {
			onLoop.Add(1)
		}
		entered <- struct{}{}
		<-release
	}
	buttons := treetest.WithClass(r.s.power, "lock-power-button")
	if len(buttons) != 3 {
		t.Fatalf("%d power buttons, want sleep, restart and shut down", len(buttons))
	}
	for _, b := range buttons {
		btn, ok := b.(*widget.Button)
		if !ok {
			t.Fatalf("a power button is a %T", b)
		}
		btn.OnClick()
	}
	for range buttons {
		waittest.For(t, entered, "a power action to start while the click returned")
	}
	close(release)
	r.powerActions(t, 3)
	if got := onLoop.Load(); got != 0 {
		t.Errorf("%d power actions on the loop's goroutine", got)
	}
}

// loopRig runs what is invoked on a goroutine of its own, as the real loop does.
func noAnimations(i *Init) { i.Config.Animations.Enabled = false }

func loopRig(t *testing.T, edit func(*Init)) (*rig, *atomic.Uint64) {
	t.Helper()
	r := newRig(t, edit)
	calls := make(chan func())
	t.Cleanup(func() { close(calls) })
	var loop atomic.Uint64
	go func() {
		loop.Store(testbuild.GoroutineID())
		for fn := range calls {
			fn()
		}
	}()
	r.invoke = func(fn func()) { calls <- fn }
	r.s.d.whenPresented = func(fn func()) error {
		fn()
		return nil
	}
	return r, &loop
}

func TestTheLoginIsSavedOffTheLoopBeforeThePromptLeaves(t *testing.T) {
	r, loop := loopRig(t, noAnimations)
	r.s.prompt.Username.SetText(" ada ")
	r.s.drop.OnSelect(1)
	var writes, onLoop atomic.Int32
	r.save = func(string, string) {
		writes.Add(1)
		if testbuild.GoroutineID() == loop.Load() {
			onLoop.Add(1)
		}
		if !r.s.prompt.Reveal.Revealed() {
			t.Error("the prompt left before the login was saved")
		}
	}
	r.s.start()
	r.s.prompt.Reveal.Finish()
	r.s.handOver()
	if got := writes.Load(); got != 2 {
		t.Errorf("%d writes, want the session and the user", got)
	}
	if got := onLoop.Load(); got != 0 {
		t.Errorf("%d writes on the loop's goroutine", got)
	}
	if got := greeterstate.LoadLast(greeterstate.LastUserPath(r.s.init.StatePath)); got != "ada" {
		t.Errorf("remembered user = %q", got)
	}
}

func TestAStalledDiskDoesNotHoldTheSessionBack(t *testing.T) {
	r, _ := loopRig(t, noAnimations)
	r.s.prompt.Username.SetText("ada")
	entered, release := make(chan struct{}, 2), make(chan struct{})
	r.save = func(string, string) {
		entered <- struct{}{}
		<-release
	}
	defer close(release)
	r.s.start()
	r.s.prompt.Reveal.Finish()
	done := make(chan struct{})
	go func() {
		r.s.handOver()
		close(done)
	}()
	<-entered
	close(r.timeout)
	waittest.For(t, done, "the session to hand over without waiting on the disk past the deadline")
}

func TestAnAvatarKeepsOnlyWhatItsSlotShows(t *testing.T) {
	for _, scale := range []int{1, 2, 3} {
		source := image.NewRGBA(image.Rect(0, 0, 4000, 3000))
		r := buildRig(t, func(i *Init) {
			i.Users = []accounts.User{{Name: "ada", DisplayName: "Ada", Icon: "/face"}}
		}, &rig{outputs: []image.Point{{1920, 1080}}, timeout: make(chan time.Time), scale: scale, avatar: source})
		got := r.s.avatarPicture(r.s.init.Users[0])
		if got == nil {
			t.Fatalf("scale %d: the avatar shows no image", scale)
		}
		if b := got.Bounds(); b.Dx() > lockview.AvatarPx*scale || b.Dy() > lockview.AvatarPx*scale {
			t.Errorf("scale %d: the avatar keeps %v, want at most %d on a side", scale, b, lockview.AvatarPx*scale)
		}
	}
}

func TestEveryCoverSharesTheOneBackdrop(t *testing.T) {
	decodes := 0
	r := imageRig(t, image.NewRGBA(image.Rect(0, 0, 8, 8)), image.Pt(1920, 1080), image.Pt(1280, 720), image.Pt(3840, 2160))
	if r.s.bg == nil {
		t.Fatal("the greeter has no backdrop to share")
	}
	load := r.s.d.backdrops.Decode
	r.s.d.backdrops.Decode = func(mem *memory.Shared, path string) (imagedecode.Decoded, error) {
		decodes++
		return load(mem, path)
	}
	face := treetest.Font(t)
	for range r.outputs {
		root := r.s.coverOn(&app.Output{}, face, nil).Root
		if root == nil {
			t.Fatal("a cover with nothing in it")
		}
	}
	if decodes != 0 {
		t.Errorf("%d decodes covering %d outputs: every cover draws the backdrop made once", decodes, len(r.outputs))
	}
}

// The wait for the first frame is not about the covers' pixels any more - each
// draws the splash's held frame for its own output - but about the splash's
// end: lys-wm takes the first client content on the window's output as the end
// of the splash (d24b8d0c1), so a cover committed before the window presents
// leaves that output showing the compositor's background until the window
// catches up.
func TestCoversWaitForTheGreetersFirstFrame(t *testing.T) {
	var present func()
	var presented, started, stopped int
	var c covering
	err := c.startAfter(func(fn func()) error { present = fn; return nil }, func() { presented++ }, func() func() {
		started++
		return func() { stopped++ }
	})
	if err != nil {
		t.Fatal(err)
	}
	if started != 0 {
		t.Fatal("the covers committed before the greeter's first frame, which lys-wm takes as the end of the splash on the window's output")
	}
	present()
	if presented != 1 || started != 1 {
		t.Fatalf("after the first frame: presented %d, covers started %d; want 1 and 1", presented, started)
	}
	c.end()
	if stopped != 1 {
		t.Errorf("ending stopped the covers %d times, want 1", stopped)
	}
}

func TestCoversNeverStartWithoutAFirstFrame(t *testing.T) {
	var c covering
	refused := errors.New("no window")
	err := c.startAfter(func(func()) error { return refused }, func() {}, func() func() {
		t.Error("the covers started though the greeter never presented")
		return func() {}
	})
	if !errors.Is(err, refused) {
		t.Errorf("err %v, want the presentation's", err)
	}
	c.end()
}

func TestAGreeterTakingTheScreenShowsItsWholeFormInItsFirstFrame(t *testing.T) {
	r := newRig(t, func(i *Init) { i.HandOver = true })
	r.s.start()
	if p := r.s.prompt.Reveal.Progress(); p != 1 {
		t.Errorf("the form starts at %v of its reveal; over the default black fill that first frame is black between the splash and the greeter", p)
	}
}

func TestAGreeterOnItsOwnRevealsItsForm(t *testing.T) {
	r := newRig(t, nil)
	r.s.start()
	if p := r.s.prompt.Reveal.Progress(); p == 1 {
		t.Error("a greeter that takes no screen over skipped its configured reveal")
	}
}

func holds(root, w widget.Widget) bool {
	if root == w {
		return true
	}
	parent, ok := root.(interface{ Children() []widget.Widget })
	if !ok {
		return false
	}
	for _, c := range parent.Children() {
		if holds(c, w) {
			return true
		}
	}
	return false
}

func TestAvatarsAreDecodedOffTheGreetersStart(t *testing.T) {
	caller := testbuild.GoroutineID()
	decodedOn := make(chan uint64, 1)
	shown := make(chan func(), 8)
	buildRig(t, func(i *Init) {
		i.Users = []accounts.User{{Name: "ada", DisplayName: "Ada", Icon: "/face"}, {Name: "bob", DisplayName: "Bob"}}
	}, &rig{
		outputs: []image.Point{{1920, 1080}}, timeout: make(chan time.Time), scale: 1,
		loadAvatar: func(string) (image.Image, error) {
			decodedOn <- testbuild.GoroutineID()
			return image.NewRGBA(image.Rect(0, 0, 64, 64)), nil
		},
		offLoop: func(fn func()) { go fn() },
		invoke:  func(fn func()) { shown <- fn },
	})
	if on := waittest.For(t, decodedOn, "ada's avatar decoded"); on == caller {
		t.Error("ada's avatar was decoded on the greeter's start, before its window")
	}
	waittest.For(t, shown, "ada's avatar handed to the loop")()
	select {
	case <-decodedOn:
		t.Error("bob, who has no avatar, had one decoded")
	case fn := <-shown:
		t.Errorf("a second picture reached the loop: %p", fn)
	default:
	}
}

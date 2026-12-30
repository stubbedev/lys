package greeter

import (
	"cmp"
	"image"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/greeterlocale"
	"github.com/stubbedev/lys/desktop/shell/layers"
	"github.com/stubbedev/lys/desktop/shell/lockview"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/login/internal/accounts"
	"github.com/stubbedev/lys/login/internal/auth"
	"github.com/stubbedev/lys/login/internal/fprint"
	"github.com/stubbedev/lys/login/internal/greeterstate"
	"github.com/stubbedev/lys/login/internal/layouts"
	loginscreen "github.com/stubbedev/lys/login/internal/screen"
	"github.com/stubbedev/lys/login/internal/sessions"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// t is the greeter's t! (lys-greeter.ftl, the desktop locale).
func t(id string) string { return greeterlocale.Desktop().Get(id) }

// sessionLabel is s's name in the picker; the session given after "--" has
// none of its own.
func sessionLabel(s sessions.Session) string { return cmp.Or(s.Name, t("greeter-custom-session")) }

const handOverWait = 2 * time.Second

// Init is what the greeter starts from (app.rs GreeterInit).
type Init struct {
	Config *config.Config
	// Sessions is non-empty (main enforces it).
	Sessions    []sessions.Session
	Users       []accounts.User
	LastSession string
	LastUser    string
	Layouts     map[string]string
	A11y        greeterstate.Accessibility
	StatePath   string
	SessionEnv  []string
	OnPresented func()
	HandOver    bool
}

// deps are the screen's collaborators; Run fills the production ones.
type deps struct {
	// connect opens the greetd conversation for this attempt; cmd
	// resolves the selected session at start_session.
	connect func(start auth.Start) (auth.Conversation, error)
	spawn   func(conv auth.Conversation, username string, onEvent func(auth.Event)) authHandle
	invoke  func(func())
	focus   func(widget.Widget)
	// focused is the widget the last focus landed on, nil before one
	// does.
	focused func() widget.Widget
	// keyboardHeld reports whether the compositor gives this client
	// the seat's keyboard.
	keyboardHeld  func() bool
	quit          func()
	whenPresented func(fn func()) error
	// rendererSettled runs fn once the windows' GPU renderer has reached
	// them or failed: the form's fade over the splash starts there.
	rendererSettled func(fn func())
	after           func(d time.Duration) <-chan time.Time
	// wall is the clock the greeter shows.
	wall loginscreen.WallClock
	now  func() time.Time
	// saveLast stores a remembered value; it syncs, so never on the loop.
	saveLast func(path, value string) error
	// power runs a power action to its end, off the loop.
	power     func(logind.PowerAction)
	backdrops lockview.Backdrops
	prepared  *lockview.PendingBackdrop
	// outputs are the device pixel sizes of the outputs the greeter
	// shows on, which the background is resampled to.
	outputs func() []image.Point
	// forget drops the renderer's copy of a raster that is no longer
	// drawn, before its pixels are freed.
	forget func(render.ImageID)
	// loadAvatar decodes an avatar file.
	loadAvatar func(path string) (image.Image, error)
	offLoop    func(func())
	// outputScale is the largest buffer scale of the outputs the greeter shows on.
	outputScale func() int
	// frameOutputs are the outputs the frame the greeter hands to the
	// session's compositor records, in the compositor's order.
	frameOutputs func() []splashframe.Output
	// saveFrame records the frame the greeter hands to the session's
	// compositor, at the path it is read from.
	saveFrame    func(path string, f splashframe.GreeterFrame) error
	nextLayout   func(steps int)
	labelLayouts func(names []string) ([]layouts.Layout, error)
	a11y         a11yDeps
	splash       func() (splashFrame, error)
	windowOutput func() string
}

type authHandle interface {
	Answer(string)
	Cancel()
}

// screen is the greeter UI and its login state machine.
type screen struct {
	init   Init
	d      deps
	prompt *lockview.Prompt
	root   widget.Widget
	drop   *widget.Dropdown
	power  *widget.Box
	users  []*userButton
	picked *userButton
	first  widget.Widget

	// bg is the background at the outputs' size, freed when the
	// greeter ends; nil draws the color. Its pixels live in mem.
	bg  *lockview.Backdrop
	mem memory.Shared
	// font and sheet build the cover the greeter's hand-over frame paints
	// again: the same cover its window and its layer surfaces show.
	font  render.Font
	sheet *widget.Stylesheet

	mu       sync.Mutex // guards selected: greetd reads it off the loop
	selected int

	auth    authHandle
	authGen uint64
	// moduleError is the last error a PAM module sent during this attempt,
	// which says more than the refusal that follows it.
	moduleError string
	awaiting    bool
	pending     *string
	user        string
	prompted    bool
	answered    bool
	reader      *loginscreen.FingerprintReader

	presented bool
	announced bool
	splash    *takeOver
	over      *handOver
	dissolve  *splashDissolve

	clock *loginscreen.ClockTicker

	layouts *loginscreen.KeyboardLayouts
	a11y    a11yMenu

	// saving is the write handOver may have stopped waiting for.
	saving sync.WaitGroup
}

// userButton is one account in the user list.
type userButton struct {
	*lockview.UserButton
	user accounts.User
}

// newScreen builds the greeter view: the login screen in its greeter
// mode, with the user list, the session picker and the power buttons;
// font shapes the text and sheet styles the window.
func newScreen(init Init, font render.Font, sheet *widget.Stylesheet, d deps) *screen {
	s := &screen{init: init, d: d, font: font, sheet: sheet}
	s.reader = loginscreen.NewFingerprintReader(s.showReader)
	g := init.Config.Login
	textPx := widgets.TextPx(styling.Body, 1)

	names := make([]string, len(init.Sessions))
	for i, sess := range init.Sessions {
		names[i] = sessionLabel(sess)
		if sess.ID == init.LastSession && init.LastSession != "" {
			s.selected = i
		}
	}
	s.drop = widget.NewDropdown(widget.TextFace{Font: font, Px: textPx}, names, s.selected)
	s.drop.AddClass("lock-session")
	s.drop.SetCursorName(xcursor.ShapePointer)
	s.drop.SetHAlign(widget.AlignCenter)
	s.drop.OnSelect = func(i int) {
		s.mu.Lock()
		s.selected = i
		s.mu.Unlock()
	}
	s.drop.SetVisible(len(init.Sessions) > 1)

	users := lockview.UserRow()
	if lockview.ListsUsers(g.Greeter, len(init.Users)) {
		s.populateUsers(users, font)
	} else {
		users.SetVisible(false)
	}
	rows := lockview.GreeterRows{Session: s.drop}
	rows.Power, s.power = lockview.GreeterFooter(font, g.Greeter, func(a logind.PowerAction) { go s.d.power(a) }, s.a11yButton(font))
	s.bg = s.loadBackground()
	spec := lockview.Spec{
		Mode: lockview.Greeter, Config: g, Font: font, Sheet: sheet, Backdrop: s.bg, Opaque: !init.Config.Styling.Translucent(),
		Identity: users, Greeter: rows,
		Focus: d.focus, OnSubmit: s.submit, Fingerprint: lockview.NewFingerprint(s.reader.ChoosePassword),
	}
	s.layouts = loginscreen.NewKeyboardLayouts(loginscreen.LayoutDeps{
		Invoke: d.invoke, Label: d.labelLayouts, Next: d.nextLayout, Mode: "greeter",
		Show: func([]layouts.Layout, uint32) { s.layouts.ShowOn(s.prompt) },
	})
	if s.layouts.CanSwitch() {
		spec.NextLayout = s.layouts.Cycle
	}
	surface := lockview.Build(spec)
	s.prompt, s.root = surface.Prompt, surface.Root
	if s.splash = takeOverSplash(d.splash); s.splash != nil {
		s.over = s.splash.over(surface.Root, init.Config.Animations, d.windowOutput)
		s.root = s.over.root
		s.dissolve = s.splash.dissolve
	}
	s.prompt.Username.SetVisible(s.picked == nil)
	s.prompt.Username.OnActivate = func(string) {
		s.d.focus(s.prompt.Entry)
		s.listenFor(strings.TrimSpace(s.prompt.Username.Text()))
	}
	var shown []func(time.Time) string
	if g.ShowClock {
		shown = append(shown, g.ClockFormat.Layout().Format, g.DateFormat.Layout().Format)
	}
	s.clock = loginscreen.NewClockTicker(d.wall, s.refreshClock, shown...)
	s.refreshClock()
	return s
}

// start pre-fills the remembered user and focuses the next field:
// the password when the username is known, the username otherwise.
func (s *screen) start() {
	s.applyA11y(s.init.A11y)
	s.showPrompt()
	if s.init.HandOver {
		s.prompt.Reveal.Finish()
	}
	s.first = s.prompt.Username
	if s.init.LastUser != "" {
		s.prompt.Username.SetText(s.init.LastUser)
		s.wantLayoutOf(s.init.LastUser)
		s.first = s.prompt.Entry
		s.focusFirst()
		s.listenFor(s.init.LastUser)
		return
	}
	s.focusFirst()
}

// focusFirst gives the first field the keyboard, unless the form waits under
// the splash's picture, out of the tree until fadeIn reveals and focuses it.
func (s *screen) focusFirst() {
	if s.over == nil {
		s.d.focus(s.first)
	}
}

// markPresented notes that the compositor showed the form's first frame.
func (s *screen) markPresented() {
	s.presented = true
	if s.over != nil {
		s.d.rendererSettled(s.fadeIn)
	}
	s.announceReady()
}

// fadeIn starts the form's fade over the splash's picture, with every
// cover's fade in the same moment, and gives the first field the keyboard.
func (s *screen) fadeIn() {
	s.dissolve.start(s.over)
	if s.d.focused() == nil && s.first != nil {
		s.d.focus(s.first)
	}
}

// announceReady logs, once, the moment what is typed reaches the form:
// its first frame is on screen, the compositor gives this client the
// keyboard, and a field of the form holds the focus. A compositor drops
// keys while no surface holds its keyboard, so nothing typed before this
// line is guaranteed to arrive, and everything after it is.
func (s *screen) announceReady() {
	if s.announced || !s.presented || !s.d.keyboardHeld() {
		return
	}
	var field string
	switch s.d.focused() {
	case s.prompt.Username:
		field = "username"
	case s.prompt.Entry:
		field = "password"
	default:
		return
	}
	s.announced = true
	log.Printf("greeter: ready: the form is on screen and the %s field holds the keyboard", field)
}

func (s *screen) loadBackground() *lockview.Backdrop {
	bg, err := s.d.backdrops.Background(s.d.prepared, &s.mem, s.init.Config.Login, s.init.Config.Wallpaper.Wallpaper, s.d.outputs)
	if err != nil {
		log.Printf("greeter: %v; using color fill", err)
		return nil
	}
	return bg
}

// end lets go of the background once the greeter no longer shows it.
func (s *screen) end() {
	s.screenReader(false)
	if s.bg == nil {
		return
	}
	s.bg.Retire(s.d.forget, "greeter")
	s.bg = nil
}

// populateUsers is populate_user_row: one account tile per login user
// in the .lock-users row; a click fills the username, marks the button
// selected, and focuses the password.
func (s *screen) populateUsers(row *widget.Box, font render.Font) {
	for _, u := range s.init.Users {
		ub := &userButton{UserButton: lockview.NewUserButton(font, u.DisplayName), user: u}
		if u.Icon != "" {
			s.d.offLoop(func() {
				if img := s.avatarPicture(u); img != nil {
					s.d.invoke(func() { ub.Tile.SetPicture(img) })
				}
			})
		}
		if u.Name == s.init.LastUser {
			ub.SetSelected(true)
			s.picked = ub
		}
		ub.Button.OnClick = func() { s.pickUser(ub) }
		s.users = append(s.users, ub)
		row.Append(ub.Button, false)
	}
}

func (s *screen) pickUser(picked *userButton) {
	if s.picked != nil {
		s.picked.SetSelected(false)
	}
	if picked == s.picked {
		s.picked = nil
		s.prompt.Username.SetText("")
		s.prompt.Username.SetVisible(true)
		s.listenFor("")
		s.d.focus(s.prompt.Username)
		return
	}
	s.picked = picked
	picked.SetSelected(true)
	s.prompt.Username.SetText(picked.user.Name)
	s.prompt.Username.SetVisible(false)
	s.wantLayoutOf(picked.user.Name)
	s.d.focus(s.prompt.Entry)
	s.listenFor(picked.user.Name)
}

// avatarPicture is the user's image at the size their tile shows it, nil
// when they have none that reads.
func (s *screen) avatarPicture(u accounts.User) image.Image {
	return lockview.AvatarPicture(s.d.loadAvatar, u.Icon, s.d.outputScale())
}

// selectedSession is the session the picker shows.
func (s *screen) selectedSession() sessions.Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.init.Sessions[s.selected]
}

// startedSession is what a login starts: the session the picker shows,
// registered as its kind, with SessionEnv after that so --env can
// override the type of a custom session.
func (s *screen) startedSession() auth.Session {
	return s.selectedSession().Started(s.init.SessionEnv)
}

// submit is Enter in the password entry: answer a prompt on screen, or
// start a login with the entered username.
func (s *screen) submit(value string) {
	username := strings.TrimSpace(s.prompt.Username.Text())
	if s.auth != nil && s.user != username {
		s.listenFor("")
	}
	if s.awaiting {
		s.answer(value)
		return
	}
	if s.auth != nil {
		if !s.answered {
			s.pending, s.answered = &value, true
			s.reader.Stop()
			s.setForm(false)
		}
		return
	}
	if username == "" {
		s.prompt.SetMessage(t("greeter-enter-username"))
		s.d.focus(s.prompt.Username)
		return
	}
	s.prompt.SetMessage("")
	s.setForm(false)
	s.startConversation(username, &value)
}

func (s *screen) answer(value string) {
	s.awaiting, s.answered = false, true
	if s.auth != nil {
		s.auth.Answer(value)
	}
	s.reader.Stop()
	s.prompt.Entry.SetText("")
	s.setForm(false)
}

func (s *screen) listenFor(username string) {
	if s.auth != nil && s.user == username {
		return
	}
	if s.auth != nil || s.user != username {
		s.dropAuth()
		s.reader.Reset()
	}
	if username == "" {
		s.user = ""
		return
	}
	s.startConversation(username, nil)
}

func (s *screen) dropAuth() {
	if s.auth != nil {
		s.auth.Cancel()
	}
	s.auth = nil
	s.authGen++
	s.awaiting, s.pending, s.prompted, s.answered = false, nil, false, false
	s.reader.Stop()
}

func (s *screen) startConversation(username string, password *string) {
	conv, err := s.d.connect(auth.Start{Session: s.startedSession, Before: s.handOver})
	if err != nil {
		log.Printf("greeter: cannot connect to greetd: %v", err)
		s.prompt.SetMessage(t("greeter-greetd-unavailable"))
		s.setForm(true)
		return
	}
	s.pending, s.user, s.prompted, s.answered = password, username, false, password != nil
	s.authGen++
	gen := s.authGen
	s.auth = s.d.spawn(conv, username, func(ev auth.Event) {
		s.d.invoke(func() {
			if gen == s.authGen {
				ev.Deliver(s)
			}
		})
	})
}

func (s *screen) Prompted(p auth.Prompt) { s.onPrompt(p) }

func (s *screen) Succeeded() {
	log.Printf("greeter: authentication succeeded; the session is starting")
	s.setForm(false)
	if !s.init.HandOver {
		s.d.quit()
	}
}

func (s *screen) Failed(reason string, refusal auth.Refusal) {
	log.Printf("greeter: authentication failed: %s", reason)
	refused, again := s.user, s.prompted
	s.dropAuth()
	s.prompt.SetMessage(cmp.Or(s.moduleError, loginscreen.RefusalText(refusal)))
	s.moduleError = ""
	s.show()
	// Keep the username, clear the password; the next submit starts
	// a fresh conversation (greetd cancelled this one).
	s.setForm(true)
	s.prompt.Entry.SetText("")
	s.d.focus(s.prompt.Entry)
	if again {
		s.startConversation(refused, nil)
	}
}

// onPrompt: the stashed password answers the first input prompt;
// later ones (OTP, expired password) re-enable the entry and wait for
// the next submit. Info and error prompts show their text.
func (s *screen) onPrompt(p auth.Prompt) {
	if p.Kind == auth.PromptFingerprint {
		s.onFingerprint(p.Fingerprint)
		return
	}
	if !p.WantsInput() {
		if p.Kind.Failed() {
			s.moduleError = p.Text
		}
		s.prompt.SetMessage(p.Text)
		return
	}
	s.prompted = true
	if s.pending != nil {
		answer := *s.pending
		s.pending = nil
		if s.auth != nil {
			s.auth.Answer(answer)
		}
		return
	}
	s.awaiting = true
	if !s.answered {
		return
	}
	s.prompt.SetMessage(p.Text)
	s.prompt.Entry.SetEnabled(true)
	s.prompt.Entry.SetText("")
	s.d.focus(s.prompt.Entry)
}

func (s *screen) onFingerprint(r fprint.Result) {
	if s.answered || !s.reader.Follow(r) {
		return
	}
	s.prompt.SetMessage(loginscreen.FingerprintMessage(r))
}

func (s *screen) showReader() {
	s.prompt.SetFingerprint(s.reader.Shown())
	if f := s.d.focused(); f == s.prompt.Entry || f == s.prompt.Fingerprint {
		s.d.focus(s.prompt.FocusTarget())
	}
}

// setForm enables or disables the whole login form.
func (s *screen) setForm(on bool) {
	s.prompt.Username.SetEnabled(on)
	s.prompt.Entry.SetEnabled(on)
	s.drop.SetEnabled(on)
}

// rememberedLogin is what a login leaves behind for the next one.
type rememberedLogin struct {
	session string
	user    string
	layout  string
}

// loginToRemember reads what it needs on the loop.
func (s *screen) loginToRemember() rememberedLogin {
	return rememberedLogin{session: s.selectedSession().ID, user: strings.TrimSpace(s.prompt.Username.Text()), layout: s.layouts.Active()}
}

// remember persists the session and the username for next time.
func (s *screen) remember(l rememberedLogin) {
	if err := s.d.saveLast(s.init.StatePath, l.session); err != nil {
		log.Printf("greeter: could not save last session: %v", err)
	}
	if l.user == "" {
		return
	}
	if err := s.d.saveLast(greeterstate.LastUserPath(s.init.StatePath), l.user); err != nil {
		log.Printf("greeter: could not save last user: %v", err)
	}
	path, ok := LastLayoutPath(s.init.StatePath, l.user)
	if l.layout == "" || !ok {
		return
	}
	if err := s.d.saveLast(path, l.layout); err != nil {
		log.Printf("greeter: could not save the layout %s logged in with: %v", l.user, err)
	}
}

func (s *screen) refreshClock() {
	s.prompt.SetTime(lockview.TimeTexts(s.init.Config.Login, s.d.now()))
}

// setCapsLock shows or hides the warning.
func (s *screen) setCapsLock(on bool) { s.prompt.SetCapsLock(on) }

// handOver runs between the authentication and start_session, on the worker that
// talks to greetd. The login is remembered here because the display manager may end
// the greeter as soon as the session starts, before the success event reaches the
// loop. Writing it syncs, so the loop only supplies what to write and goes on
// animating. Nothing here holds the session back for longer than handOverWait: a
// stalled disk costs what it had yet to write, not the login.
func (s *screen) handOver() {
	deadline := s.d.after(handOverWait)
	login := make(chan rememberedLogin, 1)
	s.d.invoke(func() { login <- s.loginToRemember() })
	saved := make(chan struct{})
	expired := false
	select {
	case l := <-login:
		s.saving.Go(func() {
			defer close(saved)
			s.remember(l)
		})
		select {
		case <-saved:
		case <-deadline:
			expired = true
			log.Printf("greeter: the login was not saved within %v; starting the session regardless", handOverWait)
		}
	case <-deadline:
		expired = true
		log.Printf("greeter: the loop did not answer within %v; starting the session without remembering the login", handOverWait)
	}
	shown := make(chan struct{})
	dissolve := s.handOverDissolves()
	pictures := make(chan []splashframe.GreeterOutput, 1)
	s.d.invoke(func() {
		s.leave(func() {
			// This is the frame the screen holds until the session's
			// compositor takes it over: paint it while it is still the
			// greeter's, and record it before the session starts.
			if dissolve {
				pictures <- s.handOverPictures()
			}
			close(shown)
		})
	})
	if expired {
		return
	}
	select {
	case <-shown:
		if dissolve {
			if err := s.recordHandOver(<-pictures); err != nil {
				log.Printf("%v", err)
			}
		}
	case <-deadline:
		log.Printf("greeter: the frame without the login prompt was not presented within %v; starting the session over whatever is on screen", handOverWait)
	}
}

// handOverDissolves reports whether the session takes the screen over with a
// dissolve rather than a cut: the surface the login screen leaves on
// (config.AnimLock), 0 when animations are off or the splash's theme asks for
// reduced motion. A cut needs no frame.
func (s *screen) handOverDissolves() bool {
	if s.init.Config.Animations.Reduced() {
		return false
	}
	if s.splash != nil {
		return s.splash.fadeDuration(s.init.Config.Animations) > 0
	}
	return s.init.Config.Animations.DurationFor(config.AnimLock, config.Entering) > 0
}

func (s *screen) leave(done func()) {
	present := func() {
		if err := s.d.whenPresented(done); err != nil {
			log.Printf("greeter: %v", err)
			done()
		}
	}
	reveal.Hide(s.prompt.Reveal, s.init.Config.Animations, config.AnimLock, present)
}

func (s *screen) show() {
	s.prompt.Reveal.SetOnTransitionDone(nil)
	s.showPrompt()
}

func (s *screen) showPrompt() {
	reveal.Show(s.prompt.Reveal, s.init.Config.Animations, config.AnimLock)
}

func (s *screen) outputChanged() {
	if s.over != nil {
		s.over.outputChanged()
	}
}

func (s *screen) handOverCoverOn(out *app.Output, font render.Font, sheet *widget.Stylesheet) app.LayerConfig {
	cfg := s.coverOn(out, font, sheet)
	if s.splash == nil {
		return cfg
	}
	h := s.splash.over(cfg.Root, s.init.Config.Animations, func() string { return out.Name })
	cfg.Root, cfg.OnPresented = h.root, h.present
	return cfg
}

func (s *screen) coverOn(out *app.Output, font render.Font, sheet *widget.Stylesheet) app.LayerConfig {
	return app.LayerConfig{
		Output:     out,
		Layer:      app.LayerBackground,
		Anchor:     app.AnchorTop | app.AnchorBottom | app.AnchorLeft | app.AnchorRight,
		Keyboard:   app.KeyboardNone,
		Namespace:  "lys-greeter-cover",
		Title:      layers.Wallpaper.Title(),
		Background: render.RGB(0, 0, 0),
		OwnMotion:  true,
		Root:       s.cover(font, sheet),
	}
}

// cover is what fills an output under the greeter's window: the background of
// the login screen, which every surface of the greeter shows.
func (s *screen) cover(font render.Font, sheet *widget.Stylesheet) widget.Widget {
	return lockview.Cover(lockview.Spec{Config: s.init.Config.Login, Font: font, Sheet: sheet, Backdrop: s.bg})
}

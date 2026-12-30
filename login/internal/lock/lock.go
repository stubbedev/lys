// Package lock is the login screen in its lock mode: an
// ext-session-lock surface per output, so the compositor blanks every
// output, routes input only here, and keeps the session locked if the
// shell dies. The password is verified by a PAM conversation on a
// worker goroutine (service/auth), so the event loop is never stalled.
//
// Triggers: logind's Lock and Unlock signals (loginctl lock-session,
// idle daemons), the dev.stubbe.lys.Shell1 Lock method (`lysctl session lock`,
// lys-lock), lock-on-start for autologin sessions, and the LockedHint
// restart recovery. The screen reports its state back with
// SetLockedHint.
package lock

import (
	"errors"
	"fmt"
	"image"
	"log"
	"slices"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/lockclient"
	"github.com/stubbedev/lys/desktop/shell/lockview"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/login/internal/auth"
	"github.com/stubbedev/lys/login/internal/fprint"
	"github.com/stubbedev/lys/login/internal/layouts"
	loginscreen "github.com/stubbedev/lys/login/internal/screen"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// blackout is the surface's clear color under the background, opaque
// from the first frame.
var blackout = render.RGB(0, 0, 0)

// locker is the session-lock surface the screen drives; appLocker
// adapts lys-ui's, tests substitute a fake.
type locker interface {
	// Available reports ext-session-lock-v1 support.
	Available() bool
	// Active reports a lock pending or held.
	Active() bool
	// Lock requests the session lock; cfg.Surface builds each output's
	// surface.
	Lock(cfg app.SessionLockConfig) error
	// Release unlocks a held lock or withdraws a pending one.
	Release()
	// Focus moves keyboard focus to w in the surface holding it.
	Focus(w widget.Widget)
}

// loop is the event loop the screen's timers and cross-goroutine
// events run on.
type loop interface {
	Invoke(func())
	WhenRendererSettled(func())
}

// Deps are the screen's collaborators; New fills the production ones.
type Deps struct {
	Locker locker
	Loop   loop
	// Now is the clock the grace window and the labels read.
	Now func() time.Time
	// Wall is the clock the screen shows.
	Wall loginscreen.WallClock
	// NewTimer makes a stopped Timer for a timer re-armed by every key.
	NewTimer func(fn func()) Timer
	// Auth starts a conversation; the production one is PAM against
	// the configured service for the session user.
	Auth func(service string, onEvent func(auth.Event)) authHandle
	// SetLockedHint reports the state to logind, best effort; it is called on
	// the loop, so it must not wait. nil for nothing.
	SetLockedHint func(locked bool)
	Backdrops     lockview.Backdrops
	Prepared      *lockview.PendingBackdrop
	// Outputs are the device pixel sizes of the outputs a lock covers,
	// which the background is resampled to before it is blurred.
	Outputs func() []image.Point
	// Forget drops the renderer's copy of a raster that is no longer
	// drawn, before its pixels are freed.
	Forget func(render.ImageID)
	// Tell reports the lock's state to whoever started it, as a line of the
	// lockclient contract; it is called on the loop, so it must not wait. nil
	// for nothing.
	Tell func(line string)
	// OnCapsLock calls fn with Caps Lock's state on registering and on
	// each change, on the loop, until the stop it returns; nil for no warning.
	OnCapsLock func(fn func(on bool)) (stop func())
	// OnEnded runs on the loop when a lock ends: unlocked, refused, or
	// ended by the compositor; nil for nothing.
	OnEnded          func()
	Media            mediaSource
	Events           eventSource
	Battery          func(onChange func(lockview.BatteryLevel, bool)) (stop func())
	Fingerprint      func(onResult func(fprint.Result)) (stop func())
	OnKeyboardLayout func(fn func(app.KeyboardLayout)) (stop func())
	NextLayout       func(steps int)
	LabelLayouts     func(names []string) ([]layouts.Layout, error)
	SwitchUser       func()
}

// Timer runs the function it was made with on the loop, once per Reset. A firing
// already on its way when Reset or Stop comes may still arrive, so the function
// checks it is due.
type Timer interface {
	Reset(d time.Duration)
	Stop()
}

// authHandle is the running conversation's reply side.
type mediaSource interface {
	Watch(onChange func(nowPlaying, bool)) (stop func())
	PlayPause(bus string)
	Next(bus string)
}

type authHandle interface {
	Answer(string)
	Cancel()
}

// face is one output's lock surface: the account, the prompt and the
// blank scrim.
type face struct {
	account *lockview.AccountTile
	prompt  *lockview.Prompt
	scrim   *widget.Box
	media   *lockview.MediaRow
	battery *lockview.BatteryChip
	event   *lockview.EventLine
}

// Screen is the lock screen component. Every method runs on the event
// loop; auth events and signals cross into it through Loop.Invoke.
type Screen struct {
	cfg config.LoginConfig
	// opaque draws the clock in ink rather than glass: reduced
	// transparency or high contrast.
	opaque       bool
	chargingIcon string
	anims        config.AnimationsConfig
	wallpaper    string
	font         render.Font
	sheet        *widget.Stylesheet
	d            Deps
	// account is the session user's name as the screen shows it, picture
	// their avatar once it is decoded, nil until then.
	account string
	picture image.Image

	faces []*face
	// bg is the background made once per lock, shared by every
	// output's surface and freed when the lock ends; nil draws the
	// color. Its pixels live in mem.
	bg  *lockview.Backdrop
	mem memory.Shared
	// attempts counts failures in this lock session.
	attempts uint32
	// lockedAt drives the password-free grace window.
	lockedAt time.Time
	// auth is the running conversation, nil when idle; authGen tags
	// its events so a stale conversation's late events are dropped.
	auth    authHandle
	authGen uint64
	// moduleError is the last error a PAM module sent during this attempt,
	// which says more than the refusal that follows it.
	moduleError string
	// awaiting: a prompt is on screen waiting for the next submit.
	awaiting bool
	// pending answers the conversation's first prompt: the password
	// typed before PAM asked for it.
	pending   *string
	inputOn   bool
	message   string
	blanked   bool
	caps      bool
	watching  bool
	stops     []func()
	fpStop    func()
	reader    *loginscreen.FingerprintReader
	layouts   *loginscreen.KeyboardLayouts
	media     nowPlaying
	mediaOK   bool
	battery   lockview.BatteryLevel
	batteryOK bool
	event     lockview.Event
	eventOK   bool
	eventText string
	blank     Timer
	blankDue  time.Time
	clock     *loginscreen.ClockTicker
	clockText string
	dateText  string
	// confirmed: the compositor sent locked for this lock.
	confirmed bool
	// unlocked: the last lock ended in an unlock, by password or by
	// logind.
	unlocked bool
	// leaving: an unlock is hiding the prompts before it releases the
	// lock; exiting holds the faces still hiding, and exitGen drops the
	// completions of an exit cancelled since.
	leaving bool
	exiting []*face
	exitGen uint64
}

// New builds the screen over its collaborators, asking account, the
// session user's name as the screen shows it, for the password.
// The prompt shapes text with font; sheet (the shell's stylesheet)
// styles the surfaces through the lock.css rules.
func New(cfg *config.Config, account string, font render.Font, sheet *widget.Stylesheet, d Deps) *Screen {
	s := &Screen{cfg: cfg.Login, opaque: !cfg.Styling.Translucent(), chargingIcon: cfg.Battery.ChargingIcon, anims: cfg.Animations, wallpaper: cfg.Wallpaper.Wallpaper, account: account, font: font, sheet: sheet, d: d}
	s.reader = loginscreen.NewFingerprintReader(s.showPrompt)
	var shown []func(time.Time) string
	if s.cfg.ShowClock {
		shown = append(shown, s.cfg.ClockFormat.Layout().Format, s.cfg.DateFormat.Layout().Format)
	}
	if s.showEvent() {
		shown = append(shown, strftime.HourAndMinute(false).Format)
	}
	s.clock = loginscreen.NewClockTicker(d.Wall, s.refreshClock, shown...)
	s.layouts = loginscreen.NewKeyboardLayouts(loginscreen.LayoutDeps{
		Invoke: d.Loop.Invoke, Label: d.LabelLayouts, Next: d.NextLayout, Mode: "lock",
		Show: func([]layouts.Layout, uint32) {
			for _, f := range s.faces {
				s.layouts.ShowOn(f.prompt)
			}
		},
	})
	return s
}

// Locked reports whether a lock is pending or held.
func (s *Screen) Locked() bool { return s.d.Locker.Active() }

// Lock acquires the session lock and covers every output (idempotent
// while locked). Refused, with a log line, when [lock] is disabled or
// the compositor lacks ext-session-lock-v1.
func (s *Screen) Lock() error {
	if !s.cfg.Lock.Enabled {
		return lockclient.ErrDisabled
	}
	if s.leaving {
		s.cancelExit()
		return nil
	}
	if s.d.Locker.Active() {
		return nil
	}
	if !s.d.Locker.Available() {
		return errors.New("lock: the compositor does not support ext-session-lock-v1")
	}
	s.bg = s.loadBackground()
	s.attempts = 0
	s.resetAuth()
	s.lockedAt = s.d.Now()
	s.inputOn = true
	s.message = ""
	s.blanked = false
	s.confirmed = false
	s.reader.Reset()
	s.clock.Start()
	err := s.d.Locker.Lock(app.SessionLockConfig{
		Surface:    s.buildFace,
		OnLocked:   s.onLocked,
		OnFinished: s.onFinished,
	})
	if err != nil {
		s.clock.Stop()
		s.faces = nil
		s.dropBackground()
		return fmt.Errorf("lock: cannot lock the session: %w", err)
	}
	s.startWatches()
	s.armBlank()
	return nil
}

func (s *Screen) showMedia() bool   { return s.cfg.Lock.ShowMedia && s.d.Media != nil }
func (s *Screen) showBattery() bool { return s.cfg.Lock.ShowBattery && s.d.Battery != nil }

func (s *Screen) showEvent() bool {
	return s.cfg.Lock.NextEvent != config.LockEventNothing && s.d.Events != nil
}

func (s *Screen) startWatches() {
	if s.watching {
		return
	}
	s.watching = true
	if s.d.OnCapsLock != nil {
		s.stops = append(s.stops, s.d.OnCapsLock(s.setCaps))
	}
	if s.d.OnKeyboardLayout != nil {
		s.stops = append(s.stops, s.d.OnKeyboardLayout(s.layouts.Set))
	}
	if s.showMedia() {
		s.stops = append(s.stops, s.d.Media.Watch(s.setMedia))
	}
	if s.showBattery() {
		s.stops = append(s.stops, s.d.Battery(s.setBattery))
	}
	if s.showEvent() {
		s.stops = append(s.stops, s.d.Events.Watch(s.setEvent))
	}
	s.startFingerprint()
}

func (s *Screen) stopWatches() {
	for _, stop := range s.stops {
		stop()
	}
	s.stops = nil
	s.watching = false
	s.stopFingerprint()
}

func (s *Screen) startFingerprint() {
	if s.fpStop != nil || s.d.Fingerprint == nil || !s.cfg.Lock.Fingerprint || s.exhausted() {
		return
	}
	s.fpStop = s.d.Fingerprint(s.onFingerprint)
}

func (s *Screen) stopFingerprint() {
	if s.fpStop != nil {
		s.fpStop()
		s.fpStop = nil
	}
	s.reader.Stop()
}

// showPrompt puts the fingerprint prompt or the password entry on every
// face, with keyboard focus on whichever shows.
func (s *Screen) showPrompt() {
	for _, f := range s.faces {
		f.prompt.SetFingerprint(s.reader.Shown())
	}
	s.focusEntry()
}

// choosePassword is the fingerprint prompt clicked or typed over: the
// password entry comes back for this lock, the reader still listening.
func (s *Screen) choosePassword() {
	s.Activity()
	s.reader.ChoosePassword()
}

func (s *Screen) onFingerprint(r fprint.Result) {
	if s.fpStop == nil || !s.reader.Follow(r) {
		return
	}
	s.Activity()
	if r.Matched() {
		log.Printf("lock: fingerprint matched")
		s.release()
		return
	}
	if r == fprint.NoMatch {
		s.countFailure()
		log.Printf("lock: fingerprint did not match (attempts %d)", s.attempts)
		if s.exhausted() {
			s.lockOut()
			return
		}
	}
	s.setMessage(loginscreen.FingerprintMessage(r))
}

func (s *Screen) countFailure() {
	if s.attempts < ^uint32(0) {
		s.attempts++
	}
}

func (s *Screen) lockOut() {
	s.stopFingerprint()
	s.resetAuth()
	s.setInput(false)
	s.setMessage(shelllocale.T("lock-locked-out"))
	s.clearEntries()
}

func (s *Screen) loadBackground() *lockview.Backdrop {
	prepared := s.d.Prepared
	s.d.Prepared = nil
	bg, err := s.d.Backdrops.Background(prepared, &s.mem, s.cfg, s.wallpaper, s.d.Outputs)
	if err != nil {
		log.Printf("lock: %v; using the color fill", err)
		return nil
	}
	return bg
}

// dropBackground lets go of the backdrop once no surface draws it.
func (s *Screen) dropBackground() {
	if s.bg == nil {
		return
	}
	s.bg.Retire(s.d.Forget, "lock")
	s.bg = nil
}

// buildFace builds one output's surface; lys-ui calls it for every
// output at lock time and again for each output plugged in while
// locked. A new face picks up the current state.
func (s *Screen) buildFace(*app.Output) app.LockSurface {
	account := lockview.NewAccountTile(s.font, s.account)
	if s.picture != nil {
		account.SetPicture(s.picture)
	}
	f := &face{account: account}
	spec := lockview.Spec{
		Mode: lockview.Lock, Config: s.cfg, Font: s.font, Sheet: s.sheet, Backdrop: s.bg, Opaque: s.opaque,
		Identity: account.Root,
		OnSubmit: s.Submit,
	}
	if s.d.Fingerprint != nil && s.cfg.Lock.Fingerprint {
		spec.Fingerprint = lockview.NewFingerprint(s.choosePassword)
	}
	if s.showEvent() {
		f.event = lockview.NewEventLine(s.font)
		f.event.Set(s.eventText)
		spec.Lock.Event = f.event.Root
	}
	if s.showMedia() {
		f.media = lockview.NewMediaRow(s.font, s.playPause, s.nextTrack)
		f.media.Set(s.media.Track, s.mediaOK)
		spec.Lock.Status = f.media.Root
	}
	if s.showBattery() {
		f.battery = lockview.NewBatteryChip(s.font, s.chargingIcon)
		f.battery.Set(s.battery, s.batteryOK)
		spec.Lock.Corner = f.battery.Root
	}
	if s.d.SwitchUser != nil {
		spec.Lock.Footer = lockview.SwitchUserButton(s.font, s.d.SwitchUser)
	}
	if s.layouts.CanSwitch() {
		spec.NextLayout = s.layouts.Cycle
	}
	surface := lockview.Build(spec)
	f.prompt, f.scrim = surface.Prompt, surface.Scrim
	s.layouts.ShowOn(f.prompt)
	f.prompt.SetCapsLock(s.caps)
	f.prompt.SetTime(s.clockText, s.dateText)
	f.prompt.SetMessage(s.message)
	f.prompt.Entry.SetEnabled(s.inputOn)
	f.prompt.SetFingerprint(s.reader.Shown())
	f.scrim.SetVisible(s.blanked)
	// The background is opaque at once; the prompt reveals over it once the
	// renderer settled, so it does not move to the GPU mid-reveal.
	built := false
	s.d.Loop.WhenRendererSettled(func() {
		if s.leaving {
			return
		}
		reveal.Show(f.prompt.Reveal, s.anims, config.AnimLock)
		if built && slices.Contains(s.faces, f) {
			s.d.Locker.Focus(f.prompt.FocusTarget())
		}
	})
	built = true
	s.faces = append(s.faces, f)
	var focus widget.Widget
	if f.prompt.Reveal.Revealed() {
		focus = f.prompt.FocusTarget()
	}
	return app.LockSurface{
		Title:      shelllocale.T("lock-screen"),
		Root:       surface.Root,
		Background: blackout,
		Focus:      focus,
		OnKey:      func(*widget.Router, uint32, app.Mods) { s.keyPressed() },
		OnClosed:   func() { s.dropFace(f) },
	}
}

// keyPressed is a press on any face: activity, which unblanks and re-arms
// the timer.
func (s *Screen) keyPressed() {
	s.Activity()
}

// dropFace forgets the surface of an unplugged output (or of an ended
// lock).
func (s *Screen) dropFace(f *face) {
	s.faces = slices.DeleteFunc(s.faces, func(cur *face) bool { return cur == f })
	if s.leaving {
		s.faceLeft(s.exitGen, f)
	}
}

func (s *Screen) onLocked() {
	s.confirmed = true
	s.setLockedHint(true)
	s.tell(lockclient.LockedLine)
	log.Printf("lock: session locked (%d monitors)", len(s.faces))
}

// onFinished: the compositor refused the lock (a previous lock client
// still holds the session) or ended a held one by its own policy.
func (s *Screen) onFinished() {
	s.dropExit()
	if s.confirmed {
		log.Printf("lock: the compositor ended the session lock")
		s.setLockedHint(false)
	} else {
		log.Printf("lock: compositor denied the session lock (a previous lock client " +
			"may still hold the session); on Hyprland set " +
			"misc:allow_session_lock_restore = true to allow takeover")
	}
	s.confirmed = false
	s.stopTimers()
	s.resetAuth()
	s.faces = nil
	s.dropBackground()
	s.attempts = 0
	s.lockedAt = time.Time{}
	s.unlocked = false
	s.ended()
}

func (s *Screen) ended() {
	if s.d.OnEnded != nil {
		s.d.OnEnded()
	}
}

// ForceUnlock is logind's Unlock: tear down without a password - only
// something that already authorized it (logind, a PAM agent) sends it.
func (s *Screen) ForceUnlock() { s.release() }

// Submit handles one Enter in a password entry. The first submit of a
// lock session starts a PAM conversation and stashes the value for its
// first prompt; a submit while a later prompt is on screen (an expired
// password, an OTP) answers it.
func (s *Screen) Submit(value string) {
	if s.exhausted() {
		return
	}
	if s.awaiting {
		s.awaiting = false
		if s.auth != nil {
			s.auth.Answer(value)
		}
		s.setInput(false)
		return
	}
	if s.auth != nil {
		return // a conversation runs and asked nothing: a stray submit
	}
	if grace := s.cfg.Lock.GracePeriodMS; grace > 0 && !s.lockedAt.IsZero() &&
		s.d.Now().Sub(s.lockedAt) < time.Duration(grace)*time.Millisecond {
		log.Printf("lock: unlocked within grace window")
		s.release()
		return
	}
	if value == "" {
		return
	}
	s.setInput(false)
	s.startConversation(value)
}

func (s *Screen) startConversation(first string) {
	s.pending = &first
	s.authGen++
	gen := s.authGen
	s.auth = s.d.Auth(s.cfg.Lock.PamService, func(ev auth.Event) {
		s.d.Loop.Invoke(func() {
			if gen == s.authGen {
				ev.Deliver((*authEvents)(s))
			}
		})
	})
}

type authEvents Screen

func (e *authEvents) Prompted(p auth.Prompt) { (*Screen)(e).onPrompt(p) }

func (e *authEvents) Succeeded() {
	log.Printf("lock: authentication succeeded")
	(*Screen)(e).release()
}

func (e *authEvents) Failed(reason string, refusal auth.Refusal) {
	(*Screen)(e).onFailure(reason, refusal)
}

// onPrompt answers input prompts from the stashed value when there is
// one, else re-enables the entry for the user; info and error prompts
// only show their text.
func (s *Screen) onPrompt(p auth.Prompt) {
	if !p.WantsInput() {
		if p.Kind.Failed() {
			s.moduleError = p.Text
		}
		s.setMessage(p.Text)
		return
	}
	if s.pending != nil {
		answer := *s.pending
		s.pending = nil
		if s.auth != nil {
			s.auth.Answer(answer)
		}
		return
	}
	s.awaiting = true
	s.setInput(true)
	s.clearEntries()
	s.focusEntry()
}

// onFailure counts the attempt and re-arms the entry unless the cap is
// reached.
func (s *Screen) onFailure(reason string, refusal auth.Refusal) {
	s.resetAuth()
	s.countFailure()
	log.Printf("lock: authentication failed (attempts %d): %s", s.attempts, reason)
	if s.exhausted() {
		s.stopFingerprint()
	}
	s.setInput(!s.exhausted())
	s.setMessage(s.failureText(refusal))
	s.moduleError = ""
	s.clearEntries()
	if !s.exhausted() {
		s.focusEntry()
	}
}

// failureText is show_error's message, from _lock.ftl.
func (s *Screen) failureText(r auth.Refusal) string {
	switch {
	case s.exhausted():
		return shelllocale.T("lock-locked-out")
	case s.moduleError != "":
		return s.moduleError
	case r != auth.RefusalCredentials:
		return loginscreen.RefusalText(r)
	case s.cfg.ShowFailedAttempts:
		return failedAttempts(s.attempts)
	}
	return shelllocale.T("lock-incorrect")
}

func failedAttempts(n uint32) string {
	return shelllocale.T("lock-failed-attempts", i18n.Int("count", int64(n)))
}

// exhausted reports the configured attempt cap reached (0 is no cap).
func (s *Screen) exhausted() bool {
	return s.cfg.MaxAttempts > 0 && s.attempts >= s.cfg.MaxAttempts
}

// resetAuth drops the running conversation (a blocked PAM prompt sees
// a cancellation) and its transient state.
func (s *Screen) resetAuth() {
	if s.auth != nil {
		s.auth.Cancel()
	}
	s.auth = nil
	s.authGen++
	s.awaiting = false
	s.pending = nil
}

// release unlocks: the prompts hide under the lock's exit transition,
// then the lock is released and the surfaces torn down. It is idempotent
// while the exit runs, and a Lock meanwhile cancels it.
func (s *Screen) release() {
	if s.leaving {
		return
	}
	s.leaving = true
	s.tell(lockclient.UnlockingLine)
	s.exitGen++
	gen := s.exitGen
	s.stopTimers()
	s.resetAuth()
	s.setInput(false)
	s.exiting = slices.Clone(s.faces)
	if len(s.exiting) == 0 {
		s.finishRelease()
		return
	}
	for _, f := range slices.Clone(s.exiting) {
		reveal.Hide(f.prompt.Reveal, s.anims, config.AnimLock, func() { s.faceLeft(gen, f) })
	}
}

func (s *Screen) faceLeft(gen uint64, f *face) {
	if !s.leaving || gen != s.exitGen {
		return
	}
	s.exiting = slices.DeleteFunc(s.exiting, func(cur *face) bool { return cur == f })
	if len(s.exiting) == 0 {
		s.finishRelease()
	}
}

func (s *Screen) dropExit() {
	s.leaving = false
	s.exiting = nil
	s.exitGen++
}

// cancelExit keeps the lock a re-lock asked for during the exit: the
// prompts come back and the watches run again.
func (s *Screen) cancelExit() {
	s.dropExit()
	if s.confirmed {
		s.tell(lockclient.LockedLine)
	}
	s.lockedAt = s.d.Now()
	for _, f := range s.faces {
		reveal.Show(f.prompt.Reveal, s.anims, config.AnimLock)
	}
	s.setInput(true)
	s.clock.Start()
	s.startWatches()
	s.armBlank()
	s.focusEntry()
}

func (s *Screen) finishRelease() {
	s.dropExit()
	if s.d.Locker.Active() {
		s.d.Locker.Release()
	}
	s.confirmed = false
	s.faces = nil
	s.dropBackground()
	s.lockedAt = time.Time{}
	s.attempts = 0
	s.setLockedHint(false)
	s.unlocked = true
	log.Printf("lock: session unlocked")
	s.ended()
}

func (s *Screen) setLockedHint(locked bool) {
	if s.d.SetLockedHint != nil {
		s.d.SetLockedHint(locked)
	}
}

// LockedHintCleared sets the hint again while the session is locked: a
// lys-login that unlocked it before this lock may get to clear its own late.
func (s *Screen) LockedHintCleared() {
	if s.confirmed {
		s.setLockedHint(true)
	}
}

func (s *Screen) tell(line string) {
	if s.d.Tell != nil {
		s.d.Tell(line)
	}
}

// Activity unblanks and re-arms the blank timer. Every key comes through here, so
// it allocates nothing.
func (s *Screen) Activity() {
	s.setBlanked(false)
	s.armBlank()
}

func (s *Screen) armBlank() {
	ms := s.cfg.Lock.BlankTimeoutMS
	if ms == 0 || !s.d.Locker.Active() {
		s.stopBlank()
		return
	}
	if s.blank == nil {
		s.blank = s.d.NewTimer(s.blankDueNow)
	}
	wait := time.Duration(ms) * time.Millisecond
	s.blankDue = s.d.Now().Add(wait)
	s.blank.Reset(wait)
}

func (s *Screen) stopBlank() {
	if s.blank != nil {
		s.blank.Stop()
	}
	s.blankDue = time.Time{}
}

// blankDueNow is the blank timer firing, unless a key since moved it on.
func (s *Screen) blankDueNow() {
	if s.blankDue.IsZero() || s.d.Now().Before(s.blankDue) {
		return
	}
	s.setBlanked(true)
}

func (s *Screen) setBlanked(on bool) {
	if s.blanked == on {
		return
	}
	s.blanked = on
	for _, f := range s.faces {
		f.scrim.SetVisible(on)
	}
	if on {
		s.clock.Stop()
		return
	}
	s.clock.Start()
}

// SetPicture shows img as the session user's avatar on every face, and
// on every face built after.
func (s *Screen) SetPicture(img image.Image) {
	s.picture = img
	for _, f := range s.faces {
		f.account.SetPicture(img)
	}
}

func (s *Screen) setMedia(np nowPlaying, ok bool) {
	if np == s.media && ok == s.mediaOK {
		return
	}
	s.media, s.mediaOK = np, ok
	for _, f := range s.faces {
		f.media.Set(np.Track, ok)
	}
}

func (s *Screen) setEvent(e lockview.Event, ok bool) {
	s.event, s.eventOK = e, ok
	s.refreshEvent()
}

// refreshEvent says what there is to say of the event now, and asks for the one
// after it once it has begun.
func (s *Screen) refreshEvent() {
	now, text := s.d.Now(), ""
	if s.eventOK {
		text = s.event.Text(s.cfg.Lock.NextEvent, s.cfg.ClockFormat, now)
		if !s.event.Start.After(now) {
			s.eventOK = false
			s.d.Events.Again()
		}
	}
	if text == s.eventText {
		return
	}
	s.eventText = text
	for _, f := range s.faces {
		f.event.Set(text)
	}
}

func (s *Screen) playPause() {
	if s.mediaOK {
		s.d.Media.PlayPause(s.media.bus)
	}
}

func (s *Screen) nextTrack() {
	if s.mediaOK {
		s.d.Media.Next(s.media.bus)
	}
}

func (s *Screen) setBattery(l lockview.BatteryLevel, ok bool) {
	if l == s.battery && ok == s.batteryOK {
		return
	}
	s.battery, s.batteryOK = l, ok
	for _, f := range s.faces {
		f.battery.Set(l, ok)
	}
}

func (s *Screen) setCaps(on bool) {
	s.caps = on
	for _, f := range s.faces {
		f.prompt.SetCapsLock(on)
	}
}

func (s *Screen) refreshClock() {
	now := s.d.Now()
	s.clockText, s.dateText = lockview.TimeTexts(s.cfg, now)
	for _, f := range s.faces {
		f.prompt.SetTime(s.clockText, s.dateText)
	}
	s.refreshEvent()
}

func (s *Screen) stopTimers() {
	s.clock.Stop()
	s.stopWatches()
	s.stopBlank()
	s.blanked = false
}

func (s *Screen) setInput(on bool) {
	s.inputOn = on
	for _, f := range s.faces {
		f.prompt.Entry.SetEnabled(on)
	}
}

func (s *Screen) setMessage(text string) {
	s.message = text
	for _, f := range s.faces {
		f.prompt.SetMessage(text)
	}
}

func (s *Screen) clearEntries() {
	for _, f := range s.faces {
		f.prompt.Entry.SetText("")
	}
}

// focusEntry puts keyboard focus back on every surface's prompt, the
// fingerprint prompt or the entry (each surface keeps its own focus; the
// compositor picks the surface).
func (s *Screen) focusEntry() {
	for _, f := range s.faces {
		s.d.Locker.Focus(f.prompt.FocusTarget())
	}
}

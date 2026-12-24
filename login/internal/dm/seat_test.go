package dm

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/drm"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdisplay"
	"github.com/stubbedev/lys/login/internal/auth"
)

type consoleCalls struct {
	released []int
	switched []string
	locked   []string
}

func recordingSeat(calls *consoleCalls) *seat {
	d := testSeat(log.New(io.Discard, "", 0))
	d.c.release = func(vt int) error { calls.released = append(calls.released, vt); return nil }
	d.c.switchTo = func(id string) error { calls.switched = append(calls.switched, id); return nil }
	d.c.lock = func(id string) error { calls.locked = append(calls.locked, id); return nil }
	return d
}

func standInWorker(t *testing.T, daemonEnd net.Conn) *worker {
	t.Helper()
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := self.Release(); err != nil {
			t.Errorf("release the stand-in worker: %v", err)
		}
	})
	return &worker{proc: self, ch: newChannel(daemonEnd)}
}

func pipedSession(t *testing.T, d *seat, user string, vt int, id string) *channel {
	t.Helper()
	daemonEnd, workerEnd := net.Pipe()
	t.Cleanup(func() { _ = daemonEnd.Close(); _ = workerEnd.Close() })
	uid := uint32(1000 + vt)
	s := &session{w: standInWorker(t, daemonEnd), cmd: []string{"session"}, uid: &uid, vt: vt, user: user, id: id}
	d.adopt(s)
	return newChannel(workerEnd)
}

func TestTheLastSessionEndingReturnsToTheOneBeforeIt(t *testing.T) {
	var calls consoleCalls
	d := recordingSeat(&calls)
	pipedSession(t, d, "alice", d.o.VT, "1")
	bob := pipedSession(t, d, "bob", d.o.VT+1, "2")
	go func() { _ = bob.send(event{Kind: evEnded}) }()
	d.handle(<-d.events)
	if got := d.running(); len(got) != 1 || got[0].user != "alice" {
		t.Fatalf("running %v, want alice alone", got)
	}
	if !slices.Equal(calls.released, []int{d.o.VT + 1}) {
		t.Errorf("released VTs %v, want bob's", calls.released)
	}
	if !slices.Equal(calls.switched, []string{"1"}) {
		t.Errorf("switched to %v, want alice's session, not a greeter", calls.switched)
	}
	if !d.owners.runs(1000+uint32(d.o.VT)) || d.owners.runs(1000+uint32(d.o.VT)+1) {
		t.Error("the owners do not follow the sessions")
	}
}

func TestPickingAUserWithASessionSwitchesWithoutAuthenticating(t *testing.T) {
	server, client := net.Pipe()
	t.Cleanup(func() { _ = server.Close(); _ = client.Close() })
	r := testRequests()
	r.existing = func(user string) bool { return user == "alice" }
	logins := make(chan *pendingLogin, 1)
	go func() {
		l, err := testOptions().serveGreeter(server, r, func(bool) {})
		if err != nil {
			t.Error(err)
		}
		logins <- l
	}()
	g := auth.NewGreetd(client, auth.Start{Session: func() auth.Session { return auth.Session{Cmd: []string{"niri"}} }})
	if err := g.Run("alice", func(p auth.Prompt) (string, bool) {
		t.Errorf("alice was asked %q though her session runs", p.Text)
		return "", false
	}); err != nil {
		t.Fatalf("login: %v", err)
	}
	l := <-logins
	if l.existing != "alice" || l.w != nil {
		t.Errorf("login %+v, want a switch to alice's session and no worker", l)
	}
}

func TestAutologinRunsOncePerBootWithoutAPassword(t *testing.T) {
	var calls consoleCalls
	d := recordingSeat(&calls)
	d.o.RuntimeDir = t.TempDir()
	d.o.Autologin = &Autologin{User: "alice", Session: auth.Session{Cmd: []string{"niri"}, Env: []string{logind.SessionTypeEnv + "=wayland"}}}
	if !d.autologin() {
		t.Fatal("the first autologin of the boot did not start")
	}
	running := d.running()
	if len(running) != 1 || running[0].user != "alice" || !slices.Equal(running[0].cmd, []string{"niri"}) {
		t.Fatalf("running %v, want alice's niri", running)
	}
	for len(d.running()) > 0 {
		d.handle(<-d.events)
	}
	if d.autologin() {
		t.Error("a second autologin in the same boot started; after a logout the greeter shows")
	}
}

type flippingCard struct {
	*fakeCard
	frames chan uint32
}

func (c flippingCard) Plane(id uint32) (drm.Plane, error) {
	return drm.Plane{ID: id, FB: <-c.frames}, nil
}

type splashSeat struct {
	*seat
	frames chan uint32
	quits  chan struct{}
	clock  steppedClock
}

func newSplashSeat(t *testing.T) splashSeat {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "card0"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := splashSeat{
		seat:   testSeat(log.New(io.Discard, "", 0)),
		frames: make(chan uint32, 1),
		quits:  make(chan struct{}, 2),
		clock:  steppedClock{deadline: make(chan time.Time, 1), polls: make(chan time.Time)},
	}
	card := flippingCard{fakeCard: &fakeCard{dropErr: unix.EINVAL, fbs: map[uint32]uint32{31: 40}}, frames: s.frames}
	s.c.cards = &heldCards{glob: filepath.Join(dir, "card[0-9]*"), cards: map[string]openCard{}, open: func(string) (openCard, error) { return card, nil }}
	s.c.clock = s.clock.clock()
	s.splash = &splashQuit{quit: func() error { s.quits <- struct{}{}; return nil }}
	return s
}

func (s splashSeat) quitSoFar() int {
	select {
	case <-s.quits:
		return 1
	default:
		return 0
	}
}

func TestAutologinQuitsTheSplashOnceTheSessionReplacesItsFrame(t *testing.T) {
	d := newSplashSeat(t)
	d.o.RuntimeDir = t.TempDir()
	d.o.Autologin = &Autologin{User: "alice", Session: auth.Session{Cmd: []string{"niri"}, Env: []string{logind.SessionTypeEnv + "=wayland"}}}
	d.frames <- 40
	if !d.autologin() {
		t.Fatal("the autologin did not start")
	}
	d.frames <- 40
	d.clock.polls <- time.Time{}
	if n := d.quitSoFar(); n != 0 {
		t.Fatal("the splash was quit while its frame still showed")
	}
	d.frames <- 41
	waittest.For(t, d.quits, "the splash quitting")
	d.splash.after("a greeter after the logout")
	if n := d.quitSoFar(); n != 0 {
		t.Error("the splash was quit again after the session took the screen")
	}
	for len(d.running()) > 0 {
		d.handle(<-d.events)
	}
}

func TestTheSplashIsQuitWhenNoCompositorReplacesItsFrame(t *testing.T) {
	d := newSplashSeat(t)
	d.frames <- 40
	d.quitSplashOnceReplaced()
	d.clock.deadline <- time.Time{}
	d.frames <- 40
	waittest.For(t, d.quits, "the splash quitting")
}

func TestWithoutASplashAutologinHoldsNoCard(t *testing.T) {
	d := newSplashSeat(t)
	d.splash = nil
	d.quitSplashOnceReplaced()
	if len(d.c.cards.cards) != 0 {
		t.Errorf("held %d cards with no splash to watch", len(d.c.cards.cards))
	}
}

type lines chan string

func (l lines) Write(p []byte) (int, error) {
	l <- string(p)
	return len(p), nil
}

func runGreeterSeat(t *testing.T, unseen <-chan time.Time) (*seat, lines) {
	t.Helper()
	warnings := make(lines, 8)
	d := testSeat(log.New(warnings, "", 0))
	ctx, stop := context.WithCancel(context.Background())
	d.ctx = ctx
	d.u = &upgrader{requests: make(chan *pendingUpgrade)}
	done := make(chan greetResult, 2)
	d.greeter = &greeterRun{vt: d.o.VT, done: done, unseen: unseen, cancel: func() {
		select {
		case done <- greetResult{err: context.Canceled}:
		default:
		}
	}}
	ran := make(chan struct{})
	go func() {
		d.run()
		close(ran)
	}()
	t.Cleanup(func() {
		stop()
		<-ran
	})
	return d, warnings
}

func TestAGreeterNeverOnScreenIsAWarning(t *testing.T) {
	expired := make(chan time.Time, 1)
	expired <- time.Now()
	_, warnings := runGreeterSeat(t, expired)
	got := waittest.For(t, warnings, "the warning of a greeter that never reached the screen")
	if want := fmt.Sprintf("dm: the greeter on VT 7 is not on screen %s after it started: its compositor presented none of its frames, so no login form shows\n", greeterShowWait); got != want {
		t.Errorf("warning %q, want %q", got, want)
	}
}

func TestAGreeterOnScreenIsNoWarning(t *testing.T) {
	me := me(t)
	unseen := make(chan time.Time, 1)
	d, warnings := runGreeterSeat(t, unseen)
	dir := serveAt(t, SplashSocket, greeterOnScreen(func(uid uint32) bool { return uid == me }, nil, d.greeterShown))
	if _, err := SplashSocket.Send(t.Context(), dir, Presented{}); err != nil {
		t.Fatalf("the greeter's first frame: %v", err)
	}
	unseen <- time.Now()
	if _, err := SplashSocket.Send(t.Context(), dir, Presented{}); err != nil {
		t.Fatalf("a later frame: %v", err)
	}
	select {
	case got := <-warnings:
		t.Errorf("a greeter on screen was reported: %q", got)
	case <-time.After(quietWindow):
	}
}

func TestAnEndedSessionHasItsStaleXDisplaysCleared(t *testing.T) {
	var calls consoleCalls
	d := recordingSeat(&calls)
	var cleared []uint32
	d.c.clearX = func(uid uint32) ([]xdisplay.Number, error) {
		cleared = append(cleared, uid)
		return []xdisplay.Number{0}, nil
	}
	alice := pipedSession(t, d, "alice", d.o.VT, "1")
	if len(cleared) != 0 {
		t.Fatalf("cleared %v while the session runs", cleared)
	}
	go func() { _ = alice.send(event{Kind: evEnded, Text: "signal: killed"}) }()
	d.handle(<-d.events)
	if want := []uint32{1000 + uint32(d.o.VT)}; !slices.Equal(cleared, want) {
		t.Errorf("cleared the X displays of %v, want alice's uid %v once her session ended", cleared, want)
	}
}

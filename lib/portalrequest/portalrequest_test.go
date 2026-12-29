package portalrequest

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

const method = "org.freedesktop.portal.Test.Ask"

const elsewhere = dbus.ObjectPath(Handles + "elsewhere")

// fakePortal serves Ask on the portal's name: it answers with code and
// results on the handle the spec gives, or, when handle is set, on that
// one, as a portal from before the spec named the handle, and when
// client is set only once client watches it; it leaves the bus instead
// when leave is set, and stays silent when silent is. With hold it
// names the handle only once that ends. Its connection closes only once
// every answer it started has finished.
type fakePortal struct {
	t             *testing.T
	conn          *dbus.Conn
	client        *dbus.Conn
	handle        dbus.ObjectPath
	code          uint32
	leave, silent bool
	hold          <-chan struct{}
	asked         chan []any
	mu            sync.Mutex
	answering     sync.WaitGroup // answers start and are waited for under mu
}

// heldRequest is a Request whose dialog stays up until it is closed.
type heldRequest struct{ closed chan struct{} }

func (r heldRequest) Close() *dbus.Error {
	close(r.closed)
	return nil
}

func startPortal(t *testing.T, p *fakePortal) *fakePortal {
	t.Helper()
	p.t, p.conn, p.asked = t, dbustest.SessionConn(t), make(chan []any, 1)
	t.Cleanup(p.answered)
	if err := p.conn.Export(p, Path, "org.freedesktop.portal.Test"); err != nil {
		t.Fatal(err)
	}
	if reply, err := p.conn.RequestName(Name, 0); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: %v %v", Name, reply, err)
	}
	return p
}

// answered waits for every answer started. An Ask starts its own on the bus's
// goroutine, which only the socket orders before the call's return.
func (p *fakePortal) answered() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.answering.Wait()
}

// stop gives up the portal's name before its connection closes, so the
// next fake owns it at once.
func (p *fakePortal) stop() {
	p.answered()
	if _, err := p.conn.ReleaseName(Name); err != nil {
		p.t.Error(err)
	}
	_ = p.conn.Close()
}

// watched reports whether the client came to watch the Response at
// handle within a few seconds.
func (p *fakePortal) watched(handle dbus.ObjectPath) bool {
	rule := watching(handle)
	for range 500 {
		var all map[string][]string
		if err := p.client.BusObject().Call("org.freedesktop.DBus.Debug.Stats.GetAllMatchRules", 0).Store(&all); err != nil {
			p.t.Error(err)
			return false
		}
		if slices.ContainsFunc(all[p.client.Names()[0]], func(r string) bool { return strings.Contains(r, rule) }) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func (p *fakePortal) Ask(sender dbus.Sender, what string, opts map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	token, _ := opts["handle_token"].Value().(string)
	handle := HandleOf(string(sender), token)
	if p.handle != "" {
		handle = p.handle
	}
	p.mu.Lock()
	p.answering.Go(func() {
		switch {
		case p.client != nil && !p.watched(handle):
			p.t.Errorf("the client never watched %s", handle)
		case p.silent:
		case p.leave:
			if _, err := p.conn.ReleaseName(Name); err != nil {
				p.t.Error(err)
			}
		default:
			if err := p.conn.Emit(handle, Interface+".Response", p.code, map[string]dbus.Variant{"answer": dbus.MakeVariant("yes")}); err != nil {
				p.t.Error(err)
			}
		}
	})
	p.mu.Unlock()
	p.asked <- []any{what, token}
	if p.hold != nil {
		<-p.hold
	}
	return handle, nil
}

func call(t *testing.T, ctx context.Context) (Response, dbus.ObjectPath, error) {
	t.Helper()
	return callOn(ctx, dbustest.SessionConn(t))
}

func callOn(ctx context.Context, conn *dbus.Conn) (Response, dbus.ObjectPath, error) {
	return Call(ctx, conn, method, "lys_test", map[string]dbus.Variant{}, "question")
}

func TestTheResponseOnTheRequestIsTheVerdict(t *testing.T) {
	dbustest.Session(t)
	for _, other := range []bool{false, true} {
		client, fake := dbustest.SessionConn(t), &fakePortal{}
		if other {
			fake.client, fake.handle = client, elsewhere
		}
		p := startPortal(t, fake)
		r, handle, err := callOn(t.Context(), client)
		if err != nil || r.Err() != nil || r.Results["answer"].Value() != "yes" {
			t.Fatalf("Call (handle elsewhere: %v) = %+v, %v; want the portal's answer", other, r, err)
		}
		if other != (handle == elsewhere) {
			t.Errorf("Call (handle elsewhere: %v) returned the handle %s", other, handle)
		}
		if got := <-p.asked; got[0] != "question" || got[1] != "lys_test" {
			t.Errorf("the portal was asked %q, want the question with the token", got)
		}
		p.stop()
	}
}

func TestAResponseCodeOtherThanSuccessIsAnError(t *testing.T) {
	dbustest.Session(t)
	for code, want := range map[uint32]string{1: ErrCancelled.Error(), 2: "the portal ended the request (response 2)"} {
		p := startPortal(t, &fakePortal{code: code})
		r, _, err := call(t, t.Context())
		if err != nil || r.Err() == nil || r.Err().Error() != want {
			t.Errorf("a response of %d = %v, %v; want %q", code, r.Err(), err, want)
		}
		if code == 1 && !errors.Is(r.Err(), ErrCancelled) {
			t.Errorf("a cancelled response = %v, want ErrCancelled", r.Err())
		}
		p.stop()
	}
}

func TestNoPortalIsUnavailable(t *testing.T) {
	dbustest.Session(t)
	_, _, err := call(t, t.Context())
	if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), method) {
		t.Errorf("Call with no portal = %v, want ErrUnavailable naming %s", err, method)
	}
}

func TestAPortalThatLeavesEndsTheWait(t *testing.T) {
	dbustest.Session(t)
	startPortal(t, &fakePortal{leave: true})
	if _, _, err := call(t, t.Context()); !errors.Is(err, ErrLeft) {
		t.Errorf("Call with a portal that leaves = %v, want ErrLeft", err)
	}
}

func TestTheWaitEndsWithItsContextAndWithTheConnection(t *testing.T) {
	dbustest.Session(t)
	held := startPortal(t, &fakePortal{silent: true})
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, _, err := call(t, ctx); !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrClosed) {
		t.Errorf("Call past its deadline = %v, want the deadline", err)
	}
	<-held.asked
	held.stop()

	conn := dbustest.SessionConn(t)
	p := startPortal(t, &fakePortal{silent: true})
	go func() {
		<-p.asked
		_ = conn.Close()
	}()
	if _, _, err := callOn(t.Context(), conn); !errors.Is(err, ErrClosed) {
		t.Errorf("Call over a connection that closes = %v, want ErrClosed", err)
	}
}

func TestACallThatIsGivenUpClosesItsRequest(t *testing.T) {
	dbustest.Session(t)
	p := startPortal(t, &fakePortal{silent: true})
	conn := dbustest.SessionConn(t)
	p.client, p.handle = conn, elsewhere
	held := heldRequest{closed: make(chan struct{})}
	if err := p.conn.Export(held, elsewhere, Interface); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-p.asked
		p.answering.Wait()
		cancel()
	}()
	if _, _, err := callOn(ctx, conn); !errors.Is(err, context.Canceled) {
		t.Errorf("a call given up while it waits for the response = %v, want its context's end", err)
	}
	waittest.For(t, held.closed, "the portal to be told to close the request")
}

// watching is what a match rule for the Response at handle holds.
func watching(handle dbus.ObjectPath) string { return "path='" + string(handle) + "'" }

// The context may end while the call sets up its watch of the request
// the portal named, past the call itself.
func TestACallThatIsGivenUpWhileItWatchesTheNamedRequestClosesIt(t *testing.T) {
	dbustest.Session(t)
	p := startPortal(t, &fakePortal{silent: true, handle: elsewhere})
	held := heldRequest{closed: make(chan struct{})}
	if err := p.conn.Export(held, elsewhere, Interface); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	conn, err := dbus.ConnectSessionBus(dbus.WithOutgoingInterceptor(func(msg *dbus.Message) {
		if msg.Headers[dbus.FieldMember].Value() != "AddMatch" {
			return
		}
		if rule, _ := msg.Body[0].(string); strings.Contains(rule, watching(elsewhere)) {
			cancel()
		}
	}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, _, err := callOn(ctx, conn); !errors.Is(err, context.Canceled) {
		t.Errorf("a call given up while it watches the request the portal named = %v, want its context's end", err)
	}
	waittest.For(t, held.closed, "the portal to be told to close the request")
}

// The portal may show its dialog before its answer names the request.
func TestACallThatIsGivenUpBeforeItsRequestIsNamedClosesIt(t *testing.T) {
	dbustest.Session(t)
	held := heldRequest{closed: make(chan struct{})}
	p := startPortal(t, &fakePortal{silent: true, hold: held.closed})
	conn := dbustest.SessionConn(t)
	if err := p.conn.Export(held, HandlePath(conn, "lys_test"), Interface); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-p.asked
		cancel()
	}()
	if _, _, err := callOn(ctx, conn); !errors.Is(err, context.Canceled) {
		t.Errorf("a call given up before the portal named its request = %v, want its context's end", err)
	}
	waittest.For(t, held.closed, "the portal to be told to close the request")
}

func TestAnAnsweredCallLeavesItsRequestToTheCaller(t *testing.T) {
	dbustest.Session(t)
	p := startPortal(t, &fakePortal{})
	conn := dbustest.SessionConn(t)
	held := heldRequest{closed: make(chan struct{})}
	if err := p.conn.Export(held, HandlePath(conn, "lys_test"), Interface); err != nil {
		t.Fatal(err)
	}
	if _, _, err := callOn(t.Context(), conn); err != nil {
		t.Fatal(err)
	}
	if err := dbustest.RoundTrip(conn); err != nil {
		t.Fatal(err)
	}
	if err := conn.Object(Name, HandlePath(conn, "lys_test")).CallWithContext(t.Context(), Interface+".Close", 0).Err; err != nil {
		t.Errorf("close the handle an answered call returned: %v", err)
	}
	waittest.For(t, held.closed, "the caller's own close")
}

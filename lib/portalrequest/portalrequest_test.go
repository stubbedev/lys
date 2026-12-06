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
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

const method = "org.freedesktop.portal.Test.Ask"

const elsewhere = dbus.ObjectPath("/org/freedesktop/portal/desktop/request/elsewhere")

// fakePortal serves Ask on the portal's name: it answers with code and
// results on the handle the spec gives, or, when client is set, on
// another once client watches it, as a portal from before the spec
// named the handle; it leaves the bus instead when leave is set, and
// stays silent when silent is. Its connection closes only once every
// answer it started has finished.
type fakePortal struct {
	t             *testing.T
	conn          *dbus.Conn
	client        *dbus.Conn
	code          uint32
	leave, silent bool
	asked         chan []any
	answering     sync.WaitGroup
}

func startPortal(t *testing.T, p *fakePortal) *fakePortal {
	t.Helper()
	p.t, p.conn, p.asked = t, dbustest.SessionConn(t), make(chan []any, 1)
	t.Cleanup(p.answering.Wait)
	if err := p.conn.Export(p, Path, "org.freedesktop.portal.Test"); err != nil {
		t.Fatal(err)
	}
	if reply, err := p.conn.RequestName(Name, 0); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: %v %v", Name, reply, err)
	}
	return p
}

// stop gives up the portal's name before its connection closes, so the
// next fake owns it at once.
func (p *fakePortal) stop() {
	p.answering.Wait()
	if _, err := p.conn.ReleaseName(Name); err != nil {
		p.t.Error(err)
	}
	_ = p.conn.Close()
}

// watched reports whether the client came to watch the Response at
// handle within a few seconds.
func (p *fakePortal) watched(handle dbus.ObjectPath) bool {
	rule := "path='" + string(handle) + "'"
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
	handle := dbus.ObjectPath(handlePrefix + strings.NewReplacer(":", "", ".", "_").Replace(string(sender)) + "/" + token)
	if p.client != nil {
		handle = elsewhere
	}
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
	p.asked <- []any{what, token}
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
			fake.client = client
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

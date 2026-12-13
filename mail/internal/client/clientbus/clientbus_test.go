package clientbus

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/mail/mailapi"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type host struct {
	mu       sync.Mutex
	known    map[int64]mailapi.Envelope
	err      error
	shown    []string
	gone     []string
	composed []string
}

func (h *host) Gone(token string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gone = append(h.gone, token)
}

func (h *host) Compose(to []mailapi.Address, token string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.composed = append(h.composed, fmt.Sprintf("%v %s", to, token))
}

func (h *host) Envelope(_ context.Context, id int64) (mailapi.Envelope, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.err != nil {
		return mailapi.Envelope{}, h.err
	}
	env, ok := h.known[id]
	if !ok {
		return mailapi.Envelope{}, fmt.Errorf("envelope %d: %w", id, dbus.Error{Name: mailapi.ErrNoSuchMessage, Body: []any{"no message"}})
	}
	return env, nil
}

func (h *host) Show(env mailapi.Envelope, token string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.shown = append(h.shown, fmt.Sprintf("%d %s %s", env.ID, env.Folder, token))
}

func errorName(err error) string {
	if de, ok := errors.AsType[dbus.Error](err); ok {
		return de.Name
	}
	return fmt.Sprintf("not a D-Bus error: %v", err)
}

func TestOpenShowsAMessageThatIsThereAndShowsAndSaysWhenItIsGone(t *testing.T) {
	bus := dbustest.Start(t)
	h := &host{known: map[int64]mailapi.Envelope{7: {ID: 7, Account: "work", Folder: "Lists"}}}
	release, err := Serve(bus.Conn(t), h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	app := mailapi.NewApp(bus.Conn(t))
	ctx := context.Background()
	if err := app.Open(ctx, 7, "token-1"); err != nil {
		t.Fatal(err)
	}
	if err := app.Open(ctx, 8, "token-2"); errorName(err) != mailapi.ErrNoSuchMessage || !strings.Contains(err.Error(), "message 8") {
		t.Fatalf("opening a message that is gone: %v", err)
	}
	h.mu.Lock()
	h.err = errors.New("lys-mail is not running")
	h.mu.Unlock()
	if err := app.Open(ctx, 7, ""); errorName(err) != dbusx.ErrFailed || !strings.Contains(err.Error(), "lys-mail is not running") {
		t.Fatalf("opening without the service: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.shown) != 1 || h.shown[0] != "7 Lists token-1" {
		t.Fatalf("shown %v, want message 7 alone, raised with its token", h.shown)
	}
	if len(h.gone) != 1 || h.gone[0] != "token-2" {
		t.Fatalf("gone shown %q, want message 8 alone, raised with its token", h.gone)
	}
}

func TestTheNameIsServedOnce(t *testing.T) {
	bus := dbustest.Start(t)
	release, err := Serve(bus.Conn(t), &host{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	if _, err := Serve(bus.Conn(t), &host{}); !errors.Is(err, dbusx.ErrNameTaken) {
		t.Fatalf("a second client took the name: %v", err)
	}
}

func TestComposeOpensAMessageToItsAddressesAndRefusesWhatIsNone(t *testing.T) {
	bus := dbustest.Start(t)
	h := &host{}
	release, err := Serve(bus.Conn(t), h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	app := mailapi.NewApp(bus.Conn(t))
	ctx := context.Background()
	if err := app.Compose(ctx, []string{"Ada <ada@example.org>", "grace@navy.example"}, "tok"); err != nil {
		t.Fatal(err)
	}
	if err := app.Compose(ctx, nil, ""); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]string{{"ada"}, {"a@x, b@y"}, {"a@x\nBcc: b@y"}} {
		if err := app.Compose(ctx, bad, ""); errorName(err) != dbusx.ErrInvalidArgs {
			t.Errorf("compose to %q: %v", bad, err)
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if want := []string{"[{Ada ada@example.org} { grace@navy.example}] tok", "[] "}; fmt.Sprint(h.composed) != fmt.Sprint(want) {
		t.Fatalf("composed %q, want %q", h.composed, want)
	}
}

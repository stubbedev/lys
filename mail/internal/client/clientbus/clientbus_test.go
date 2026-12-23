package clientbus

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
	answered []string
	refuse   error
}

func (h *host) Gone(token string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gone = append(h.gone, token)
}

func (h *host) Compose(c Composition, token string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.refuse != nil {
		return h.refuse
	}
	files := make([]string, len(c.Files))
	for i, f := range c.Files {
		data, err := io.ReadAll(f.Data)
		if err != nil {
			return err
		}
		files[i] = fmt.Sprintf("%s(%s)=%s", f.Name, f.Type, data)
	}
	entry := fmt.Sprintf("%v %s", c.To, token)
	if c.Body != "" {
		entry += " body=" + c.Body
	}
	if len(files) > 0 {
		entry += fmt.Sprintf(" %v", files)
	}
	h.composed = append(h.composed, entry)
	return nil
}

func (h *host) Answer(how mailapi.Answer, env mailapi.Envelope, token string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.answered = append(h.answered, fmt.Sprintf("%s %d %s", how.Method(), env.ID, token))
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
	if err := app.Open(ctx, 7, ""); errorName(err) != dbusx.NameFailed || !strings.Contains(err.Error(), "lys-mail is not running") {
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
	if err := app.Compose(ctx, []string{"Ada <ada@example.org>", "grace@navy.example"}, nil, "tok"); err != nil {
		t.Fatal(err)
	}
	if err := app.Compose(ctx, nil, nil, ""); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]string{{"ada"}, {"a@x, b@y"}, {"a@x\nBcc: b@y"}} {
		if err := app.Compose(ctx, bad, nil, ""); errorName(err) != dbusx.NameInvalidArgs {
			t.Errorf("compose to %q: %v", bad, err)
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if want := []string{"[{Ada ada@example.org} { grace@navy.example}] tok", "[] "}; fmt.Sprint(h.composed) != fmt.Sprint(want) {
		t.Fatalf("composed %q, want %q", h.composed, want)
	}
}

func TestComposeWithBodyCarriesTheBodyAndOldComposeLeavesItEmpty(t *testing.T) {
	bus := dbustest.Start(t)
	h := &host{}
	release, err := Serve(bus.Conn(t), h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	app := mailapi.NewApp(bus.Conn(t))
	ctx := context.Background()
	if err := app.ComposeWithBody(ctx, []string{"ada@example.org"}, "hello\nthere", nil, "tok"); err != nil {
		t.Fatal(err)
	}
	if err := app.Compose(ctx, []string{"ada@example.org"}, nil, "tok"); err != nil {
		t.Fatal(err)
	}
	if err := app.ComposeWithBody(ctx, []string{"ada"}, "hello", nil, ""); errorName(err) != dbusx.NameInvalidArgs {
		t.Errorf("body to no address: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	want := []string{"[{ ada@example.org}] tok body=hello\nthere", "[{ ada@example.org}] tok"}
	if fmt.Sprint(h.composed) != fmt.Sprint(want) {
		t.Fatalf("composed %q, want %q", h.composed, want)
	}
}

func TestEachAnswerStartsInTheClientFromAMessageThatIsThereAndSaysWhenItIsGone(t *testing.T) {
	bus := dbustest.Start(t)
	h := &host{known: map[int64]mailapi.Envelope{7: {ID: 7}}}
	release, err := Serve(bus.Conn(t), h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	app := mailapi.NewApp(bus.Conn(t))
	ctx := context.Background()
	want := make([]string, 0, len(mailapi.Answers))
	for _, how := range mailapi.Answers {
		if err := app.Answer(ctx, how, 7, "tok-"+how.Method()); err != nil {
			t.Fatalf("%s: %v", how.Method(), err)
		}
		want = append(want, fmt.Sprintf("%s 7 tok-%s", how.Method(), how.Method()))
		if err := app.Answer(ctx, how, 8, "gone"); errorName(err) != mailapi.ErrNoSuchMessage || !strings.Contains(err.Error(), "message 8") {
			t.Fatalf("%s a message that is gone: %v", how.Method(), err)
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if fmt.Sprint(h.answered) != fmt.Sprint(want) {
		t.Fatalf("answered %q, want %q", h.answered, want)
	}
	if len(h.gone) != len(mailapi.Answers) {
		t.Fatalf("gone shown %d times, want once per answer", len(h.gone))
	}
}

func attachment(t *testing.T, name, data string) mailapi.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return mailapi.File{Name: name, Type: "text/plain", Data: dbus.UnixFD(f.Fd())}
}

func TestComposeTakesTheFilesItIsHandedAsDescriptorsAndRefusesWhatItCannotTake(t *testing.T) {
	bus := dbustest.Start(t)
	h := &host{}
	release, err := Serve(bus.Conn(t), h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	app := mailapi.NewApp(bus.Conn(t))
	ctx := context.Background()
	files := []mailapi.File{attachment(t, "a.txt", "alpha"), attachment(t, "b.txt", "beta")}
	if err := app.Compose(ctx, []string{"ada@example.org"}, files, "tok"); err != nil {
		t.Fatal(err)
	}
	if err := app.Compose(ctx, []string{"ada"}, files, ""); errorName(err) != dbusx.NameInvalidArgs {
		t.Fatalf("files to no address: %v", err)
	}
	h.mu.Lock()
	h.refuse = errors.New("no room on the shelf")
	h.mu.Unlock()
	if err := app.Compose(ctx, nil, files[:1], ""); errorName(err) != dbusx.NameFailed || !strings.Contains(err.Error(), "no room on the shelf") {
		t.Fatalf("a host that cannot take the files: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if want := []string{"[{ ada@example.org}] tok [a.txt(text/plain)=alpha b.txt(text/plain)=beta]"}; fmt.Sprint(h.composed) != fmt.Sprint(want) {
		t.Fatalf("composed %q, want %q", h.composed, want)
	}
}

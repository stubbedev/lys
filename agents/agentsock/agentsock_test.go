package agentsock

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/usersock"
)

// service answers the few requests a test makes; any other panics.
type service struct {
	agentsapi.Service
	prompt func(context.Context, agentsapi.Prompt) (agentsapi.Accepted, error)
	clear  func(context.Context, agentsapi.SessionID) ([]agentsapi.Waiting, error)
	follow func(context.Context, agentsapi.Follow, func(agentsapi.Event) error) error
	attend func(context.Context, agentsapi.SessionID) (agentsapi.None, error)
}

func (s service) Attend(ctx context.Context, id agentsapi.SessionID) (agentsapi.None, error) {
	return s.attend(ctx, id)
}

func (s service) Prompt(ctx context.Context, p agentsapi.Prompt) (agentsapi.Accepted, error) {
	return s.prompt(ctx, p)
}

func (s service) ClearQueue(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error) {
	return s.clear(ctx, id)
}

func (s service) Follow(ctx context.Context, f agentsapi.Follow, deliver func(agentsapi.Event) error) error {
	return s.follow(ctx, f, deliver)
}

func serve(t *testing.T, s agentsapi.Service) (path string) {
	t.Helper()
	path = filepath.Join(sockdir.Dir(t), "agents", "sock")
	ln, err := usersock.Listen(path, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		NewServer(s, t.Logf).Serve(ctx, ln)
		close(done)
	}()
	t.Cleanup(func() { stop(); <-done })
	return path
}

func TestAnswersAndErrorsCrossTheSocket(t *testing.T) {
	picture := agentsapi.File{Name: "a.png", MIME: mediatype.PNG, Data: []byte(strings.Repeat("\x00\xff", 1<<20))}
	c := NewClient(serve(t, service{prompt: func(_ context.Context, p agentsapi.Prompt) (agentsapi.Accepted, error) {
		switch p.Session {
		case "known":
			if !reflect.DeepEqual(p.Files, []agentsapi.File{picture}) {
				return agentsapi.Accepted{}, errors.New("the picture is not the one sent")
			}
			return agentsapi.Accepted{Run: "r", Queued: true}, nil
		case "broken":
			panic("a fault")
		case "plain":
			return agentsapi.Accepted{}, errors.New("disk full")
		default:
			return agentsapi.Accepted{}, fmt.Errorf("prompt: %w", agentsapi.Errorf(agentsapi.CodeNotFound, "no session %q", p.Session))
		}
	}}))
	got, err := c.Prompt(t.Context(), agentsapi.Prompt{Session: "known", Files: []agentsapi.File{picture}})
	if err != nil || got != (agentsapi.Accepted{Run: "r", Queued: true}) {
		t.Errorf("answered %+v, %v", got, err)
	}
	for session, want := range map[agentsapi.SessionID]struct {
		code agentsapi.Code
		text string
	}{
		"other":  {agentsapi.CodeNotFound, `prompt: no session "other"`},
		"plain":  {agentsapi.CodeInternal, "disk full"},
		"broken": {agentsapi.CodeInternal, "fault of the service"},
	} {
		_, err := c.Prompt(t.Context(), agentsapi.Prompt{Session: session})
		if e, ok := errors.AsType[*agentsapi.Error](err); !ok || e.Code != want.code || !strings.Contains(e.Message, want.text) {
			t.Errorf("%s: %v", session, err)
		}
	}
}

func TestAllThatMayWaitCrossesTheSocketAtOnce(t *testing.T) {
	full := agentsapi.Waiting{Files: []agentsapi.File{{Name: "a.txt", MIME: mediatype.Text, Data: make([]byte, agentsapi.MaxWaiting/4*3-3<<10)}}}
	size, err := full.Size()
	if err != nil {
		t.Fatal(err)
	}
	full.Text = strings.Repeat("a", agentsapi.MaxWaiting-size)
	c := NewClient(serve(t, service{clear: func(context.Context, agentsapi.SessionID) ([]agentsapi.Waiting, error) {
		return []agentsapi.Waiting{full}, nil
	}}))
	got, err := c.ClearQueue(t.Context(), "s")
	if err != nil || !reflect.DeepEqual(got, []agentsapi.Waiting{full}) {
		t.Errorf("%d come back, %v", len(got), err)
	}
}

func TestEventsStreamUntilEitherEndIsDone(t *testing.T) {
	left := make(chan struct{})
	c := NewClient(serve(t, service{follow: func(ctx context.Context, f agentsapi.Follow, deliver func(agentsapi.Event) error) error {
		if f.Topic == "short" {
			return agentsapi.ErrSnapshotNeeded
		}
		defer close(left)
		for seq := f.After.Seq + 1; ; seq++ {
			if err := deliver(agentsapi.Event{Cursor: agentsapi.Cursor{Seq: seq}, What: agentsapi.SessionDeleted{}}); err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
	}}))
	enough := errors.New("enough")
	var seen []uint64
	err := c.Follow(t.Context(), agentsapi.Follow{After: agentsapi.Cursor{Seq: 3}}, func(e agentsapi.Event) error {
		seen = append(seen, e.Cursor.Seq)
		if len(seen) == 3 {
			return enough
		}
		return nil
	})
	if !errors.Is(err, enough) || !reflect.DeepEqual(seen, []uint64{4, 5, 6}) {
		t.Errorf("saw %v, %v", seen, err)
	}
	<-left
	if err := c.Follow(t.Context(), agentsapi.Follow{Topic: "short"}, noEvents); !errors.Is(err, agentsapi.ErrSnapshotNeeded) {
		t.Errorf("a lost cursor gave %v", err)
	}
}

func TestARequestTheClientTookBackIsCancelled(t *testing.T) {
	began, ended := make(chan struct{}), make(chan struct{})
	c := NewClient(serve(t, service{prompt: func(ctx context.Context, _ agentsapi.Prompt) (agentsapi.Accepted, error) {
		close(began)
		<-ctx.Done()
		close(ended)
		return agentsapi.Accepted{}, ctx.Err()
	}}))
	ctx, stop := context.WithCancel(t.Context())
	go func() { <-began; stop() }()
	if _, err := c.Prompt(ctx, agentsapi.Prompt{}); !errors.Is(err, context.Canceled) {
		t.Errorf("a request taken back gave %v", err)
	}
	<-ended
}

func TestAServiceThatDoesNotRunIsToldApart(t *testing.T) {
	path := filepath.Join(sockdir.Dir(t), "sock")
	if _, err := NewClient(path).Models(t.Context(), agentsapi.None{}); !errors.Is(err, ErrNotRunning) {
		t.Errorf("no socket: %v", err)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	ln.SetUnlinkOnClose(false)
	_ = ln.Close()
	if _, err := NewClient(path).Models(t.Context(), agentsapi.None{}); !errors.Is(err, ErrNotRunning) {
		t.Errorf("a stale socket: %v", err)
	}
}

// of is a request of a client that speaks protocol.
func of(protocol int, rest string) string { return fmt.Sprintf(`{"protocol":%d,%s}`, protocol, rest) }

func TestWhatIsNoRequestIsRefused(t *testing.T) {
	path := serve(t, service{})
	for line, code := range map[string]agentsapi.Code{
		of(Protocol+1, `"method":"models","params":{}`): agentsapi.CodeVersion,
		of(Protocol, `"method":"fly","params":{}`):      agentsapi.CodeInvalid,
		of(Protocol, `"method":"prompt","params":7`):    agentsapi.CodeInvalid,
		of(Protocol, `"method":"prompt"`):               agentsapi.CodeInvalid,
		of(Protocol, `"method":"follow","params":[]`):   agentsapi.CodeInvalid,
		`hello`: agentsapi.CodeInvalid,
	} {
		conn, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Write([]byte(line + "\n")); err != nil {
			t.Fatal(err)
		}
		var res response
		if err := readLine(newLines(conn), &res); err != nil || res.Error == nil || res.Error.Code != code {
			t.Errorf("%s: answered %+v (%v), want %s", line, res, err, code)
		}
		_ = conn.Close()
	}
}

func TestEveryMethodOfTheServiceIsServedAndAsked(t *testing.T) {
	served := map[string]bool{}
	for _, m := range methods() {
		served[strings.ReplaceAll(m.method(), "-", "")] = true
	}
	contract := reflect.TypeFor[agentsapi.Service]()
	for m := range contract.Methods() {
		name := strings.ToLower(m.Name)
		if name != followMethod && !served[name] {
			t.Errorf("%s is not served", m.Name)
		}
		delete(served, name)
	}
	if len(served) > 0 {
		t.Errorf("served beyond the contract: %v", served)
	}
}

func FuzzRequest(f *testing.F) {
	f.Add(of(Protocol, `"method":"follow","params":{"topic":"s","after":{"life":"l","seq":3}}`))
	f.Add(of(Protocol, `"method":"prompt","params":{"files":[{"data":"AAA="}]}`))
	f.Add("{}\n{}")
	known := service{
		prompt: func(context.Context, agentsapi.Prompt) (agentsapi.Accepted, error) { return agentsapi.Accepted{}, nil },
		follow: func(context.Context, agentsapi.Follow, func(agentsapi.Event) error) error { return nil },
	}
	f.Fuzz(func(t *testing.T, line string) {
		client, end := net.Pipe()
		done := make(chan error, 1)
		go func() {
			defer end.Close()
			done <- NewServer(known, func(string, ...any) {}).handle(context.Background(), end)
		}()
		go func() { _, _ = client.Write([]byte(line + "\n")) }()
		answer := bufio.NewScanner(client)
		if !strings.Contains(line, "\n") && line != "" && answer.Scan() {
			var res response
			if err := json.Unmarshal(answer.Bytes(), &res); err != nil {
				t.Errorf("%q was answered %q: %v", line, answer.Text(), err)
			}
		}
		_ = client.Close()
		<-done
	})
}

func TestASessionIsAttendedUntilTheClientGoes(t *testing.T) {
	began, ended := make(chan agentsapi.SessionID, 1), make(chan struct{})
	c := NewClient(serve(t, service{attend: func(ctx context.Context, id agentsapi.SessionID) (agentsapi.None, error) {
		began <- id
		<-ctx.Done()
		close(ended)
		return agentsapi.None{}, ctx.Err()
	}}))
	ctx, stop := context.WithCancel(t.Context())
	left := make(chan error, 1)
	go func() {
		_, err := c.Attend(ctx, "one")
		left <- err
	}()
	if id := <-began; id != "one" {
		t.Errorf("%q is attended", id)
	}
	stop()
	<-ended
	if err := <-left; !errors.Is(err, context.Canceled) {
		t.Errorf("the client left with %v", err)
	}
}

// leaving is the connection of a client that has asked for something and left,
// which only a write to it finds out.
type leaving struct {
	net.Conn
	asked io.Reader
	stays chan struct{}
	fails error
}

func (l leaving) SetReadDeadline(time.Time) error { return nil }

func (l leaving) SetWriteDeadline(time.Time) error { return nil }

func (l leaving) Read(p []byte) (int, error) {
	if n, err := l.asked.Read(p); err == nil {
		return n, nil
	}
	<-l.stays
	return 0, io.EOF
}

func (l leaving) Write([]byte) (int, error) { return 0, l.fails }

func TestAClientThatLeavesIsNoFailure(t *testing.T) {
	broken := errors.New("broken")
	for name, c := range map[string]struct{ fails, want error }{
		"it left":          {syscall.EPIPE, nil},
		"it left unread":   {syscall.ECONNRESET, nil},
		"the socket fails": {broken, broken},
	} {
		t.Run(name, func(t *testing.T) {
			stays := make(chan struct{})
			defer close(stays)
			asked := strings.NewReader(of(Protocol, `"method":"follow","params":{}`) + "\n")
			s := NewServer(service{follow: func(_ context.Context, _ agentsapi.Follow, deliver func(agentsapi.Event) error) error {
				return deliver(agentsapi.Event{What: agentsapi.SessionDeleted{}})
			}}, t.Errorf)
			if err := s.handle(t.Context(), leaving{asked: asked, stays: stays, fails: c.fails}); !errors.Is(err, c.want) {
				t.Errorf("it ends with %v, want %v", err, c.want)
			}
		})
	}
}

func TestAPeerHasTimeForAsLongAsItTakesSome(t *testing.T) {
	line := strings.Repeat("a", 5*writeSize)
	for name, c := range map[string]struct {
		pause time.Duration
		want  error
	}{
		"it is slow":  {stallTimeout * 9 / 10, nil},
		"it is stuck": {stallTimeout * 11 / 10, os.ErrDeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ours, theirs := net.Pipe()
				defer theirs.Close()
				var reads sync.WaitGroup
				reads.Go(func() {
					for part := make([]byte, writeSize); ; {
						time.Sleep(c.pause)
						if _, err := io.ReadFull(theirs, part); err != nil {
							return
						}
					}
				})
				if err := writeLine(ours, line); !errors.Is(err, c.want) {
					t.Errorf("the write ends with %v, want %v", err, c.want)
				}
				_ = ours.Close()
				reads.Wait()
			})
		})
	}
}

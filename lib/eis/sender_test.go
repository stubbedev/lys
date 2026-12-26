package eis

import (
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/waittest"
)

func pair(t *testing.T, h Handler) (*Sender, *os.File) {
	t.Helper()
	sender, client, err := Pair(h, testSeat, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = errors.Join(sender.Close(), client.Close()) })
	return sender, client
}

// The ids the server gives its objects, in the order it makes them for a
// client that binds a keyboard.
const (
	connectionID = serverIDBase + iota
	seatID
	_
	keyboardID
)

func request(t *testing.T, client *os.File, messages ...*writer) {
	t.Helper()
	for _, m := range messages {
		if _, err := client.Write(m.bytes()); err != nil {
			t.Fatal(err)
		}
	}
}

func handshake(t *testing.T, client *os.File) {
	t.Helper()
	request(t, client, newMessage(0, 2).u32(uint32(contextSender)))
	for _, iface := range []string{ifConnection, ifCallback, ifPingpong, ifSeat, ifDevice, ifKeyboard} {
		request(t, client, newMessage(0, 4).str(iface).u32(1))
	}
	request(t, client, newMessage(0, 1))
}

func stuckSending() bool {
	stacks := make([]byte, 1<<20)
	for goroutine := range strings.SplitSeq(string(stacks[:runtime.Stack(stacks, true)]), "\n\n") {
		if strings.Contains(goroutine, "[IO wait") && strings.Contains(goroutine, "eis.(*server).send(") {
			return true
		}
	}
	return false
}

// hang sends requests whose answers client never reads until the server
// waits for room to answer.
func hang(t *testing.T, client *os.File) {
	t.Helper()
	fd := int(client.Fd())
	if err := syscall.SetNonblock(fd, true); err != nil {
		t.Fatal(err)
	}
	sync := newMessage(connectionID, 0).u64(1).u32(1).bytes()
	rest := sync
	waittest.Until(t, func() bool {
		for {
			n, err := syscall.Write(fd, rest)
			if errors.Is(err, syscall.EAGAIN) {
				return stuckSending()
			}
			if err != nil {
				t.Fatal(err)
			}
			if rest = rest[n:]; len(rest) == 0 {
				rest = sync
			}
		}
	}, "the server to hang on the client")
	if err := syscall.SetNonblock(fd, false); err != nil {
		t.Fatal(err)
	}
}

func readToTheEnd(t *testing.T, client *os.File) {
	t.Helper()
	ended := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, client)
		ended <- err
	}()
	if err := waittest.For(t, ended, "the client's connection to end"); err != nil && !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("reading until the connection ends: %v", err)
	}
}

// Closing the Sender ends the client's connection and the goroutine that
// served it, whatever it waits for, and is no one cut off.
func TestClosingTheSenderEndsTheConnection(t *testing.T) {
	for name, prepare := range map[string]func(*testing.T, *os.File){
		"an idle client": handshake,
		"a client that never reads": func(t *testing.T, client *os.File) {
			handshake(t, client)
			hang(t, client)
		},
	} {
		t.Run(name, func(t *testing.T) {
			log := libraryLog(t)
			sender, client := pair(t, &recorder{})
			prepare(t, client)
			select {
			case <-sender.Done():
				t.Fatal("the connection ended before the Sender was closed")
			default:
			}
			if err := sender.Close(); err != nil {
				t.Fatal(err)
			}
			waittest.For(t, sender.Done(), "the serving goroutine to end")
			readToTheEnd(t, client)
			if _, err := client.Write([]byte{0}); !errors.Is(err, syscall.EPIPE) {
				t.Errorf("a write after the end = %v, want EPIPE", err)
			}
			if err := sender.Close(); err != nil {
				t.Errorf("closing it again = %v", err)
			}
			if got := log.String(); got != "" {
				t.Errorf("logged %q", got)
			}
		})
	}
}

func TestAClientThatLeavesEndsItsSender(t *testing.T) {
	sender, client := pair(t, &recorder{})
	handshake(t, client)
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, sender.Done(), "the serving goroutine to end")
	if err := sender.Close(); err != nil {
		t.Errorf("closing the Sender of a client that left = %v", err)
	}
}

// Close does not wait for the Handler that calls it.
type closingHandler struct {
	recorder
	sender chan *Sender
	closed chan error
}

func (h *closingHandler) Key(uint32, bool) { h.closed <- (<-h.sender).Close() }

func TestAHandlerMayCloseItsSender(t *testing.T) {
	h := &closingHandler{sender: make(chan *Sender, 1), closed: make(chan error, 1)}
	sender, client := pair(t, h)
	h.sender <- sender
	handshake(t, client)
	request(t, client, newMessage(seatID, 1).u64(capKeyboard), newMessage(keyboardID, 1).u32(evdev.KeyA).u32(1))
	if err := waittest.For(t, h.closed, "the Handler to close its Sender"); err != nil {
		t.Error(err)
	}
	waittest.For(t, sender.Done(), "the serving goroutine to end")
}

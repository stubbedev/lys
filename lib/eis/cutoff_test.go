package eis

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/logutil"
)

func libraryLog(t *testing.T) *logtest.Log {
	t.Helper()
	log := new(logtest.Log)
	logutil.Set(slog.New(slog.NewTextHandler(log, nil)))
	t.Cleanup(func() { logutil.Set(nil) })
	return log
}

// A client that breaks the protocol is cut off with a warning that says what
// it sent, by the server of a sender and that of a receiver alike.
func TestAClientThatBreaksTheProtocolIsWarnedOf(t *testing.T) {
	for name, connect := range map[string]func() (*os.File, error){
		"sender": func() (*os.File, error) {
			_, client, err := Pair(&recorder{}, testSeat, nil)
			return client, err
		},
		"receiver": func() (*os.File, error) {
			_, client, err := NewReceiver(testSeat, testKeymap)
			return client, err
		},
	} {
		t.Run(name, func(t *testing.T) {
			log := libraryLog(t)
			client, err := connect()
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			must(t, syscall.SetsockoptTimeval(int(client.Fd()), syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &syscall.Timeval{Sec: 10}))
			if _, err := client.Write(make([]byte, headerSize)); err != nil {
				t.Fatal(err)
			}
			if _, err := io.Copy(io.Discard, client); err != nil {
				t.Fatalf("reading until the client is cut off: %v", err)
			}
			if got := log.String(); !strings.Contains(got, "message length 0 below the header") || !strings.Contains(got, "seat="+testSeat) {
				t.Errorf("logged %q, want the seat and what the client sent", got)
			}
		})
	}
}

// A connection either end closed is no one cut off.
func TestAnEndedConnectionIsNotWarnedOf(t *testing.T) {
	log := libraryLog(t)
	for _, err := range []error{nil, net.ErrClosed, os.NewSyscallError("recvmsg", syscall.ECONNRESET), fmt.Errorf("write: %w", syscall.EPIPE)} {
		warnCutOff(testSeat, err)
		if got := log.String(); got != "" {
			t.Errorf("%v is logged: %q", err, got)
		}
		log.Reset()
	}
	warnCutOff(testSeat, errors.New("refused"))
	if log.String() == "" {
		t.Error("a refusal is not logged")
	}
}

// Package dmsockettest is lys-login's display manager for the tests of the
// programs that ask it something: it answers what the test says.
package dmsockettest

import (
	"encoding/json"
	"net"
	"testing"

	"github.com/stubbedev/lys/login/dmsocket"
)

// Requests is what a socket was asked, in order.
type Requests[T any] chan T

// Serve answers every request on the socket of e in runtimeDir with answer.
func Serve[T any](t testing.TB, e dmsocket.Endpoint[T], runtimeDir string, answer dmsocket.Reply) Requests[T] {
	t.Helper()
	ln, err := net.Listen("unix", e.Path(runtimeDir))
	if err != nil {
		t.Fatalf("dmsockettest: %v", err)
	}
	requests := make(Requests[T], 16)
	served := make(chan struct{})
	t.Cleanup(func() {
		_ = ln.Close()
		<-served
	})
	go func() {
		defer close(served)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			var request T
			if err := json.NewDecoder(conn).Decode(&request); err != nil {
				t.Errorf("dmsockettest: %s read: %v", e.Name, err)
			} else {
				requests <- request
				_ = json.NewEncoder(conn).Encode(answer)
			}
			_ = conn.Close()
		}
	}()
	return requests
}

// Next is the oldest request not yet taken; a test takes it after its answer
// arrived.
func (r Requests[T]) Next(t testing.TB) T {
	t.Helper()
	select {
	case request := <-r:
		return request
	default:
		t.Fatal("nothing reached the display manager")
		panic("unreachable")
	}
}

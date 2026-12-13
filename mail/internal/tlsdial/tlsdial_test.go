package tlsdial

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/transport"
)

func listen(t *testing.T) (net.Listener, account.Server) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	port, err := strconv.ParseUint(strings.TrimPrefix(ln.Addr().String(), "127.0.0.1:"), 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	return ln, account.Server{Host: "127.0.0.1", Port: uint16(port)}
}

var dialer = net.Dialer{Timeout: 10 * time.Second}

func TestStartTLSHandsTheConnectionToTheProtocolsClient(t *testing.T) {
	_, s := listen(t)
	s.Security = transport.StartTLS
	var gotName string
	got, err := Dial(context.Background(), s, dialer, Client[string]{
		StartTLS: func(_ context.Context, conn net.Conn, cfg *tls.Config) (string, error) {
			gotName = cfg.ServerName
			return conn.RemoteAddr().String(), conn.Close()
		},
		TLS: func(net.Conn) string { t.Fatal("a STARTTLS server dialled over TLS"); return "" },
	})
	if err != nil || got != s.Address() || gotName != s.Host {
		t.Fatalf("dialled %q (server name %q), %v; want %q", got, gotName, err, s.Address())
	}
}

func TestDialFailuresNameTheStepAndTheServer(t *testing.T) {
	ln, s := listen(t)
	refused := errors.New("refused")
	starttls := s
	starttls.Security = transport.StartTLS
	never := func(net.Conn) string { t.Error("a client made after a failed handshake"); return "" }
	for name, c := range map[string]struct {
		server account.Server
		client Client[string]
		want   string
	}{
		"STARTTLS refused": {starttls, Client[string]{
			StartTLS: func(context.Context, net.Conn, *tls.Config) (string, error) { return "", refused },
			TLS:      never,
		}, "STARTTLS with " + s.Address()},
		"TLS handshake": {s, Client[string]{TLS: never}, "TLS with " + s.Address()},
	} {
		_, err := Dial(context.Background(), c.server, dialer, c.client)
		if err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	_ = ln.Close()
	if _, err := Dial(context.Background(), s, dialer, Client[string]{TLS: never}); err == nil || !strings.HasPrefix(err.Error(), "connect to "+s.Address()) {
		t.Errorf("a closed port: %v, want connect to %s", err, s.Address())
	}
}

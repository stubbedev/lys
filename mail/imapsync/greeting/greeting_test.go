package greeting

import (
	"io"
	"net"
	"strings"
	"testing"
)

func TestTheFirstLineReadIsTheGreetingAndNothingAfterIt(t *testing.T) {
	server, client := net.Pipe()
	defer func() { _ = client.Close() }()
	go func() {
		_, _ = io.WriteString(server, "* OK The Microsoft Exchange IMAP4 ")
		_, _ = io.WriteString(server, "service is ready.\r\n* CAPABILITY IMAP4rev1\r\n")
		_ = server.Close()
	}()
	c := Watch(client)
	if c.Text() != "" {
		t.Fatalf("a greeting before anything was read: %q", c.Text())
	}
	all, err := io.ReadAll(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(all), "* CAPABILITY IMAP4rev1\r\n") {
		t.Fatalf("the reader lost bytes: %q", all)
	}
	if got := c.Text(); got != "* OK The Microsoft Exchange IMAP4 service is ready." {
		t.Fatalf("greeting %q", got)
	}
}

func TestAGreetingWithoutAnEndIsCutAtItsBound(t *testing.T) {
	server, client := net.Pipe()
	defer func() { _ = client.Close() }()
	go func() {
		_, _ = io.WriteString(server, strings.Repeat("x", 3*maxLine))
		_ = server.Close()
	}()
	c := Watch(client)
	if _, err := io.ReadAll(c); err != nil {
		t.Fatal(err)
	}
	if got := len(c.Text()); got != maxLine {
		t.Fatalf("a greeting of %d bytes, want it cut at %d", got, maxLine)
	}
}

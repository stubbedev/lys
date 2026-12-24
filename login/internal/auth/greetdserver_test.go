package auth

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/wmipc"
)

// The server half speaks to the client half: a login through a prompt,
// a failed one, and a start_session carrying the command.
func TestGreetdServerAndClientAgree(t *testing.T) {
	server, client := net.Pipe()
	t.Cleanup(func() { _ = server.Close(); _ = client.Close() })
	done := make(chan error, 1)
	var started GreetdRequest
	go func() {
		done <- func() error {
			req, err := ReadGreetdRequest(server)
			if err != nil || req.Type != GreetdCreateSession || req.Username != "alice" {
				return errors.Join(err, errors.New("want create_session for alice"))
			}
			if err := WriteGreetdPrompt(server, Prompt{Kind: PromptSecret, Text: "Password:"}); err != nil {
				return err
			}
			req, err = ReadGreetdRequest(server)
			if err != nil || req.Type != GreetdPostResponse || req.Response == nil || *req.Response != "pw" {
				return errors.Join(err, errors.New("want the password"))
			}
			if err := WriteGreetdSuccess(server); err != nil {
				return err
			}
			if started, err = ReadGreetdRequest(server); err != nil {
				return err
			}
			return WriteGreetdSuccess(server)
		}()
	}()
	g := NewGreetd(client, Start{Session: func() Session { return Session{Cmd: []string{wmipc.Program, "--systemd"}, Env: []string{"A=1"}} }})
	var seen []Prompt
	if err := g.Run("alice", answering("pw", &seen)); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if started.Type != GreetdStartSession || !slices.Equal(started.Cmd, []string{wmipc.Program, "--systemd"}) || !slices.Equal(started.Env, []string{"A=1"}) {
		t.Errorf("start_session = %+v", started)
	}
	if len(seen) != 1 || seen[0].Kind != PromptSecret {
		t.Errorf("prompts = %+v", seen)
	}
}

func TestGreetdServerErrorsReachTheClient(t *testing.T) {
	server, client := net.Pipe()
	t.Cleanup(func() { _ = server.Close(); _ = client.Close() })
	cancelled := make(chan GreetdRequest, 1)
	go func() {
		_, _ = ReadGreetdRequest(server)
		_ = WriteGreetdAuthFailure(server, "Authentication failure")
		req, _ := ReadGreetdRequest(server)
		cancelled <- req
		_ = WriteGreetdSuccess(server)
	}()
	err := NewGreetd(client, Start{Session: func() Session { return Session{} }}).Run("alice", answering("pw", &[]Prompt{}))
	if err == nil || err.Error() != "Authentication failure" {
		t.Errorf("Run = %v, want the server's description alone", err)
	}
	if req := <-cancelled; req.Type != GreetdCancelSession {
		t.Errorf("after the error the client sent %+v, want cancel_session", req)
	}
}

func TestReadGreetdRequestRefusesBadFrames(t *testing.T) {
	frame := func(body string) *bytes.Buffer {
		b := binary.NativeEndian.AppendUint32(nil, uint32(len(body)))
		return bytes.NewBuffer(append(b, body...))
	}
	if _, err := ReadGreetdRequest(frame(`{"type":"reboot"}`)); err == nil {
		t.Error("an unknown request type was accepted")
	}
	if _, err := ReadGreetdRequest(bytes.NewBuffer(binary.NativeEndian.AppendUint32(nil, maxGreetdFrame+1))); !errors.Is(err, errGreetdFrameTooLarge) {
		t.Errorf("an oversized frame = %v, want %v", err, errGreetdFrameTooLarge)
	}
	if err := WriteGreetdPrompt(&bytes.Buffer{}, Prompt{Kind: 99}); err == nil {
		t.Error("a prompt of no known kind was sent")
	}
}

func TestAGreetdFrameAtTheLimitIsWrittenAndReadBack(t *testing.T) {
	var buf bytes.Buffer
	overhead := len(`""`)
	body := strings.Repeat("a", maxGreetdFrame-overhead)
	if err := writeGreetdFrame(&buf, body); err != nil {
		t.Fatalf("a %d-byte message: %v", maxGreetdFrame, err)
	}
	var got string
	if err := readGreetdFrame(&buf, &got); err != nil || got != body {
		t.Fatalf("read back %d bytes, %v; want the message at the limit", len(got), err)
	}
}

func TestAnOversizedGreetdFrameIsNeverWritten(t *testing.T) {
	var buf bytes.Buffer
	err := writeGreetdFrame(&buf, strings.Repeat("a", maxGreetdFrame))
	if !errors.Is(err, errGreetdFrameTooLarge) {
		t.Fatalf("a message over the limit = %v, want %v", err, errGreetdFrameTooLarge)
	}
	if buf.Len() != 0 {
		t.Errorf("wrote %d bytes of a refused message", buf.Len())
	}
}

func TestAnOversizedGreetdLengthIsRefusedWithoutAllocatingIt(t *testing.T) {
	head := binary.NativeEndian.AppendUint32(nil, math.MaxUint32)
	var err error
	a := testbuild.Allocated(func() { err = readGreetdFrame(bytes.NewReader(head), new(json.RawMessage)) })
	if !errors.Is(err, errGreetdFrameTooLarge) {
		t.Fatalf("a %d-byte length = %v, want %v", uint32(math.MaxUint32), err, errGreetdFrameTooLarge)
	}
	if grew := a.Bytes; grew >= maxGreetdFrame {
		t.Errorf("refusing the length allocated %d bytes", grew)
	}
}

func TestEveryPromptTheServerWritesIsReadBackAsItsKind(t *testing.T) {
	for _, kind := range []PromptKind{PromptSecret, PromptVisible, PromptInfo, PromptError} {
		var b bytes.Buffer
		if err := WriteGreetdPrompt(&b, Prompt{Kind: kind, Text: "Password:"}); err != nil {
			t.Fatalf("write a %v prompt: %v", kind, err)
		}
		var resp greetdResponse
		if err := readGreetdFrame(&b, &resp); err != nil {
			t.Fatalf("read the %v prompt: %v", kind, err)
		}
		if err := resp.validate(); err != nil {
			t.Errorf("the %v prompt is invalid: %v", kind, err)
		}
		if got, err := greetdPrompt(resp.AuthMessageType, resp.AuthMessage); err != nil || got != (Prompt{Kind: kind, Text: "Password:"}) {
			t.Errorf("the %v prompt reads back as %+v, %v", kind, got, err)
		}
	}
	if err := WriteGreetdPrompt(io.Discard, Prompt{Kind: PromptFingerprint}); err == nil {
		t.Error("a fingerprint prompt was written as an auth message")
	}
}

func TestBothServerErrorsAreValidAndOnlyTheAuthFailureIsOne(t *testing.T) {
	for _, c := range []struct {
		write func(io.Writer, string) error
		want  string
	}{{WriteGreetdAuthFailure, greetdAuthError}, {WriteGreetdError, greetdOtherError}} {
		var b bytes.Buffer
		if err := c.write(&b, "no"); err != nil {
			t.Fatal(err)
		}
		var resp greetdResponse
		if err := readGreetdFrame(&b, &resp); err != nil {
			t.Fatal(err)
		}
		if err := resp.validate(); err != nil || resp.ErrorType != c.want || resp.Description != "no" {
			t.Errorf("the error written is %+v, %v; want error_type %q", resp, err, c.want)
		}
	}
}

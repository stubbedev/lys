package i3ipc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestAMessageIsAHeaderAndItsPayload(t *testing.T) {
	var wire bytes.Buffer
	if err := Write(&wire, GetInputs, []byte("[]")); err != nil {
		t.Fatal(err)
	}
	want := []byte("i3-ipc")
	want = binary.NativeEndian.AppendUint32(want, 2)
	want = binary.NativeEndian.AppendUint32(want, 100)
	want = append(want, "[]"...)
	if !bytes.Equal(wire.Bytes(), want) {
		t.Errorf("sent %q, want %q", wire.Bytes(), want)
	}
}

func TestMessagesAreReadOneByOne(t *testing.T) {
	var wire bytes.Buffer
	sent := []struct {
		kind    Type
		payload string
	}{{RunCommand, "reload"}, {GetTree, ""}, {Event | 3, `{"change":"new"}`}}
	for _, m := range sent {
		if err := Write(&wire, m.kind, []byte(m.payload)); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range sent {
		kind, payload, err := Read(&wire)
		if err != nil || kind != m.kind || string(payload) != m.payload || kind.IsEvent() != (m.kind == Event|3) {
			t.Errorf("read %d %q (event %v), %v, want %d %q", kind, payload, kind.IsEvent(), err, m.kind, m.payload)
		}
	}
	if _, _, err := Read(&wire); !errors.Is(err, io.EOF) {
		t.Errorf("past the last message: %v, want io.EOF", err)
	}
}

func TestWhatIsNoMessageIsRefused(t *testing.T) {
	var whole bytes.Buffer
	if err := Write(&whole, GetTree, []byte("payload")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(strings.NewReader("HTTP/1.1 400 Bad Request")); err == nil || !strings.Contains(err.Error(), magic) {
		t.Errorf("another protocol: %v, want an error naming %q", err, magic)
	}
	for _, n := range []int{1, headerSize - 1, headerSize, whole.Len() - 1} {
		if _, _, err := Read(bytes.NewReader(whole.Bytes()[:n])); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("%d of %d bytes: %v, want io.ErrUnexpectedEOF", n, whole.Len(), err)
		}
	}
}

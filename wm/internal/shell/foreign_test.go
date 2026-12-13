package shell

import (
	"bytes"
	"errors"
	"testing"
	"testing/iotest"
)

func TestAHandleIsTheHexOfSixteenBytesFromTheInjectedSource(t *testing.T) {
	sh := &Shell{random: bytes.NewReader(bytes.Repeat([]byte{0xab, 0x01}, 8))}
	got, err := sh.NewHandle()
	if err != nil {
		t.Fatal(err)
	}
	if want := "ab01ab01ab01ab01ab01ab01ab01ab01"; got != want {
		t.Fatalf("handle %q, want %q", got, want)
	}
}

func TestAHandleFromASourceThatRunsDryIsAnError(t *testing.T) {
	short := &Shell{random: bytes.NewReader(make([]byte, 15))}
	if got, err := short.NewHandle(); err == nil {
		t.Fatalf("15 bytes of entropy made handle %q", got)
	}
	broken := errors.New("no entropy")
	failing := &Shell{random: iotest.ErrReader(broken)}
	if _, err := failing.NewHandle(); !errors.Is(err, broken) {
		t.Fatalf("a failing source gave %v, want %v", err, broken)
	}
}

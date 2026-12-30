package eventstream_test

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/agents/model/internal/eventstream"
	"github.com/stubbedev/lys/agents/model/internal/eventstream/eventstreamtest"
)

var said = eventstream.Message{Headers: map[string]string{":event-type": "contentBlockDelta", ":message-type": "event"}, Payload: []byte(`{"p":"abc"}`)}

func TestMessagesAreReadOneAfterAnother(t *testing.T) {
	empty := eventstream.Message{Headers: map[string]string{}, Payload: []byte{}}
	stream := bytes.NewReader(append(eventstreamtest.Frame(said), eventstreamtest.Frame(empty)...))
	for _, want := range []eventstream.Message{said, empty} {
		if got, err := eventstream.Read(stream); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("read %+v, %v, want %+v", got, err, want)
		}
	}
	if _, err := eventstream.Read(stream); !errors.Is(err, io.EOF) {
		t.Errorf("after the last: %v", err)
	}
}

func TestHeadersOfEveryTypeArePassed(t *testing.T) {
	headers := []byte("\x01a\x00\x01b\x01\x01c\x02x\x01d\x03xx\x01e\x04xxxx\x01f\x05xxxxxxxx\x01g\x06\x00\x02xx\x01h\x08xxxxxxxx\x01i\x09xxxxxxxxxxxxxxxx\x01j\x07\x00\x02ok")
	got, err := eventstream.Read(bytes.NewReader(eventstreamtest.Raw(headers, nil)))
	if want := map[string]string{"j": "ok"}; err != nil || !reflect.DeepEqual(got.Headers, want) {
		t.Errorf("read %v, %v, want %v", got.Headers, err, want)
	}
}

func TestAMessageThatIsNotWholeIsRefused(t *testing.T) {
	frame := eventstreamtest.Frame(said)
	for cut := 1; cut < len(frame); cut++ {
		if _, err := eventstream.Read(bytes.NewReader(frame[:cut])); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("cut after %d bytes: %v", cut, err)
		}
	}
	for i := range frame {
		wrong := bytes.Clone(frame)
		wrong[i] ^= 1
		if _, err := eventstream.Read(bytes.NewReader(wrong)); err == nil {
			t.Errorf("byte %d is wrong and is taken", i)
		}
	}
	for name, headers := range map[string]string{
		"a name without a type":  "\x01a",
		"a name that breaks off": "\x05a",
		"an unknown type":        "\x01a\x0a",
		"a text without a size":  "\x01a\x07\x00",
		"a text that breaks off": "\x01a\x07\x00\x05ab",
		"a number too short":     "\x01a\x05ab",
	} {
		if _, err := eventstream.Read(bytes.NewReader(eventstreamtest.Raw([]byte(headers), nil))); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
}

func TestAMessageTooLargeIsNotAllocated(t *testing.T) {
	const huge = "\xff\xff\xff\xf0\x00\x00\x00\x00"
	frame := append([]byte(huge), 0, 0, 0, 0)
	if _, err := eventstream.Read(bytes.NewReader(eventstreamtest.WithPreludeChecksum(frame))); err == nil || errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("a message of 4 GiB: %v", err)
	}
}

func FuzzRead(f *testing.F) {
	f.Add(eventstreamtest.Frame(said))
	f.Add(eventstreamtest.Raw([]byte("\x01a\x05xxxxxxxx"), []byte("p")))
	f.Fuzz(func(t *testing.T, headers []byte) {
		if m, err := eventstream.Read(bytes.NewReader(headers)); err == nil {
			again, err := eventstream.Read(bytes.NewReader(eventstreamtest.Frame(m)))
			if err != nil || !reflect.DeepEqual(again, m) {
				t.Errorf("%+v is read again as %+v, %v", m, again, err)
			}
		}
		if len(headers) <= 128<<10 {
			_, _ = eventstream.Read(bytes.NewReader(eventstreamtest.Raw(headers, nil)))
		}
	})
}

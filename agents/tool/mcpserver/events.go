package mcpserver

import (
	"bufio"
	"bytes"
	"io"

	"github.com/stubbedev/lys/lib/jsonrpc"
)

// usualEvent is the name of an event that has none.
const usualEvent = "message"

// event is a server-sent event.
type event struct {
	name string
	data []byte
}

// events reads the server-sent events of a stream.
type events struct{ lines *bufio.Scanner }

func newEvents(stream io.Reader) events {
	lines := bufio.NewScanner(stream)
	lines.Buffer(nil, maxMessage)
	return events{lines}
}

// next is the event after the last one, io.EOF once the stream has ended. One
// that the stream ended within still counts.
func (e events) next() (event, error) {
	got, some := event{name: usualEvent}, false
	for e.lines.Scan() {
		line := e.lines.Bytes()
		if len(line) == 0 {
			if some {
				return got, nil
			}
			got = event{name: usualEvent}
			continue
		}
		field, value, _ := bytes.Cut(line, []byte(":"))
		value = bytes.TrimPrefix(value, []byte(" "))
		switch string(field) {
		case "event":
			got.name = string(value)
		case "data":
			if len(got.data)+len(value) >= maxMessage {
				return event{}, jsonrpc.ErrTooLong
			}
			if some {
				got.data = append(got.data, '\n')
			}
			got.data, some = append(got.data, value...), true
		}
	}
	if err := e.lines.Err(); err != nil {
		return event{}, err
	}
	if some {
		return got, nil
	}
	return event{}, io.EOF
}

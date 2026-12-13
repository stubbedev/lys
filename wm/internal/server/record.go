package server

import (
	"cmp"
	"errors"
	"fmt"
	"iter"
	"slices"
	"time"

	"github.com/stubbedev/lys/wm/internal/wire"
)

const (
	recordedMessages = 4096
	recordedBody     = 128
)

type tracedMessage struct {
	at    time.Duration
	iface *wire.Interface
	wire.Traced
}

type recordedMessage struct {
	at        time.Duration
	iface     *wire.Interface
	id        wire.ObjectID
	opcode    wire.Opcode
	direction wire.Direction
	size      uint8
	body      [recordedBody]byte
}

func (r *recordedMessage) message() tracedMessage {
	return tracedMessage{at: r.at, iface: r.iface, Direction: r.direction, ID: r.id, Opcode: r.opcode, Body: r.body[:r.size]}
}

type protocolRing struct {
	messages []recordedMessage
	next     int
	wrapped  bool
}

func newProtocolRing() *protocolRing {
	return &protocolRing{messages: make([]recordedMessage, recordedMessages)}
}

func (r *protocolRing) record(msg tracedMessage) {
	m := &r.messages[r.next]
	m.at, m.iface, m.id, m.opcode, m.direction = msg.at, msg.iface, msg.ID, msg.Opcode, msg.Direction
	m.size = uint8(copy(m.body[:], msg.Body)) //nolint:gosec // copy stops at recordedBody, which fits a byte
	if r.next++; r.next == len(r.messages) {
		r.next, r.wrapped = 0, true
	}
}

func (r *protocolRing) all() iter.Seq[*recordedMessage] {
	return func(yield func(*recordedMessage) bool) {
		if r.wrapped {
			for i := r.next; i < len(r.messages); i++ {
				if !yield(&r.messages[i]) {
					return
				}
			}
		}
		for i := range r.next {
			if !yield(&r.messages[i]) {
				return
			}
		}
	}
}

func appendMessage(b []byte, c *Client, m tracedMessage) []byte {
	b = fmt.Appendf(b, "[%10.3f] {%d/%d} ", float64(m.at.Microseconds())/1000, c.creds.PID, c.serial)
	if m.Direction == wire.Outgoing {
		b = append(b, " -> "...)
	}
	if m.iface == nil {
		return fmt.Appendf(b, "unknown@%d.%d(?)\n", m.ID, m.Opcode)
	}
	specs := m.iface.Requests
	if m.Direction == wire.Outgoing {
		specs = m.iface.Events
	}
	if int(m.Opcode) >= len(specs) {
		return fmt.Appendf(b, "%s@%d.%d(?)\n", m.iface.Name, m.ID, m.Opcode)
	}
	b = fmt.Appendf(b, "%s@%d.%s(", m.iface.Name, m.ID, specs[m.Opcode].Name)
	b = wire.AppendArgs(b, specs[m.Opcode].Args, m.Body)
	return append(b, ")\n"...)
}

func (c *Client) observe(t wire.Traced) {
	d := c.display
	m := tracedMessage{at: d.now().Sub(d.start), Traced: t}
	if r, ok := c.objects[t.ID]; ok {
		m.iface = r.Base().Interface()
	}
	if c.recorded != nil {
		c.recorded.record(m)
	}
	if d.trace != nil {
		d.traceBuf = appendMessage(d.traceBuf[:0], c, m)
		_, _ = d.trace.Write(d.traceBuf)
	}
}

func (c *Client) watchProtocol() {
	d := c.display
	c.recorded = nil
	if d.recording {
		c.recorded = newProtocolRing()
	}
	if d.recording || d.trace != nil {
		c.conn.SetTracer(c.observe)
		return
	}
	c.conn.SetTracer(nil)
}

func (d *Display) RecordingProtocol() bool {
	return d.recording
}

func (d *Display) RecordProtocol(on bool) {
	if d.recording == on {
		return
	}
	d.recording = on
	for _, c := range d.clients {
		c.watchProtocol()
	}
}

func (d *Display) AppendProtocol(b []byte) ([]byte, error) {
	if !d.recording {
		return b, errors.New("server: no protocol is recorded; start with debug protocol on")
	}
	type line struct {
		c *Client
		m *recordedMessage
	}
	var lines []line
	for _, c := range d.clients {
		for m := range c.recorded.all() {
			lines = append(lines, line{c, m})
		}
	}
	slices.SortStableFunc(lines, func(x, y line) int { return cmp.Compare(x.m.at, y.m.at) })
	b = fmt.Appendf(b, "# lys-wm protocol record of %d clients; [ms] counts from %s\n", len(d.clients), d.start.UTC().Format(time.RFC3339Nano))
	for _, l := range lines {
		b = appendMessage(b, l.c, l.m.message())
	}
	return b, nil
}

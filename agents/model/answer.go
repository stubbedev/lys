package model

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
)

const (
	streamBuffer = 64 << 10
	// maxLine bounds a line of a stream. The last one of OpenAI's Responses
	// holds the whole answer again.
	maxLine = 32 << 20
)

const noArguments = "{}"

// answer gathers an answer from the pieces a wire format brings it in.
type answer struct {
	sink  Sink
	parts []*piece
	usage agentsapi.Usage
	stop  agentsapi.StopReason
}

// piece is a part that is being written.
type piece struct {
	index int
	part  agentsapi.Part
	text  strings.Builder
	began time.Time
	whole bool
}

// begin adds a part, whose streamed text is still empty.
func (a *answer) begin(part agentsapi.Part) *piece {
	p := &piece{index: len(a.parts), part: part, began: time.Now()}
	a.parts = append(a.parts, p)
	a.sink.Set(p.index, part)
	return p
}

// grow adds text to p.
func (a *answer) grow(p *piece, text string) {
	if text == "" {
		return
	}
	p.text.WriteString(text)
	a.sink.Grow(p.index, text)
}

// end makes p whole, once.
func (a *answer) end(p *piece) {
	if p.whole {
		return
	}
	p.whole = true
	switch part := p.part.(type) {
	case agentsapi.Text:
		part.Text = p.text.String()
		p.part = part
	case agentsapi.Reasoning:
		part.Text, part.Took = p.text.String(), time.Since(p.began)
		p.part = part
	case agentsapi.Call:
		part.Args = p.arguments()
		if part.ID == "" {
			part.ID = agentsapi.CallID("call_" + rand.Text())
		}
		p.part = part
	}
	a.sink.Set(p.index, p.part)
}

func (p *piece) arguments() string {
	if args := strings.TrimSpace(p.text.String()); args != "" {
		return args
	}
	return noArguments
}

func (p *piece) call() (agentsapi.Call, bool) {
	c, ok := p.part.(agentsapi.Call)
	return c, ok
}

// reply is the whole answer, whose stop and parts are final. The calls of
// one that did not stop for them are left incomplete.
func (a *answer) reply(sent *Sent) Reply {
	out := Reply{Stop: a.stop, Usage: a.usage, Sent: sent}
	for _, p := range a.parts {
		if c, ok := p.call(); ok && a.stop != agentsapi.StopTools {
			c.Incomplete = true
			p.part = c
			a.sink.Set(p.index, c)
		}
		out.Parts = append(out.Parts, p.part)
	}
	return out
}

func (a *answer) hasCalls() bool {
	for _, p := range a.parts {
		if _, ok := p.call(); ok {
			return true
		}
	}
	return false
}

// arguments is args as the JSON object a provider reads back; what cannot
// be read as one goes back empty, so that the call keeps its result.
func arguments(args string) json.RawMessage {
	var object map[string]json.RawMessage
	if json.Unmarshal([]byte(args), &object) != nil || object == nil {
		return json.RawMessage(noArguments)
	}
	return json.RawMessage(args)
}

// errWhole ends the reading of a stream whose answer is whole.
var errWhole = errors.New("the answer is whole")

// eachLine hands each the data of every line of stream that has any, until
// it answers errWhole. A stream that ends before is ErrTruncated, unless
// whole says it lacked nothing.
func eachLine(stream io.Reader, data func(line []byte) []byte, each func(data []byte) error, whole func() bool) error {
	lines := bufio.NewScanner(stream)
	lines.Buffer(make([]byte, streamBuffer), maxLine)
	for lines.Scan() {
		d := data(bytes.TrimSpace(lines.Bytes()))
		if len(d) == 0 {
			continue
		}
		if err := each(d); err != nil {
			if errors.Is(err, errWhole) {
				return nil
			}
			return err
		}
	}
	if err := lines.Err(); err != nil {
		return err
	}
	if !whole() {
		return ErrTruncated
	}
	return nil
}

// streamDone is the event after the last of an answer.
const streamDone = "[DONE]"

func never() bool { return false }

// eventData is the data that a line of a stream of server-sent events has,
// none for a line without any.
func eventData(line []byte) []byte {
	data, ok := bytes.CutPrefix(line, []byte("data:"))
	if !ok {
		return nil
	}
	return bytes.TrimSpace(data)
}

func wholeLine(line []byte) []byte { return line }

// started is what a piece of an answer began with, all of which goes back to who
// wrote it.
type started map[string]json.RawMessage

// field is a text in s, "" for none.
func (s started) field(name string) string {
	var text string
	if json.Unmarshal(s[name], &text) != nil {
		return ""
	}
	return text
}

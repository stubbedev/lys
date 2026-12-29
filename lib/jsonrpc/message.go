// Package jsonrpc speaks JSON-RPC 2.0 with a program over a pipe: what a
// message is, how messages are told apart, and a connection that both sides
// may ask over.
package jsonrpc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Version is the protocol, as each message names it.
const Version = "2.0"

// Message is a request, a notification, which is one without an ID, or the
// answer to a request, which has no Method.
type Message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Into reads the answer m into result, unless that is nil.
func (m Message) Into(result any) error {
	if m.Error != nil {
		return m.Error
	}
	if result == nil {
		return nil
	}
	if err := json.Unmarshal(m.Result, result); err != nil {
		return fmt.Errorf("read the answer: %w", err)
	}
	return nil
}

// The codes of errors that the protocol itself has.
const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603
)

// Error is the answer to a request that failed.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// ErrTooLong is a message longer than a framing takes.
var ErrTooLong = errors.New("a message is too long")

// Framing tells the messages of a stream apart. Read is for one goroutine,
// Write for any.
type Framing interface {
	Read() ([]byte, error)
	Write(message []byte) error
}

type lines struct {
	in   *bufio.Reader
	most int

	mu  sync.Mutex
	out io.Writer
}

// Lines is one message a line, as MCP has it, none longer than most.
func Lines(in io.Reader, out io.Writer, most int) Framing {
	return &lines{in: bufio.NewReader(in), out: out, most: most}
}

func (l *lines) Read() ([]byte, error) {
	for {
		var line []byte
		for {
			part, err := l.in.ReadSlice('\n')
			if len(line)+len(part) > l.most {
				return nil, fmt.Errorf("%w: past %d bytes", ErrTooLong, l.most)
			}
			line = append(line, part...)
			if err == nil {
				break
			}
			if !errors.Is(err, bufio.ErrBufferFull) {
				return nil, err
			}
		}
		if line = bytes.TrimSpace(line); len(line) > 0 {
			return line, nil
		}
	}
}

func (l *lines) Write(message []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err := l.out.Write(append(slices.Clip(message), '\n'))
	return err
}

type headers struct {
	in   *bufio.Reader
	most int

	mu  sync.Mutex
	out io.Writer
}

const (
	contentLength = "Content-Length"
	// maxHeader is how long the header of a message may be.
	maxHeader = 4 << 10
)

// Headers is a header with the length before each message, as LSP has it, none
// longer than most.
func Headers(in io.Reader, out io.Writer, most int) Framing {
	return &headers{in: bufio.NewReaderSize(in, maxHeader), out: out, most: most}
}

func (h *headers) Read() ([]byte, error) {
	length := -1
	for {
		line, err := h.in.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			return nil, fmt.Errorf("the header of %w", ErrTooLong)
		}
		if err != nil {
			return nil, err
		}
		text := strings.TrimSpace(string(line))
		if text == "" {
			if length < 0 {
				return nil, errors.New("a message without its length")
			}
			break
		}
		name, value, _ := strings.Cut(text, ":")
		if textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(name)) != contentLength {
			continue
		}
		if length, err = strconv.Atoi(strings.TrimSpace(value)); err != nil || length < 0 {
			return nil, fmt.Errorf("a message with the length %q", value)
		}
	}
	if length > h.most {
		return nil, fmt.Errorf("%w: %d bytes, past %d", ErrTooLong, length, h.most)
	}
	message := make([]byte, length)
	if _, err := io.ReadFull(h.in, message); err != nil {
		return nil, err
	}
	return message, nil
}

func (h *headers) Write(message []byte) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := h.out.Write(append(fmt.Appendf(nil, "%s: %d\r\n\r\n", contentLength, len(message)), message...))
	return err
}

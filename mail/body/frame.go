package body

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	frameHeader       = 4
	maxRequestHeader  = 8 << 20
	maxRequest        = MaxMessage + MaxResources
	maxResponseHeader = 32 << 20
	maxResponse       = MaxDisplay
)

var ErrFrame = errors.New("a malformed frame")

type requestHeader struct {
	Kind      Kind             `json:"kind"`
	Messages  []int64          `json:"messages"`
	Part      string           `json:"part,omitempty"`
	Resources []resourceHeader `json:"resources,omitempty"`
}

type resourceHeader struct {
	Resource
	Size int64 `json:"size"`
}

type responseHeader struct {
	Body     *Body          `json:"body,omitempty"`
	Excerpts []int64        `json:"excerpts,omitempty"`
	Display  *displayHeader `json:"display,omitempty"`
	Part     int64          `json:"part,omitempty"`
}

type displayHeader struct {
	Display
	Size int64 `json:"size"`
}

func writeHeader(w *bufio.Writer, v any) error {
	var data bytes.Buffer
	enc := json.NewEncoder(&data)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	var size [frameHeader]byte
	binary.BigEndian.PutUint32(size[:], uint32(data.Len())) //nolint:gosec // every header is below maxRequestHeader or maxResponseHeader, far below 4 GiB
	if _, err := w.Write(size[:]); err != nil {
		return err
	}
	_, err := w.Write(data.Bytes())
	return err
}

func readHeader(r *bufio.Reader, limit int64, v any) error {
	var size [frameHeader]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return err
		}
		return fmt.Errorf("%w: its header's size: %w", ErrFrame, err)
	}
	p := payload{r: r, left: limit}
	data, err := p.bytes(int64(binary.BigEndian.Uint32(size[:])))
	if err != nil {
		return fmt.Errorf("its header: %w", err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%w: its header: %w", ErrFrame, err)
	}
	return nil
}

type payload struct {
	r    *bufio.Reader
	left int64
}

func (p *payload) take(size int64) error {
	if size < 0 {
		return fmt.Errorf("%w: a size of %d bytes", ErrFrame, size)
	}
	if size > p.left {
		return fmt.Errorf("%w: %d bytes in a frame, past the %d left of its limit", ErrTooLarge, size, p.left)
	}
	p.left -= size
	return nil
}

func cutShort(err error) error {
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}
	return fmt.Errorf("%w, cut short: %w", ErrFrame, err)
}

func (p *payload) bytes(size int64) ([]byte, error) {
	if err := p.take(size); err != nil {
		return nil, err
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(p.r, data); err != nil {
		return nil, cutShort(err)
	}
	return data, nil
}

func (p *payload) texts(sizes []int64) ([]string, error) {
	total := int64(0)
	for _, size := range sizes {
		if err := p.take(size); err != nil {
			return nil, err
		}
		total += size
	}
	var all strings.Builder
	all.Grow(int(total))
	for left := total; left > 0; {
		if _, err := p.r.Peek(1); err != nil {
			return nil, cutShort(err)
		}
		chunk, err := p.r.Peek(int(min(left, int64(p.r.Buffered()))))
		if err != nil {
			return nil, cutShort(err)
		}
		all.Write(chunk)
		if _, err := p.r.Discard(len(chunk)); err != nil {
			return nil, cutShort(err)
		}
		left -= int64(len(chunk))
	}
	rest := all.String()
	out := make([]string, len(sizes))
	for i, size := range sizes {
		if out[i], rest = rest[:size], rest[size:]; !utf8.ValidString(out[i]) {
			return nil, fmt.Errorf("%w: text %d is not UTF-8", ErrFrame, i)
		}
	}
	return out, nil
}

func WriteRequest(w *bufio.Writer, req Request) error {
	if err := writeRequest(w, req); err != nil {
		return fmt.Errorf("write the request: %w", err)
	}
	return nil
}

func writeRequest(w *bufio.Writer, req Request) error {
	h := requestHeader{Kind: req.Kind, Part: req.Part, Messages: make([]int64, len(req.Messages)), Resources: make([]resourceHeader, len(req.Resources))}
	for i, m := range req.Messages {
		h.Messages[i] = int64(m.size())
	}
	for i, r := range req.Resources {
		h.Resources[i] = resourceHeader{Resource: r, Size: int64(len(r.Data))}
	}
	if err := writeHeader(w, h); err != nil {
		return err
	}
	for _, m := range req.Messages {
		for _, piece := range m {
			if _, err := w.Write(piece); err != nil {
				return err
			}
		}
	}
	for _, r := range req.Resources {
		if _, err := w.Write(r.Data); err != nil {
			return err
		}
	}
	return w.Flush()
}

func ReadRequest(r *bufio.Reader) (Request, error) {
	req, err := readRequest(r)
	if err != nil {
		return Request{}, fmt.Errorf("read the request: %w", err)
	}
	return req, nil
}

func readRequest(r *bufio.Reader) (Request, error) {
	var h requestHeader
	if err := readHeader(r, maxRequestHeader, &h); err != nil {
		return Request{}, err
	}
	p := payload{r: r, left: maxRequest}
	req := Request{Kind: h.Kind, Part: h.Part, Messages: make([]Message, len(h.Messages)), Resources: make([]Resource, len(h.Resources))}
	for i, size := range h.Messages {
		raw, err := p.bytes(size)
		if err != nil {
			return Request{}, fmt.Errorf("message %d: %w", i, err)
		}
		req.Messages[i] = Message{raw}
	}
	for i, resource := range h.Resources {
		data, err := p.bytes(resource.Size)
		if err != nil {
			return Request{}, fmt.Errorf("remote resource %d: %w", i, err)
		}
		req.Resources[i] = resource.Resource
		req.Resources[i].Data = data
	}
	return req, nil
}

func WriteResponse(w *bufio.Writer, resp Response) error {
	if err := writeResponse(w, resp); err != nil {
		return fmt.Errorf("write the answer: %w", err)
	}
	return nil
}

func writeResponse(w *bufio.Writer, resp Response) error {
	h := responseHeader{Body: resp.Body, Excerpts: make([]int64, len(resp.Excerpts)), Part: int64(len(resp.Part))}
	for i, e := range resp.Excerpts {
		h.Excerpts[i] = int64(len(e))
	}
	var shown []byte
	if resp.Display != nil {
		shown = resp.Display.Message
		h.Display = &displayHeader{Display: *resp.Display, Size: int64(len(shown))}
	}
	if err := writeHeader(w, h); err != nil {
		return err
	}
	for _, e := range resp.Excerpts {
		if _, err := w.WriteString(e); err != nil {
			return err
		}
	}
	for _, data := range [][]byte{shown, resp.Part} {
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	return w.Flush()
}

func ReadResponse(r *bufio.Reader) (Response, error) {
	resp, err := readResponse(r)
	if err != nil {
		return Response{}, fmt.Errorf("read the answer: %w", err)
	}
	return resp, nil
}

func readResponse(r *bufio.Reader) (Response, error) {
	var h responseHeader
	if err := readHeader(r, maxResponseHeader, &h); err != nil {
		return Response{}, err
	}
	p := payload{r: r, left: maxResponse}
	excerpts, err := p.texts(h.Excerpts)
	if err != nil {
		return Response{}, fmt.Errorf("the excerpts: %w", err)
	}
	resp := Response{Body: h.Body, Excerpts: excerpts}
	if h.Display != nil {
		resp.Display = &h.Display.Display
		if resp.Display.Message, err = p.bytes(h.Display.Size); err != nil {
			return Response{}, fmt.Errorf("the message to show: %w", err)
		}
	}
	if resp.Part, err = p.bytes(h.Part); err != nil {
		return Response{}, fmt.Errorf("the part: %w", err)
	}
	return resp, nil
}

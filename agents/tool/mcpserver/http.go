package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/jsonrpc"
	"github.com/stubbedev/lys/lib/mediatype"
)

const (
	headerSession = "Mcp-Session-Id"
	headerVersion = "MCP-Protocol-Version"
	eventStream   = "text/event-stream"
	// maxRefusal is how much is told of what stands in a refusal.
	maxRefusal = 512
)

// errSessionGone is a server that knows the session no more.
var errSessionGone = errors.New("the server has ended the session")

// remote is a server that is asked over HTTP. Each request is a POST, whose
// answer is one message or a stream of them that holds it.
type remote struct {
	at      *url.URL
	headers map[string]string
	client  *http.Client
	handler jsonrpc.Handler
	last    atomic.Int64

	mu      sync.Mutex
	session string
	version string
	gone    bool
}

func dialRemote(at *url.URL, headers map[string]string, over http.RoundTripper, handler jsonrpc.Handler) *remote {
	return &remote{at: at, headers: headers, handler: handler, client: &http.Client{Transport: over, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}}
}

func (r *remote) ended() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.gone
}

func (r *remote) speaks(version string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.version = version
}

// send posts a message. Its error never holds the address, which may have a
// secret in it.
func (r *remote) send(ctx context.Context, method string, m *jsonrpc.Message) (*http.Response, error) {
	var body io.Reader = http.NoBody
	if m != nil {
		data, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.at.String(), body)
	if err != nil {
		return nil, errors.New("make the request")
	}
	req.Header.Set("Content-Type", mediatype.JSON)
	req.Header.Set("Accept", mediatype.JSON+", "+eventStream)
	for name, value := range r.headers {
		req.Header.Set(name, value)
	}
	r.mu.Lock()
	if r.session != "" {
		req.Header.Set(headerSession, r.session)
	}
	if r.version != "" {
		req.Header.Set(headerVersion, r.version)
	}
	had := r.session != ""
	r.mu.Unlock()
	resp, err := r.client.Do(req)
	if err != nil {
		if inner, ok := errors.AsType[*url.Error](err); ok {
			err = inner.Err
		}
		return nil, err
	}
	switch {
	case resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices:
		if session := resp.Header.Get(headerSession); session != "" {
			r.mu.Lock()
			r.session = session
			r.mu.Unlock()
		}
		return resp, nil
	case resp.StatusCode == http.StatusNotFound && had:
		r.mu.Lock()
		r.gone = true
		r.mu.Unlock()
		err = errSessionGone
	case resp.StatusCode == http.StatusUnauthorized:
		err = errors.New("the server wants a sign-in, which is not supported; give it a key in headers")
	case resp.StatusCode >= http.StatusMultipleChoices && resp.StatusCode < http.StatusBadRequest:
		err = errors.New("the server redirects, which is not followed; give its new address")
	default:
		data, _ := io.ReadAll(io.LimitReader(resp.Body, maxRefusal))
		err = fmt.Errorf("the server answered %s: %s", resp.Status, strings.TrimSpace(strings.ToValidUTF8(string(data), "")))
	}
	return nil, errors.Join(err, resp.Body.Close())
}

// Notify implements link.
func (r *remote) Notify(ctx context.Context, method string, params any) error {
	data, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	return r.post(ctx, &jsonrpc.Message{JSONRPC: jsonrpc.Version, Method: method, Params: data})
}

func (r *remote) post(ctx context.Context, m *jsonrpc.Message) error {
	resp, err := r.send(ctx, http.MethodPost, m)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Call implements link.
func (r *remote) Call(ctx context.Context, method string, params, result any) error {
	data, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	id := r.last.Add(1)
	answer, err := r.ask(ctx, &jsonrpc.Message{JSONRPC: jsonrpc.Version, ID: strconv.AppendInt(nil, id, 10), Method: method, Params: data})
	if err != nil {
		if ctx.Err() != nil {
			err = context.Cause(ctx)
			told, params := cancelled(id)
			go func() {
				ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), farewell)
				defer stop()
				_ = r.Notify(ctx, told, params)
			}()
		}
		return fmt.Errorf("%s: %w", method, err)
	}
	if err := answer.Into(result); err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	return nil
}

func (r *remote) ask(ctx context.Context, m *jsonrpc.Message) (jsonrpc.Message, error) {
	resp, err := r.send(ctx, http.MethodPost, m)
	if err != nil {
		return jsonrpc.Message{}, err
	}
	defer resp.Body.Close()
	next := func(read func() ([]byte, error)) (jsonrpc.Message, error) {
		for {
			data, err := read()
			if errors.Is(err, io.EOF) {
				return jsonrpc.Message{}, errors.New("the server ended its answer without a result")
			}
			if err != nil {
				return jsonrpc.Message{}, err
			}
			var got jsonrpc.Message
			if err := json.Unmarshal(data, &got); err != nil {
				return jsonrpc.Message{}, fmt.Errorf("read the answer: %w", err)
			}
			switch {
			case got.Method == "" && bytes.Equal(got.ID, m.ID):
				return got, nil
			case got.Method != "" && got.ID == nil:
				r.handler.Notified(got.Method, got.Params)
			case got.Method != "":
				if err := r.post(ctx, jsonrpc.Answer(ctx, r.handler, got)); err != nil {
					return jsonrpc.Message{}, err
				}
			}
		}
	}
	if kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); kind == eventStream {
		return next(events(resp.Body))
	}
	done := false
	return next(func() ([]byte, error) {
		if done {
			return nil, io.EOF
		}
		done = true
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxMessage+1))
		if err == nil && len(data) > maxMessage {
			err = jsonrpc.ErrTooLong
		}
		return data, err
	})
}

// events reads the data of one server-sent event after the other.
func events(stream io.Reader) func() ([]byte, error) {
	lines := bufio.NewScanner(stream)
	lines.Buffer(nil, maxMessage)
	return func() ([]byte, error) {
		var data []byte
		for lines.Scan() {
			line := lines.Bytes()
			if len(line) == 0 {
				if len(data) > 0 {
					return data, nil
				}
				continue
			}
			if part, ok := bytes.CutPrefix(line, []byte("data:")); ok {
				if len(data)+len(part) > maxMessage {
					return nil, jsonrpc.ErrTooLong
				}
				data = append(append(data, bytes.TrimPrefix(part, []byte(" "))...), '\n')
			}
		}
		if err := lines.Err(); err != nil {
			return nil, err
		}
		if len(data) > 0 {
			return data, nil
		}
		return nil, io.EOF
	}
}

// Close implements link: a server that keeps a session is told of its end.
func (r *remote) Close() error {
	r.mu.Lock()
	tell := r.session != "" && !r.gone
	r.gone = true
	r.mu.Unlock()
	defer r.client.CloseIdleConnections()
	if !tell {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), farewell)
	defer cancel()
	if resp, err := r.send(ctx, http.MethodDelete, nil); err == nil {
		return resp.Body.Close()
	}
	return nil
}

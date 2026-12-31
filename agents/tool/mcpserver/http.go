package mcpserver

import (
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

	"github.com/stubbedev/lys/agents/internal/signin"
	"github.com/stubbedev/lys/lib/authchallenge"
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

// door is the way to a server that is asked over HTTP.
type door struct {
	at      *url.URL
	headers map[string]string
	client  *http.Client
	// signed is the sign-in with the server, nil when the headers have a key.
	signed *signed
}

func newDoor(at *url.URL, headers map[string]string, over http.RoundTripper, s *signed) door {
	return door{at: at, headers: headers, signed: s, client: &http.Client{Transport: over, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}}
}

// refusal is an answer of a server that is none to what it was asked.
type refusal struct {
	status int
	text   string
}

func (r *refusal) Error() string { return r.text }

// send makes a request of the server to one of its addresses, signed in when
// the user is. Its error never holds the address, which may have a secret in
// it.
func (d door) send(ctx context.Context, method string, to *url.URL, body []byte, more map[string]string) (*http.Response, error) {
	if d.signed == nil {
		resp, err := d.try(ctx, method, to, body, more, "")
		if err != nil {
			return nil, err
		}
		return taken(resp)
	}
	token := d.signed.held()
	resp, err := d.try(ctx, method, to, body, more, token)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		fresh, err := d.signed.renew(ctx, token)
		if err != nil {
			return nil, errors.Join(err, resp.Body.Close())
		}
		if fresh != "" {
			if err := resp.Body.Close(); err != nil {
				return nil, err
			}
			token = fresh
			if resp, err = d.try(ctx, method, to, body, more, token); err != nil {
				return nil, err
			}
		}
	}
	if said, ok := signin.Read(resp, token); ok {
		return nil, errors.Join(&unsigned{d.signed, said}, resp.Body.Close())
	}
	return taken(resp)
}

func (d door) try(ctx context.Context, method string, to *url.URL, body []byte, more map[string]string, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, to.String(), bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("make the request")
	}
	req.Header.Set("Accept", mediatype.JSON+", "+eventStream)
	if len(body) > 0 {
		req.Header.Set("Content-Type", mediatype.JSON)
	}
	for _, set := range []map[string]string{d.headers, more} {
		for name, value := range set {
			req.Header.Set(name, value)
		}
	}
	if token != "" {
		req.Header.Set(authchallenge.Answer, "Bearer "+token)
	}
	resp, err := d.client.Do(req)
	if err != nil {
		if inner, ok := errors.AsType[*url.Error](err); ok {
			err = inner.Err
		}
		return nil, err
	}
	return resp, nil
}

// taken is resp unless it is a refusal.
func taken(resp *http.Response) (*http.Response, error) {
	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		return resp, nil
	}
	return nil, errors.Join(refused(resp), resp.Body.Close())
}

func refused(resp *http.Response) error {
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return &refusal{resp.StatusCode, "the server does not take the key in its headers"}
	case resp.StatusCode >= http.StatusMultipleChoices && resp.StatusCode < http.StatusBadRequest:
		return &refusal{resp.StatusCode, "the server redirects, which is not followed; give its new address"}
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxRefusal))
	return &refusal{resp.StatusCode, fmt.Sprintf("the server answered %s: %s", resp.Status, strings.TrimSpace(strings.ToValidUTF8(string(data), "")))}
}

func isStream(resp *http.Response) bool {
	kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	return kind == eventStream
}

// remote is a server that is asked over HTTP. Each request is a POST, whose
// answer is one message or a stream of them that holds it.
type remote struct {
	door
	handler jsonrpc.Handler
	last    atomic.Int64

	mu      sync.Mutex
	session string
	version string
	gone    bool
}

// Done implements link.
func (r *remote) Done() <-chan struct{} { return nil }

// Err implements link.
func (r *remote) Err() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gone {
		return errSessionGone
	}
	return nil
}

func (r *remote) speaks(version string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.version = version
}

// send posts a message, or tells of the end of the session with DELETE.
func (r *remote) send(ctx context.Context, method string, m *jsonrpc.Message) (*http.Response, error) {
	var body []byte
	if m != nil {
		var err error
		if body, err = json.Marshal(m); err != nil {
			return nil, err
		}
	}
	kept := map[string]string{}
	r.mu.Lock()
	had := r.session != ""
	if had {
		kept[headerSession] = r.session
	}
	if r.version != "" {
		kept[headerVersion] = r.version
	}
	r.mu.Unlock()
	resp, err := r.door.send(ctx, method, r.at, body, kept)
	if no, ok := errors.AsType[*refusal](err); ok && no.status == http.StatusNotFound && had {
		r.mu.Lock()
		r.gone = true
		r.mu.Unlock()
		return nil, errSessionGone
	}
	if err != nil {
		return nil, err
	}
	if session := resp.Header.Get(headerSession); session != "" {
		r.mu.Lock()
		r.session = session
		r.mu.Unlock()
	}
	return resp, nil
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
					return jsonrpc.Message{}, errors.New("answer what the server asked: " + err.Error())
				}
			}
		}
	}
	if isStream(resp) {
		stream := newEvents(resp.Body)
		return next(func() ([]byte, error) {
			for {
				if e, err := stream.next(); err != nil || len(e.data) > 0 {
					return e.data, err
				}
			}
		})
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

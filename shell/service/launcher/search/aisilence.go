package search

import (
	"context"
	"io"
	"net/http"
	"time"
)

// heardBody is the body of an answer whose request fails once nothing of it
// came for limit.
type heardBody struct {
	io.ReadCloser
	ctx    context.Context
	cancel context.CancelCauseFunc
	limit  time.Duration
	timer  *time.Timer
}

// doHeard does req, which fails with context.DeadlineExceeded once the server
// is silent for limit, before its answer or within it.
func doHeard(client *http.Client, req *http.Request, limit time.Duration) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(req.Context())
	timer := time.AfterFunc(limit, func() { cancel(context.DeadlineExceeded) })
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		err = causeOf(ctx, err)
		timer.Stop()
		cancel(nil)
		return nil, err
	}
	resp.Body = &heardBody{ReadCloser: resp.Body, ctx: ctx, cancel: cancel, limit: limit, timer: timer}
	return resp, nil
}

func (b *heardBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && err != io.EOF {
		return n, causeOf(b.ctx, err)
	}
	b.timer.Reset(b.limit)
	return n, err
}

func (b *heardBody) Close() error {
	b.timer.Stop()
	b.cancel(nil)
	return b.ReadCloser.Close()
}

// causeOf is why ctx was cancelled, or err when it was not.
func causeOf(ctx context.Context, err error) error {
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return err
}

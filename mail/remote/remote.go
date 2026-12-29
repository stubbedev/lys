package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/publicnet"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/mailapi"
)

const (
	Timeout      = 20 * time.Second
	workers      = 4
	maxRedirects = 3
)

var ErrNotPicture = errors.New("not a picture")

type Fetcher struct {
	client *http.Client
}

func New(allow publicnet.Policy) *Fetcher {
	dialer := &net.Dialer{Timeout: Timeout, Control: publicnet.Control(allow)}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   Timeout,
		ResponseHeaderTimeout: Timeout,
		MaxIdleConns:          workers,
		IdleConnTimeout:       time.Minute,
	}
	return &Fetcher{client: &http.Client{
		Transport: transport,
		Timeout:   Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("more than %d redirects", maxRedirects)
			}
			_, err := body.RemoteURL(req.URL.String())
			return err
		},
	}}
}

func (f *Fetcher) Close() { f.client.CloseIdleConnections() }

func (f *Fetcher) one(ctx context.Context, raw string) (body.Resource, error) {
	u, err := body.RemoteURL(raw)
	if err != nil {
		return body.Resource{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return body.Resource{}, fmt.Errorf("fetch %s: %w", raw, err)
	}
	req.Header.Set("User-Agent", mailapi.Program)
	req.Header.Set("Accept", mediatype.AnyImage)
	resp, err := f.client.Do(req)
	if err != nil {
		return body.Resource{}, fmt.Errorf("fetch %s: %w", raw, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return body.Resource{}, fmt.Errorf("fetch %s: %s", raw, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, body.MaxResource+1))
	if err != nil {
		return body.Resource{}, fmt.Errorf("fetch %s: %w", raw, err)
	}
	if len(data) > body.MaxResource {
		return body.Resource{}, fmt.Errorf("fetch %s: %w: past %d bytes", raw, body.ErrTooLarge, body.MaxResource)
	}
	kind, ok := filemagic.Picture(data)
	if !ok {
		return body.Resource{}, fmt.Errorf("fetch %s: %w: it reads as %s", raw, ErrNotPicture, http.DetectContentType(data))
	}
	return body.Resource{URL: raw, Type: kind, Data: data}, nil
}

func (f *Fetcher) Fetch(ctx context.Context, urls []string) ([]body.Resource, error) {
	if len(urls) > body.MaxRemote {
		return nil, fmt.Errorf("fetch %d remote resources, past %d", len(urls), body.MaxRemote)
	}
	got := make([]body.Resource, len(urls))
	errs := make([]error, len(urls))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, len(urls)) {
		wg.Go(func() {
			for i := range next {
				got[i], errs[i] = f.one(ctx, urls[i])
			}
		})
	}
	for i := range urls {
		next <- i
	}
	close(next)
	wg.Wait()
	out := make([]body.Resource, 0, len(urls))
	total := 0
	for i, r := range got {
		if errs[i] != nil {
			continue
		}
		if total+len(r.Data) > body.MaxResources {
			errs[i] = fmt.Errorf("fetch %s: %w: the resources pass %d bytes", r.URL, body.ErrTooLarge, body.MaxResources)
			continue
		}
		total += len(r.Data)
		out = append(out, r)
	}
	return out, errors.Join(errs...)
}

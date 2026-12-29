package dav

import (
	"context"
	"io"
	"net/http"
	"net/url"
)

// Validators are what a server names the version of a file by, "" for what it
// does not say: its ETag and the date it was last modified.
type Validators struct{ ETag, Modified string }

const (
	headerModified      = "Last-Modified"
	headerModifiedSince = "If-Modified-Since"
)

// Download is a file as a server has it. Data is nil for one that is still at
// the version that was named.
type Download struct {
	Validators
	Data []byte
}

// Download reads the file at u, whatever server it is on, unless it is still at
// the version of known; the zero Validators name none.
func (c *Client) Download(ctx context.Context, u *url.URL, known Validators) (Download, error) {
	r := Request{Method: http.MethodGet, URL: u, Header: http.Header{}, Accept: []int{http.StatusOK}}
	if known != (Validators{}) {
		r.Accept = append(r.Accept, http.StatusNotModified)
	}
	if known.ETag != "" {
		r.Header.Set(HeaderIfNoneMatch, known.ETag)
	}
	if known.Modified != "" {
		r.Header.Set(headerModifiedSince, known.Modified)
	}
	out := Download{Validators: known}
	err := c.Exchange(ctx, r, func(resp *http.Response) error {
		if resp.StatusCode == http.StatusNotModified {
			return nil
		}
		out.Validators = Validators{ETag: resp.Header.Get(HeaderETag), Modified: resp.Header.Get(headerModified)}
		var err error
		out.Data, err = io.ReadAll(resp.Body)
		return err
	})
	return out, err
}

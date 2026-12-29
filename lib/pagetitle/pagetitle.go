// Package pagetitle asks a page of the web for its title.
package pagetitle

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"

	"github.com/stubbedev/lys/lib/mediatype"
)

// maxHead is how much of a page is read to find its title in.
const maxHead = 1 << 20

// ErrNone is a page without a title, or an address of something else.
var ErrNone = errors.New("no title")

// Of is the title of the page at an http or https address, on one line.
func Of(ctx context.Context, client *http.Client, address string) (title string, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("read the title of %s: %w", address, err)
		}
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", mediatype.HTML)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New(resp.Status)
	}
	kind := resp.Header.Get("Content-Type")
	if base, _, _ := strings.Cut(kind, ";"); !strings.EqualFold(strings.TrimSpace(base), mediatype.HTML) {
		return "", fmt.Errorf("%q: %w", kind, ErrNone)
	}
	page, err := charset.NewReader(io.LimitReader(resp.Body, maxHead), kind)
	if errors.Is(err, io.EOF) {
		return "", ErrNone
	}
	if err != nil {
		return "", err
	}
	return first(page)
}

// first is the title in the head of page.
func first(page io.Reader) (string, error) {
	z := html.NewTokenizer(page)
	for {
		switch z.Next() {
		case html.ErrorToken:
			if err := z.Err(); !errors.Is(err, io.EOF) {
				return "", err
			}
			return "", ErrNone
		case html.StartTagToken:
			name, _ := z.TagName()
			switch atom.Lookup(name) {
			case atom.Body:
				return "", ErrNone
			case atom.Title:
				z.Next()
				if title := strings.Join(strings.Fields(string(z.Text())), " "); title != "" {
					return title, nil
				}
				return "", ErrNone
			}
		}
	}
}

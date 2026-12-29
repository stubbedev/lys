package source

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/urischeme"
)

// Web is a calendar at an address, one file of all its events, that somebody
// else changes.
type Web struct {
	another
	url    *url.URL
	client *dav.Client
}

// ParseAddress reads the address of a calendar to subscribe to: that of a web
// page, or of webcal:, which is asked for over HTTPS.
func ParseAddress(typed string) (*url.URL, error) {
	typed = strings.TrimSpace(typed)
	if rest, ok := urischeme.Cut(typed, urischeme.Webcal); ok {
		typed = urischeme.HTTPS + rest
	}
	u, err := url.Parse(typed)
	if err != nil {
		return nil, fmt.Errorf("the address of a calendar: %w", err)
	}
	if u.Host == "" || u.Scheme+"://" != urischeme.HTTP && u.Scheme+"://" != urischeme.HTTPS {
		return nil, fmt.Errorf("the address of a calendar: %q is none on the web", typed)
	}
	return u, nil
}

// NewWeb is the calendar at u, read through sender. A name and a password in u
// sign in to its server.
func NewWeb(u *url.URL, sender *http.Client) (Web, error) {
	bare := *u
	bare.User = nil
	cfg := dav.Config{URL: &bare, HTTP: sender, Limits: dav.DefaultLimits}
	if u.User != nil {
		password, _ := u.User.Password()
		cfg.Auth = &dav.Basic{Username: u.User.Username(), Password: func(context.Context) ([]byte, error) { return []byte(password), nil }}
	}
	client, err := dav.New(cfg)
	if err != nil {
		return Web{}, fmt.Errorf("the calendar at %s: %w", u.Host, err)
	}
	return Web{another: another{"the calendar at " + u.Host}, url: &bare, client: client}, nil
}

// A token is what names the version of the file, its ETag and the date it was
// changed, parted by a line's end.
const parted = "\n"

func tokenOf(v dav.Validators) itemsync.Token { return itemsync.Token(v.ETag + parted + v.Modified) }

func validatorsOf(t itemsync.Token) dav.Validators {
	tag, modified, _ := strings.Cut(string(t), parted)
	return dav.Validators{ETag: tag, Modified: modified}
}

// Changes implements itemsync.Remote.
func (w Web) Changes(ctx context.Context, since itemsync.Token) (itemsync.Changes, error) {
	file, err := w.client.Download(ctx, w.url, validatorsOf(since))
	if err != nil {
		return itemsync.Changes{}, fmt.Errorf("read the calendar at %s: %w", w.url.Host, err)
	}
	if file.Data == nil {
		return itemsync.Changes{Next: since}, nil
	}
	read, err := ical.Read(file.Data, time.UTC)
	if err != nil {
		return itemsync.Changes{}, fmt.Errorf("read the calendar at %s: %w", w.url.Host, err)
	}
	return whole(read, tokenOf(file.Validators)), nil
}

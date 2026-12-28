package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
)

// Web is a calendar at an address, one file of all its events, that somebody
// else changes.
type Web struct {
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
	return Web{url: &bare, client: client}, nil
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
	out := itemsync.Changes{Complete: true, Next: tokenOf(file.Validators)}
	for _, part := range read.Apart() {
		text := string(part.Encode())
		sum := sha256.Sum256([]byte(text))
		out.Changed = append(out.Changed, itemsync.Change{
			Ref: itemsync.Ref(part.Entries()[0].UID), ETag: itemsync.ETag(hex.EncodeToString(sum[:])),
			Content: &itemsync.Content{Type: mediatype.Calendar, Data: text},
		})
	}
	return out, nil
}

// Fetch implements itemsync.Remote; Changes gives every item whole.
func (Web) Fetch(context.Context, []itemsync.Ref) ([]itemsync.Item, error) { return nil, nil }

// Find implements itemsync.Remote.
func (Web) Find(context.Context, itemsync.Name) (*itemsync.Item, error) { return nil, nil }

func (w Web) refused() error {
	return fmt.Errorf("%w: the calendar at %s is another's", itemsync.ErrRefused, w.url.Host)
}

// Create implements itemsync.Remote.
func (w Web) Create(context.Context, itemsync.Name, itemsync.Content) (itemsync.Item, error) {
	return itemsync.Item{}, w.refused()
}

// Replace implements itemsync.Remote.
func (w Web) Replace(context.Context, itemsync.Stamp, itemsync.Content) (itemsync.Item, error) {
	return itemsync.Item{}, w.refused()
}

// Delete implements itemsync.Remote.
func (w Web) Delete(context.Context, itemsync.Stamp) error { return w.refused() }

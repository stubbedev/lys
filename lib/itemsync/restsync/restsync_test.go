package restsync_test

import (
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
)

func TestWhatAnAnswerMeans(t *testing.T) {
	const tooMuch = `{"error": {"errors": [{"reason": "rateLimitExceeded"}]}}`
	const notYours = `{"error": {"errors": [{"reason": "forbidden"}]}}`
	for _, tc := range []struct {
		code       int
		wait, body string
		// want is what it means besides what the server said.
		want error
	}{
		{http.StatusForbidden, "", "", itemsync.ErrRefused},
		{http.StatusForbidden, "", notYours, itemsync.ErrRefused},
		{http.StatusForbidden, "", tooMuch, nil},
		{http.StatusForbidden, "7", "", nil},
		{http.StatusBadRequest, "", "", itemsync.ErrRefused},
		{http.StatusConflict, "", "", itemsync.ErrRefused},
		{http.StatusPreconditionFailed, "", "", itemsync.ErrConflict},
		{http.StatusNotFound, "", "", itemsync.ErrGone},
		{http.StatusGone, "", "", itemsync.ErrGone},
		{http.StatusUnauthorized, "", "", nil},
		{http.StatusTooManyRequests, "", "", nil},
		{http.StatusServiceUnavailable, "", "", nil},
	} {
		said := dav.Refusal(http.MethodGet, &url.URL{Path: "/"}, tc.code, http.Header{"Retry-After": {tc.wait}}, []byte(tc.body))
		got := restsync.Meaning(said)
		if !errors.Is(got, said) {
			t.Errorf("%d %s: %v does not say what the server did", tc.code, tc.body, got)
		}
		for _, one := range []error{itemsync.ErrRefused, itemsync.ErrConflict, itemsync.ErrGone} {
			if errors.Is(got, one) != errors.Is(tc.want, one) {
				t.Errorf("%d, to wait %q, %s: %v, want %v", tc.code, tc.wait, tc.body, got, tc.want)
			}
		}
	}
	if err := restsync.Meaning(nil); err != nil {
		t.Errorf("no failure means %v", err)
	}
}

func TestHowFarChangesWereRead(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	was := restsync.Look{Through: at, From: "a b"}
	if got, ok := restsync.ParseLook(was.Token()); !ok || !got.Through.Equal(at) || got.From != was.From {
		t.Errorf("read back as %+v, %v", got, ok)
	}
	for _, none := range []itemsync.Token{"", "1800000000", "x y"} {
		if _, ok := restsync.ParseLook(none); ok {
			t.Errorf("%q was read", none)
		}
	}
	for after, want := range map[time.Duration]bool{0: false, 23 * time.Hour: false, restsync.LooksThrough: true, -time.Minute: true} {
		if got := was.Stale(at.Add(after)); got != want {
			t.Errorf("stale %v after: %v", after, got)
		}
	}
}

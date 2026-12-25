package clipboard

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
)

func newest(c *Clipboard, limit int) []string {
	snap := c.Newest(limit)
	defer snap.Release()
	var out []string
	for _, e := range snap.Entries() {
		out = append(out, e.Preview(LineMax))
	}
	return out
}

func TestTheNewestAreListedByAgeWhateverIsPinned(t *testing.T) {
	c, dev := session(t, t.TempDir(), false)
	for _, data := range []string{"one", "two", "three"} {
		copyIn(dev, mediatype.UTF8Text, data)
	}
	if err := c.Pin(idOf(t, c, "one")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		limit int
		want  []string
	}{
		{0, nil},
		{2, []string{"three", "two"}},
		{3, []string{"three", "two", "one"}},
		{9, []string{"three", "two", "one"}},
	} {
		if got := newest(c, tc.limit); !slices.Equal(got, tc.want) {
			t.Errorf("the newest %d = %q, want %q", tc.limit, got, tc.want)
		}
	}
	if got := labels(c); !slices.Equal(got, []string{"one", "three", "two"}) {
		t.Errorf("the launcher's list = %q, want the pinned one first", got)
	}
}

func TestAPreviewIsOneLine(t *testing.T) {
	h := defaultHistory(t)
	for _, tc := range []struct{ mime, data, want string }{
		{mediatype.UTF8Text, " two\n\tlines ", "two lines"},
		{mediatype.UTF8Text, "0123456789 longer", "012345678…"},
		{URIListMime, "file:///a%20b\nfile:///c", "/a b, /c"},
		{URIListMime, "file:///a%0Ab", "/a b"},
		{mediatype.PNG, "\x89PNG", ""},
		{mediatype.PDF, "%PDF", ""},
	} {
		push(t, h, tc.mime, []byte(tc.data))
		snap := h.Newest(1)
		if got := snap.Entries()[0].Preview(10); got != tc.want {
			t.Errorf("%s %q previews as %q, want %q", tc.mime, tc.data, got, tc.want)
		}
		snap.Release()
	}
}

// Every change of the entries ticks, whether or not a saver takes the ticks
// too, and what is not remembered neither ticks nor counts.
func TestEveryChangeTicks(t *testing.T) {
	for _, persist := range []bool{false, true} {
		c, dev := session(t, t.TempDir(), persist)
		ticks, stop := c.Changes()
		defer stop()
		for _, step := range []struct {
			what  string
			do    func()
			ticks int
			left  int
		}{
			{"a copy", func() { copyIn(dev, mediatype.UTF8Text, "one") }, 1, 1},
			{"a secret", func() {
				if _, err := c.Put(SecretContent("hunter2")); err != nil {
					t.Error(err)
				}
				dev.announce(&fakeOffer{mimes: []string{mediatype.UTF8Text, SensitiveMimes[0]}})
			}, 0, 1},
			{"another copy", func() { copyIn(dev, mediatype.UTF8Text, "two") }, 1, 2},
			{"forgetting one", func() { c.Forget(idOf(t, c, "one")) }, 1, 1},
			{"clearing", c.ClearUnpinned, 1, 0},
		} {
			step.do()
			if got := len(ticks); got != step.ticks || c.Len() != step.left {
				t.Errorf("persisting %t: after %s %d ticks and %d entries, want %d and %d", persist, step.what, got, c.Len(), step.ticks, step.left)
			}
			for len(ticks) > 0 {
				<-ticks
			}
		}
		c.Close()
		if _, open := <-ticks; open {
			t.Error("the ticks outlive the clipboard")
		}
	}
}

func TestAClaimAnswersOnceTheEntryIsOnTheClipboard(t *testing.T) {
	refused, gone := errors.New("no seat"), errors.New("the device is gone")
	for _, tc := range []struct {
		name   string
		setup  func(c *Clipboard, dev *fakeDevice, cancel func(), id *uint64)
		want   error
		claims int
	}{
		{"claimed", func(c *Clipboard, dev *fakeDevice, _ func(), _ *uint64) {
			c.invoke = func(fn func()) {
				fn()
				dev.sync()
			}
		}, nil, 1},
		{"no answer from the compositor", func(c *Clipboard, _ *fakeDevice, cancel func(), _ *uint64) {
			c.invoke = func(fn func()) {
				fn()
				cancel()
			}
		}, context.Canceled, 1},
		{"the device gone after it", func(_ *Clipboard, dev *fakeDevice, _ func(), _ *uint64) { dev.syncErr = gone }, gone, 1},
		{"refused by the compositor", func(_ *Clipboard, dev *fakeDevice, _ func(), _ *uint64) { dev.claimErr = refused }, refused, 0},
		{"gone", func(_ *Clipboard, _ *fakeDevice, _ func(), id *uint64) { *id = 99 }, ErrEntryGone, 0},
		{"the loop ended", func(c *Clipboard, _ *fakeDevice, cancel func(), _ *uint64) { c.invoke = func(func()) { cancel() } }, context.Canceled, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, dev := session(t, t.TempDir(), false)
			copyIn(dev, mediatype.PNG, "\x89PNG")
			id := idOf(t, c, "\x89PNG")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			invoke := c.invoke
			tc.setup(c, dev, cancel, &id)
			err := c.Claim(ctx, id)
			if !errors.Is(err, tc.want) || (err == nil) != (tc.want == nil) {
				t.Fatalf("claim: %v, want %v", err, tc.want)
			}
			if len(dev.claims) != tc.claims {
				t.Fatalf("%d claims, want %d", len(dev.claims), tc.claims)
			}
			if tc.want == nil {
				if got := dev.claims[0].paste(t, mediatype.PNG); got != "\x89PNG" || dev.claims[0].sel != app.SelectionClipboard {
					t.Errorf("the claim pastes %q", got)
				}
			}
			c.invoke = invoke
			if errors.Is(tc.want, context.Canceled) && tc.claims == 0 {
				c.history.entries[0].p.release()
			}
		})
	}
}

// An entry is written out from where it is held, without a copy, and stays
// readable while it is, whatever happens to it meanwhile.
func TestAnOpenedEntryIsWrittenWithoutACopy(t *testing.T) {
	c, _ := newTestClipboard(t, nil)
	data := strings.Repeat("x", 1<<20)
	if _, err := c.Put(transfer.Bytes(mediatype.PNG, []byte(data))); err != nil {
		t.Fatal(err)
	}
	id := ids(c)[0]
	got := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			write, err := c.Open(id)
			if err != nil {
				b.Fatal(err)
			}
			if err := write(io.Discard); err != nil {
				b.Fatal(err)
			}
		}
	})
	if got.AllocedBytesPerOp() > 1024 {
		t.Errorf("reading %d bytes out allocates %d", len(data), got.AllocedBytesPerOp())
	}

	write, err := c.Open(id)
	if err != nil {
		t.Fatal(err)
	}
	c.Forget(id)
	var out strings.Builder
	if err := write(&out); err != nil || out.String() != data {
		t.Errorf("%d bytes of an entry forgotten meanwhile, %v", out.Len(), err)
	}
	if n := live(c.history); n != 0 {
		t.Errorf("%d allocations left once it was written", n)
	}
	if _, err := c.Open(id); !errors.Is(err, ErrEntryGone) {
		t.Errorf("opening it again: %v, want ErrEntryGone", err)
	}
}

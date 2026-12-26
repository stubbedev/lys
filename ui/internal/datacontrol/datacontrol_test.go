package datacontrol

import (
	"bytes"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/ui/internal/xfer"
)

// fakeManager records the sources the core creates.
type fakeManager struct {
	sources []*fakeSource
}

func (m *fakeManager) createSource(eventSink) wireSource {
	s := &fakeSource{}
	m.sources = append(m.sources, s)
	return s
}

// fakeDevice records set_selection / set_primary_selection requests;
// a nil entry is a clear.
type fakeDevice struct {
	selections []wireSource
	primaries  []wireSource
	destroyed  bool
}

// fakeConnection holds back the syncs asked for; err is the failure that
// ended it.
type fakeConnection struct {
	syncs []func()
	err   error
}

func (c *fakeConnection) AfterSync(fn func()) error {
	c.syncs = append(c.syncs, fn)
	return c.err
}

func (c *fakeConnection) SendErr() error { return c.err }

func (d *fakeDevice) setSelection(s wireSource) {
	d.selections = append(d.selections, s)
}

func (d *fakeDevice) setPrimarySelection(s wireSource) {
	d.primaries = append(d.primaries, s)
}

func (d *fakeDevice) destroy() {
	d.destroyed = true
}

type fakeSource struct {
	offered   []string
	destroyed bool
}

func (s *fakeSource) offer(m string) {
	s.offered = append(s.offered, m)
}

func (s *fakeSource) destroy() {
	s.destroyed = true
}

// fakeOffer plays the selection owner: receive hands the dup'ed write
// end to write, which streams the payload on its own goroutine.
type fakeOffer struct {
	received  []string
	destroyed bool
	write     func(w *os.File)
}

func (o *fakeOffer) receive(mime string, fd uintptr) {
	o.received = append(o.received, mime)
	dup, err := syscall.Dup(int(fd))
	if err != nil {
		panic(err)
	}
	w := os.NewFile(uintptr(dup), "fake-owner")
	if o.write == nil {
		_ = w.Close()
		return
	}
	go o.write(w)
}

func (o *fakeOffer) destroy() {
	o.destroyed = true
}

// newTestDevice builds a core over fakes; invoke runs inline on the
// reading goroutine, so tests synchronize through channels.
func newTestDevice(carried selectionSet) (*Device, *fakeManager, *fakeDevice) {
	return newConnectedDevice(carried, &fakeConnection{})
}

func newConnectedDevice(carried selectionSet, conn *fakeConnection) (*Device, *fakeManager, *fakeDevice) {
	mgr := &fakeManager{}
	dev := &fakeDevice{}
	d := newDevice(binding{proto: ProtocolExt, carried: carried, mgr: mgr}, func(fn func()) { fn() }, conn)
	d.dev = dev
	return d, mgr, dev
}

// announce plays the compositor introducing an offer with mimes and
// naming it sel's content.
func announce(d *Device, sel Selection, o *fakeOffer, mimes ...string) {
	d.dataOffer(o)
	for _, m := range mimes {
		d.offerMime(o, m)
	}
	d.selection(sel, o)
}

func textSource(payload string, mimes ...string) Source {
	return Source{Mimes: mimes, Data: func(string) []byte { return []byte(payload) }}
}

func TestSelectionCarriesTheOwnersMimesInOrder(t *testing.T) {
	d, _, _ := newTestDevice(setOf(Clipboard, Primary))
	var got []*Offer
	var sels []Selection
	d.OnSelection(func(sel Selection, o *Offer) {
		sels = append(sels, sel)
		got = append(got, o)
	})

	announce(d, Clipboard, &fakeOffer{}, mediatype.URIList, mediatype.Text, mediatype.URIList, mediatype.PNG)

	if len(got) != 1 || sels[0] != Clipboard {
		t.Fatalf("handler calls = %v", sels)
	}
	want := []string{mediatype.URIList, mediatype.Text, mediatype.PNG}
	if m := got[0].Mimes(); !slices.Equal(m, want) {
		t.Fatalf("mimes = %v, want %v (owner order, deduplicated)", m, want)
	}
	if d.Offer(Clipboard) != got[0] || d.Offer(Primary) != nil {
		t.Fatal("current offers do not track the selection event")
	}
	if got[0].Own() || !got[0].Live() || got[0].Selection() != Clipboard {
		t.Fatal("a foreign offer must be live, not own, and name its selection")
	}
}

func TestTheTwoSelectionsStayIndependent(t *testing.T) {
	d, _, _ := newTestDevice(setOf(Clipboard, Primary))
	clip, prim := &fakeOffer{}, &fakeOffer{}

	announce(d, Clipboard, clip, mediatype.Text)
	announce(d, Primary, prim, mediatype.X11UTF8Text)

	if !d.Offer(Clipboard).Has(mediatype.Text) || d.Offer(Clipboard).Has(mediatype.X11UTF8Text) {
		t.Fatal("clipboard offer picked up the primary's mimes")
	}
	if !d.Offer(Primary).Has(mediatype.X11UTF8Text) {
		t.Fatal("primary offer lost its mime")
	}
	if clip.destroyed {
		t.Fatal("a primary change destroyed the clipboard offer")
	}
}

func TestReplacedAndOrphanedOffersAreDestroyed(t *testing.T) {
	d, _, _ := newTestDevice(setOf(Clipboard, Primary))
	first, orphan, second := &fakeOffer{}, &fakeOffer{}, &fakeOffer{}

	announce(d, Clipboard, first, mediatype.Text)
	old := d.Offer(Clipboard)
	d.dataOffer(orphan)
	announce(d, Clipboard, second, mediatype.Text)

	if !first.destroyed || !orphan.destroyed {
		t.Fatalf("replaced destroyed=%v orphan destroyed=%v", first.destroyed, orphan.destroyed)
	}
	if second.destroyed {
		t.Fatal("the current offer was destroyed")
	}
	if old.Live() {
		t.Fatal("a replaced offer still reads as live")
	}
	if _, err := old.Receive(mediatype.Text); !errors.Is(err, ErrStaleOffer) {
		t.Fatalf("stale receive err = %v, want ErrStaleOffer", err)
	}
}

func TestAClearedSelectionReportsNil(t *testing.T) {
	d, _, _ := newTestDevice(setOf(Clipboard, Primary))
	announce(d, Clipboard, &fakeOffer{}, mediatype.Text)
	var cleared bool
	d.OnSelection(func(sel Selection, o *Offer) { cleared = sel == Clipboard && o == nil })

	d.selection(Clipboard, nil)

	if !cleared || d.Offer(Clipboard) != nil {
		t.Fatal("clearing the selection was not reported as a nil offer")
	}
}

func TestRemovedHandlersStopFiring(t *testing.T) {
	d, _, _ := newTestDevice(setOf(Clipboard, Primary))
	calls := 0
	remove := d.OnSelection(func(Selection, *Offer) { calls++ })

	announce(d, Clipboard, &fakeOffer{}, mediatype.Text)
	remove()
	announce(d, Clipboard, &fakeOffer{}, mediatype.Text)

	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

// readSync runs Offer.Read and waits for its done.
func readSync(t *testing.T, o *Offer, mime string, limit int64) ([]byte, error) {
	t.Helper()
	type result struct {
		data []byte
		err  error
	}
	ch := make(chan result, 1)
	if err := o.Read(mime, limit, func(b []byte, err error) { ch <- result{b, err} }); err != nil {
		t.Fatalf("Read: %v", err)
	}
	r := waittest.For(t, ch, "the Read's result")
	return r.data, r.err
}

func writer(payload []byte) func(*os.File) {
	return func(w *os.File) {
		_, _ = w.Write(payload)
		_ = w.Close()
	}
}

func TestReadDeliversTheOwnersBytesUnderTheAskedMime(t *testing.T) {
	d, _, _ := newTestDevice(setOf(Clipboard, Primary))
	owner := &fakeOffer{write: writer([]byte("\x89PNG data"))}
	announce(d, Clipboard, owner, mediatype.Text, mediatype.PNG)

	data, err := readSync(t, d.Offer(Clipboard), mediatype.PNG, 1<<20)
	if err != nil || string(data) != "\x89PNG data" {
		t.Fatalf("read = %q, %v", data, err)
	}
	if !slices.Equal(owner.received, []string{mediatype.PNG}) {
		t.Fatalf("receive requests = %v", owner.received)
	}
}

func TestReadRefusesAnOversizedPayloadWhole(t *testing.T) {
	d, _, _ := newTestDevice(setOf(Clipboard, Primary))
	announce(d, Clipboard, &fakeOffer{write: writer(make([]byte, 64))}, mediatype.Text)

	data, err := readSync(t, d.Offer(Clipboard), mediatype.Text, 16)
	if !errors.Is(err, xfer.ErrTooLarge) || data != nil {
		t.Fatalf("read = %d bytes, %v; want nothing and ErrTooLarge", len(data), err)
	}

	// Exactly at the limit is fine.
	announce(d, Clipboard, &fakeOffer{write: writer(make([]byte, 16))}, mediatype.Text)
	data, err = readSync(t, d.Offer(Clipboard), mediatype.Text, 16)
	if err != nil || len(data) != 16 {
		t.Fatalf("read at the limit = %d bytes, %v", len(data), err)
	}
}

func TestReadCutsOffAStalledOwner(t *testing.T) {
	d, _, _ := newTestDevice(setOf(Clipboard, Primary))
	d.timeout = 50 * time.Millisecond
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	announce(d, Clipboard, &fakeOffer{write: func(w *os.File) {
		<-release
		_ = w.Close()
	}}, mediatype.Text)

	_, err := readSync(t, d.Offer(Clipboard), mediatype.Text, 1024)
	if !errors.Is(err, xfer.ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
}

func TestReadRejectsWhatCannotBeNegotiated(t *testing.T) {
	d, _, _ := newTestDevice(setOf(Clipboard, Primary))
	owner := &fakeOffer{}
	announce(d, Clipboard, owner, mediatype.Text)
	o := d.Offer(Clipboard)
	done := func([]byte, error) { t.Error("done must not run for a rejected read") }

	if err := o.Read(mediatype.PNG, 1024, done); !errors.Is(err, ErrMimeNotOffered) {
		t.Fatalf("unoffered mime err = %v", err)
	}
	if err := o.Read(mediatype.Text, 0, done); err == nil {
		t.Fatal("a zero limit was accepted")
	}
	if err := o.Read(mediatype.Text, 1024, nil); err == nil {
		t.Fatal("a nil done was accepted")
	}
	if len(owner.received) != 0 {
		t.Fatalf("rejected reads still asked the owner: %v", owner.received)
	}
}

func TestSetSelectionOffersTheSourceInOrder(t *testing.T) {
	d, mgr, dev := newTestDevice(setOf(Clipboard, Primary))

	c, err := d.SetSelection(Clipboard, textSource("hi", mediatype.UTF8Text, "STRING"))
	if err != nil {
		t.Fatal(err)
	}
	if len(mgr.sources) != 1 || !slices.Equal(mgr.sources[0].offered, []string{mediatype.UTF8Text, "STRING"}) {
		t.Fatalf("offered = %+v", mgr.sources)
	}
	if len(dev.selections) != 1 || dev.selections[0] != mgr.sources[0] || len(dev.primaries) != 0 {
		t.Fatal("the source was not set as the regular selection")
	}
	if !c.Live() || c.Selection() != Clipboard {
		t.Fatal("a fresh claim is not live")
	}

	if _, err := d.SetSelection(Primary, textSource("hi", mediatype.Text)); err != nil {
		t.Fatal(err)
	}
	if len(dev.primaries) != 1 {
		t.Fatal("a primary claim did not use set_primary_selection")
	}
}

func TestSetSelectionRejectsInvalidSources(t *testing.T) {
	d, mgr, _ := newTestDevice(setOf(Clipboard, Primary))
	cases := map[string]Source{
		"no mimes":   textSource("x"),
		"empty mime": textSource("x", mediatype.Text, ""),
		"duplicate":  textSource("x", mediatype.Text, mediatype.Text),
		"no data":    {Mimes: []string{mediatype.Text}},
		"both ways": {
			Mimes: []string{mediatype.Text},
			Data:  func(string) []byte { return nil },
			Send:  func(_ string, w io.WriteCloser) { _ = w.Close() },
		},
		"send and pass": {
			Mimes: []string{mediatype.Text},
			Send:  func(_ string, w io.WriteCloser) { _ = w.Close() },
			Pass:  func(_ string, f *os.File) { _ = f.Close() },
		},
		"data and pass": {
			Mimes: []string{mediatype.Text},
			Data:  func(string) []byte { return nil },
			Pass:  func(_ string, f *os.File) { _ = f.Close() },
		},
	}
	for name, src := range cases {
		if _, err := d.SetSelection(Clipboard, src); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := d.SetSelection(Selection(9), textSource("x", mediatype.Text)); err == nil {
		t.Error("an unknown selection was accepted")
	}
	if len(mgr.sources) != 0 {
		t.Fatalf("invalid sources still created %d wire sources", len(mgr.sources))
	}
}

func TestPrimaryNeedsAProtocolThatCarriesIt(t *testing.T) {
	d, mgr, dev := newTestDevice(setOf(Clipboard))

	if d.PrimaryAvailable() {
		t.Fatal("PrimaryAvailable on a device without it")
	}
	if _, err := d.SetSelection(Primary, textSource("x", mediatype.Text)); !errors.Is(err, ErrPrimaryUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if err := d.ClearSelection(Primary); !errors.Is(err, ErrPrimaryUnavailable) {
		t.Fatalf("clear err = %v", err)
	}
	if len(mgr.sources) != 0 || len(dev.primaries) != 0 {
		t.Fatal("a refused primary claim still reached the wire")
	}
	// The regular selection is unaffected.
	if _, err := d.SetSelection(Clipboard, textSource("x", mediatype.Text)); err != nil {
		t.Fatal(err)
	}
}

func TestOurOwnClaimComesBackMarkedOwn(t *testing.T) {
	d, mgr, _ := newTestDevice(setOf(Clipboard, Primary))
	if _, err := d.SetSelection(Clipboard, textSource("x", mediatype.Text)); err != nil {
		t.Fatal(err)
	}

	announce(d, Clipboard, &fakeOffer{}, mediatype.Text)
	if !d.Offer(Clipboard).Own() {
		t.Fatal("our own claim's offer is not marked Own")
	}

	// Another client copies: our source is cancelled, then its offer
	// arrives — which is foreign.
	d.cancelled(mgr.sources[0])
	announce(d, Clipboard, &fakeOffer{}, mediatype.Text)
	if d.Offer(Clipboard).Own() {
		t.Fatal("a foreign offer after our cancel is marked Own")
	}
	if !mgr.sources[0].destroyed {
		t.Fatal("a cancelled source was not destroyed")
	}
}

func TestAPrimaryClaimDoesNotMarkClipboardOffersOwn(t *testing.T) {
	d, _, _ := newTestDevice(setOf(Clipboard, Primary))
	if _, err := d.SetSelection(Primary, textSource("x", mediatype.Text)); err != nil {
		t.Fatal(err)
	}

	announce(d, Clipboard, &fakeOffer{}, mediatype.Text)

	if d.Offer(Clipboard).Own() {
		t.Fatal("a primary claim leaked into the clipboard's Own")
	}
}

// sendSync plays a receiver asking for mime and returns what it got.
func sendSync(t *testing.T, d *Device, src wireSource, mime string) string {
	t.Helper()
	return string(fdtest.Receive(t, func(w uintptr) { d.send(src, mime, w, nil) }))
}

func TestAClaimServesItsPayloadPerMime(t *testing.T) {
	d, mgr, _ := newTestDevice(setOf(Clipboard, Primary))
	var asked []string
	_, err := d.SetSelection(Clipboard, Source{
		Mimes: []string{mediatype.Text, mediatype.HTML},
		Data: func(m string) []byte {
			asked = append(asked, m)
			return []byte("<" + m + ">")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	src := mgr.sources[0]

	if got := sendSync(t, d, src, mediatype.HTML); got != "<text/html>" {
		t.Fatalf("served %q", got)
	}
	// A mime the claim never offered gets EOF, not another payload.
	if got := sendSync(t, d, src, mediatype.PNG); got != "" {
		t.Fatalf("an unoffered mime was served %q", got)
	}
	if !slices.Equal(asked, []string{mediatype.HTML}) {
		t.Fatalf("Data asked for %v", asked)
	}

	// Once cancelled, a late request gets EOF too.
	d.cancelled(src)
	if got := sendSync(t, d, src, mediatype.Text); got != "" {
		t.Fatalf("a cancelled claim still served %q", got)
	}
}

func TestReplacingAClaimCancelsTheOldOne(t *testing.T) {
	d, mgr, _ := newTestDevice(setOf(Clipboard, Primary))
	first, err := d.SetSelection(Clipboard, textSource("a", mediatype.Text))
	if err != nil {
		t.Fatal(err)
	}
	cancelled := 0
	first.OnCancelled(func() { cancelled++ })

	second, err := d.SetSelection(Clipboard, textSource("b", mediatype.Text))
	if err != nil {
		t.Fatal(err)
	}

	if first.Live() || cancelled != 1 || !mgr.sources[0].destroyed {
		t.Fatalf("old claim live=%v cancelled=%d destroyed=%v", first.Live(), cancelled, mgr.sources[0].destroyed)
	}
	if !second.Live() || mgr.sources[1].destroyed {
		t.Fatal("the new claim is not live")
	}
	// A late cancel of the old source cannot touch the new claim.
	d.cancelled(mgr.sources[0])
	if !second.Live() || cancelled != 1 {
		t.Fatal("a late cancel of the replaced source leaked")
	}
	// OnCancelled on an ended claim runs at once.
	ran := false
	first.OnCancelled(func() { ran = true })
	if !ran {
		t.Fatal("OnCancelled on an ended claim did not run")
	}
}

func TestReleaseGivesUpQuietly(t *testing.T) {
	d, mgr, _ := newTestDevice(setOf(Clipboard, Primary))
	c, err := d.SetSelection(Clipboard, textSource("a", mediatype.Text))
	if err != nil {
		t.Fatal(err)
	}
	c.OnCancelled(func() { t.Error("Release ran OnCancelled") })

	c.Release()
	c.Release()

	if c.Live() || !mgr.sources[0].destroyed {
		t.Fatal("Release left the claim live")
	}
	announce(d, Clipboard, &fakeOffer{}, mediatype.Text)
	if d.Offer(Clipboard).Own() {
		t.Fatal("an offer after Release is marked Own")
	}
}

func TestClearSelectionSendsANullSource(t *testing.T) {
	d, _, dev := newTestDevice(setOf(Clipboard, Primary))
	c, err := d.SetSelection(Clipboard, textSource("a", mediatype.Text))
	if err != nil {
		t.Fatal(err)
	}

	if err := d.ClearSelection(Clipboard); err != nil {
		t.Fatal(err)
	}

	if last := dev.selections[len(dev.selections)-1]; last != nil {
		t.Fatalf("clear sent %v, want a null source", last)
	}
	if c.Live() {
		t.Fatal("clearing left our claim live")
	}
}

func TestFinishedRetiresEverything(t *testing.T) {
	d, _, dev := newTestDevice(setOf(Clipboard, Primary))
	announce(d, Clipboard, &fakeOffer{}, mediatype.Text)
	announce(d, Primary, &fakeOffer{}, mediatype.Text)
	c, err := d.SetSelection(Clipboard, textSource("a", mediatype.Text))
	if err != nil {
		t.Fatal(err)
	}
	cancelled := false
	c.OnCancelled(func() { cancelled = true })
	var cleared []Selection
	d.OnSelection(func(sel Selection, o *Offer) {
		if o == nil {
			cleared = append(cleared, sel)
		}
	})

	d.finish()

	if !slices.Equal(cleared, []Selection{Clipboard, Primary}) {
		t.Fatalf("cleared = %v", cleared)
	}
	if !cancelled || c.Live() || !dev.destroyed || !d.Finished() || d.PrimaryAvailable() {
		t.Fatal("finish left state behind")
	}
	if _, err := d.SetSelection(Clipboard, textSource("a", mediatype.Text)); !errors.Is(err, ErrFinished) {
		t.Fatalf("SetSelection after finish err = %v", err)
	}
}

func TestAnEndedConnectionFailsWhatIsAskedOfIt(t *testing.T) {
	conn := &fakeConnection{}
	d, mgr, _ := newConnectedDevice(setOf(Clipboard, Primary), conn)
	announce(d, Primary, &fakeOffer{}, mediatype.Text)
	conn.err = errors.New("backlog full")

	if c, err := d.SetSelection(Clipboard, textSource("a", mediatype.Text)); !errors.Is(err, conn.err) || c != nil {
		t.Errorf("SetSelection = %v, %v, want no claim and %v", c, err, conn.err)
	}
	if len(mgr.sources) != 1 || !mgr.sources[0].destroyed || len(d.sources) != 0 {
		t.Error("the failed claim kept its source")
	}
	if err := d.ClearSelection(Clipboard); !errors.Is(err, conn.err) {
		t.Errorf("ClearSelection = %v, want %v", err, conn.err)
	}
	if r, err := d.Offer(Primary).Receive(mediatype.Text); !errors.Is(err, conn.err) || r != nil {
		t.Errorf("Receive = %v, %v, want no file and %v", r, err, conn.err)
	}
}

func TestAMimeTypeTooLongForTheWireIsRefused(t *testing.T) {
	d, mgr, _ := newTestDevice(setOf(Clipboard))
	if _, err := d.SetSelection(Clipboard, textSource("a", strings.Repeat("m", wl.MaxString))); err != nil {
		t.Errorf("a mime type of the longest size: %v", err)
	}
	if _, err := d.SetSelection(Clipboard, textSource("a", strings.Repeat("m", wl.MaxString+1))); err == nil {
		t.Error("a mime type past the longest was offered")
	}
	if len(mgr.sources) != 1 {
		t.Errorf("%d sources created, want the refused one never made", len(mgr.sources))
	}
}

func TestNames(t *testing.T) {
	if Clipboard.String() != "clipboard" || Primary.String() != "primary" || Selection(7).String() != "Selection(7)" {
		t.Fatal("selection names")
	}
	if ProtocolExt.String() != "ext-data-control-v1" || ProtocolWlr.String() != "wlr-data-control-unstable-v1" {
		t.Fatal("protocol names")
	}
}

func TestASendSourceGetsTheReceiversPipe(t *testing.T) {
	d, mgr, _ := newTestDevice(setOf(Clipboard, Primary))
	var asked []string
	_, err := d.SetSelection(Clipboard, Source{
		Mimes: []string{mediatype.Text},
		Send: func(m string, w io.WriteCloser) {
			asked = append(asked, m)
			// Answered later, from elsewhere, as a bridge would.
			go func() {
				_, _ = w.Write([]byte("bridged"))
				_ = w.Close()
			}()
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := sendSync(t, d, mgr.sources[0], mediatype.Text); got != "bridged" {
		t.Fatalf("served %q", got)
	}
	// An unoffered mime never reaches Send.
	if got := sendSync(t, d, mgr.sources[0], mediatype.PNG); got != "" || len(asked) != 1 {
		t.Fatalf("unoffered mime served %q, Send asked %v", got, asked)
	}
}

func TestAPassSourceGetsTheRawPipe(t *testing.T) {
	d, mgr, _ := newTestDevice(setOf(Clipboard, Primary))
	var asked []string
	var blocking []bool
	_, err := d.SetSelection(Clipboard, Source{
		Mimes: []string{mediatype.Text},
		Pass: func(m string, pipe *os.File) {
			asked = append(asked, m)
			// Untouched: the descriptor another process gets is blocking,
			// as the compositor made it, not the deadline writer's.
			flags, err := unix.FcntlInt(pipe.Fd(), unix.F_GETFL, 0)
			blocking = append(blocking, err == nil && flags&unix.O_NONBLOCK == 0)
			_, _ = pipe.Write([]byte("passed"))
			_ = pipe.Close()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := sendSync(t, d, mgr.sources[0], mediatype.Text); got != "passed" {
		t.Fatalf("served %q", got)
	}
	if !slices.Equal(blocking, []bool{true}) {
		t.Errorf("the passed pipe was made non-blocking: %v", blocking)
	}
	// An unoffered mime never reaches Pass.
	if got := sendSync(t, d, mgr.sources[0], mediatype.PNG); got != "" || len(asked) != 1 {
		t.Fatalf("unoffered mime served %q, Pass asked %v", got, asked)
	}
}

// ReadTo streams the owner's bytes into a writer the caller owns, and
// over the cap leaves the first limit bytes there with ErrTooLarge.
func TestReadToStreamsIntoTheCallersWriter(t *testing.T) {
	d, _, _ := newTestDevice(setOf(Clipboard, Primary))
	readTo := func(limit int64, into *bytes.Buffer) (int64, error) {
		t.Helper()
		type result struct {
			n   int64
			err error
		}
		ch := make(chan result, 1)
		if err := d.Offer(Clipboard).ReadTo(mediatype.Text, limit, into, func(n int64, err error) { ch <- result{n, err} }); err != nil {
			t.Fatalf("ReadTo: %v", err)
		}
		r := waittest.For(t, ch, "the ReadTo's result")
		return r.n, r.err
	}
	announce(d, Clipboard, &fakeOffer{write: writer([]byte("hello world"))}, mediatype.Text)
	var into bytes.Buffer
	if n, err := readTo(64, &into); err != nil || n != 11 || into.String() != "hello world" {
		t.Errorf("read %d bytes %q (%v), want 11 bytes of hello world", n, into.String(), err)
	}

	announce(d, Clipboard, &fakeOffer{write: writer([]byte("0123456789abcdef"))}, mediatype.Text)
	into.Reset()
	if n, err := readTo(4, &into); !errors.Is(err, xfer.ErrTooLarge) || n != 4 || into.String() != "0123" {
		t.Errorf("an oversized read left %d bytes %q (%v), want the first 4 and ErrTooLarge", n, into.String(), err)
	}
	if err := d.Offer(Clipboard).ReadTo(mediatype.Text, 4, nil, func(int64, error) {}); err == nil {
		t.Error("ReadTo without a writer started a transfer")
	}
}

// Every send request's fd is closed, through either protocol's source
// and whichever way the claim answers: a payload served, a mime never
// offered, a claim cancelled, a Send or Pass source that closes what it
// is handed, and a source the device does not know.
func TestSendRequestsCloseTheirFds(t *testing.T) {
	d, mgr, _ := newTestDevice(setOf(Clipboard, Primary))
	var served []string
	request := func(send func(fd uintptr)) {
		t.Helper()
		served = append(served, string(fdtest.Receive(t, send)))
	}
	unknownExt, unknownWlr := extSource{sink: d}, wlrSource{sink: d}
	request(func(fd uintptr) {
		unknownExt.HandleDataControlSourceV1Send(wlr.DataControlSourceV1SendEvent{MimeType: mediatype.Text, Fd: fd})
	})
	before := fdtest.Own(t)
	const events = 16
	for range events {
		request(func(fd uintptr) {
			unknownExt.HandleDataControlSourceV1Send(wlr.DataControlSourceV1SendEvent{MimeType: mediatype.Text, Fd: fd})
		})
		request(func(fd uintptr) {
			unknownWlr.HandleZwlrDataControlSourceV1Send(wlr.ZwlrDataControlSourceV1SendEvent{MimeType: mediatype.Text, Fd: fd})
		})
	}
	for _, way := range []Source{
		textSource("data", mediatype.Text),
		{Mimes: []string{mediatype.Text}, Send: func(_ string, w io.WriteCloser) {
			_, _ = io.WriteString(w, "sent")
			_ = w.Close()
		}},
		{Mimes: []string{mediatype.Text}, Pass: func(_ string, pipe *os.File) {
			_, _ = io.WriteString(pipe, "passed")
			_ = pipe.Close()
		}},
	} {
		if _, err := d.SetSelection(Clipboard, way); err != nil {
			t.Fatal(err)
		}
		src := mgr.sources[len(mgr.sources)-1]
		for range events {
			request(func(fd uintptr) { d.send(src, mediatype.Text, fd, nil) })
			request(func(fd uintptr) { d.send(src, mediatype.PNG, fd, nil) })
		}
		d.cancelled(src)
		request(func(fd uintptr) { d.send(src, mediatype.Text, fd, nil) })
	}
	fdtest.RequireNoneBeyond(t, before, "answering send requests every way a claim does")
	for _, want := range []string{"data", "sent", "passed"} {
		if n := strings.Count(strings.Join(served, " "), want); n != events {
			t.Errorf("%q served %d times, want %d", want, n, events)
		}
	}
}

// AfterSync hands fn to the session's sync while the device lives, and
// fails with ErrFinished, queueing nothing, once it was retired.
func TestAfterSyncWaitsForTheCompositorUntilTheDeviceFinished(t *testing.T) {
	conn := &fakeConnection{}
	d, _, _ := newConnectedDevice(setOf(Clipboard, Primary), conn)
	ran := false
	if err := d.AfterSync(func() { ran = true }); err != nil {
		t.Fatalf("AfterSync on a live device: %v", err)
	}
	if ran || len(conn.syncs) != 1 {
		t.Fatalf("ran %v with %d syncs queued, want it waiting on one", ran, len(conn.syncs))
	}
	conn.syncs[0]()
	if !ran {
		t.Fatal("the sync's answer did not run fn")
	}
	d.finish()
	if err := d.AfterSync(func() { t.Error("ran after the device finished") }); !errors.Is(err, ErrFinished) {
		t.Fatalf("AfterSync on a finished device = %v, want ErrFinished", err)
	}
	if len(conn.syncs) != 1 {
		t.Fatalf("%d syncs queued, want none past the first", len(conn.syncs))
	}
}

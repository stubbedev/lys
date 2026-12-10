package capture

import (
	"errors"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/lib/fourcc"
)

// A window's capture is one per process: the tests here pin the claims that
// say which stream holds it, and what a second stream does to the first.

func testKey(name string) claimKey {
	return claimKey{socket: "/run/wayland-lys-test", kind: streamToplevel, name: name}
}

// testClaim is a zero-copy claim's holder in a test, standing in for the
// DmabufSession that has one.
type testClaim struct{ revoked int }

func (c *testClaim) revoke() error {
	c.revoked++
	return nil
}

// testCapture is a shared capture in a test: nothing opens, nothing
// captures, and the registry's bookkeeping is what it says.
func testCapture(key claimKey) *streamCapture {
	sc := &streamCapture{key: key}
	sc.captureLoop = captureLoop{done: make(chan struct{})}
	return sc
}

// holdZeroCopy takes and names key's zero-copy claim, as a DmabufSession
// that opened does.
func holdZeroCopy(t *testing.T, r *claimRegistry, key claimKey) *testClaim {
	t.Helper()
	if err := r.exclusive(key); err != nil {
		t.Fatalf("claiming %s zero-copy: %v", key, err)
	}
	c := &testClaim{}
	if !r.hold(key, c) {
		t.Fatalf("%s's claim was gone before its session opened", key)
	}
	return c
}

func TestAWindowIsClaimedOnce(t *testing.T) {
	var r claimRegistry
	key := testKey("window")

	t.Run("a second zero-copy session is refused", func(t *testing.T) {
		holder := holdZeroCopy(t, &r, key)
		if err := r.exclusive(key); !errors.Is(err, ErrSourceClaimed) {
			t.Fatalf("a second claim on %s = %v, want ErrSourceClaimed", key, err)
		}
		if holder.revoked != 0 {
			t.Fatalf("a refused claim revoked the holder %d times", holder.revoked)
		}
	})

	t.Run("a stream that opened no capture leaves the window", func(t *testing.T) {
		// A Stream holds nothing open on its source until its first frame is
		// asked for: one that is merely open claims nothing.
		sc := testCapture(key)
		if s := r.adopt(key, sc); s.streamCapture != sc {
			t.Fatalf("adopting a capture of %s made a stream of %p, want %p", key, s.streamCapture, sc)
		}
		if disputed := testKey("disputed"); r.exclusive(disputed) == nil {
			if err := r.exclusive(disputed); !errors.Is(err, ErrSourceClaimed) {
				t.Fatalf("a second claim on %s = %v, want ErrSourceClaimed", disputed, err)
			}
		}
	})

	t.Run("a capture that started is refused", func(t *testing.T) {
		// The capture's first frame is the source's one session, which a
		// compositor gives no frame until the source changes: a zero-copy
		// session then would only wait, so it is refused and the stream fills
		// its buffers from the capture instead.
		started := testKey("started")
		if s := r.adopt(started, testCapture(started)); s == nil {
			t.Fatal("no stream on the capture")
		}
		if revoked := r.claimShared(started); revoked != nil {
			t.Fatalf("a capture that started revoked %v", revoked)
		}
		if err := r.exclusive(started); !errors.Is(err, ErrSourceClaimed) {
			t.Fatalf("a claim on a capturing %s = %v, want ErrSourceClaimed", started, err)
		}
	})

	t.Run("another window is another claim", func(t *testing.T) {
		if err := r.exclusive(testKey("other window")); err != nil {
			t.Fatalf("claiming another window: %v", err)
		}
	})
}

func TestASecondStreamRevokesTheDmabufClaim(t *testing.T) {
	var r claimRegistry
	key := testKey("window")
	holder := holdZeroCopy(t, &r, key)

	// The second stream's capture starts, and takes the window with it: the
	// compositor's one session is the capture's, not the zero-copy stream's.
	revoked := r.claimShared(key)
	if revoked != holder {
		t.Fatalf("the shared claim revoked %v, want the zero-copy holder", revoked)
	}
	if err := revoked.revoke(); err != nil {
		t.Fatalf("revoking the zero-copy claim: %v", err)
	}
	if holder.revoked != 1 {
		t.Fatalf("the holder was revoked %d times, want once", holder.revoked)
	}
	if again := r.claimShared(key); again != nil {
		t.Fatalf("a third stream revoked %v again", again)
	}
	sc := testCapture(key)
	if s := r.adopt(key, sc); s.streamCapture != sc {
		t.Fatalf("adopting the shared capture made a stream of %p, want %p", s.streamCapture, sc)
	}
}

func TestAClaimRevokedWhileItsSessionOpenedHoldsNothing(t *testing.T) {
	var r claimRegistry
	key := testKey("window")
	if err := r.exclusive(key); err != nil {
		t.Fatalf("claiming %s: %v", key, err)
	}
	// A stream's capture starts before the session names itself.
	if revoked := r.claimShared(key); revoked != nil {
		t.Fatalf("the shared claim revoked the unnamed holder %v", revoked)
	}
	if r.hold(key, &testClaim{}) {
		t.Fatal("a claim revoked while its session opened held the window")
	}
}

func TestTheCaptureIsDoneWithTheLastStream(t *testing.T) {
	var r claimRegistry
	key := testKey("window")
	sc := testCapture(key)
	first := r.adopt(key, sc)
	if first.streamCapture != sc {
		t.Fatal("the adopted capture is not the stream's")
	}
	second := r.join(key)
	if second == nil || second.streamCapture != sc {
		t.Fatal("the second stream did not join the window's capture")
	}
	if r.release(sc) {
		t.Fatal("the first of two streams ended the capture")
	}
	if again := r.join(key); again == nil || again.streamCapture != sc {
		t.Fatal("the capture stopped while a stream still read it")
	}
	r.release(sc)
	if !r.release(sc) {
		t.Fatal("the last stream left the capture running")
	}
	if r.join(key) != nil {
		t.Fatal("a stream joined a capture its last one ended")
	}
	// Alone again, the window takes a zero-copy session.
	holdZeroCopy(t, &r, key)
}

// A shared capture names the dmabuf layouts of the session that laid its
// frames out, which a stream whose own session the capture refuses allocates
// its buffers in; a capture that keeps no session names none.
func TestASharedCaptureNamesTheDmabufFormatsOfItsSession(t *testing.T) {
	key := testKey("window")
	sc := testCapture(key)
	sc.frames = &sessionStream{known: constraints{
		width: 320, height: 200, device: 0xe280, hasDevice: true,
		dmabuf: []dmabufOffer{{format: fourcc.XRGB8888, modifiers: []fourcc.Modifier{fourcc.Linear, fourcc.Invalid}}},
	}}
	formats, err := sc.DmabufFormats()
	want := []DmabufFormat{{
		Fourcc: fourcc.XRGB8888, Width: 320, Height: 200,
		Modifiers: []fourcc.Modifier{fourcc.Linear, fourcc.Invalid}, Device: 0xe280,
	}}
	if err != nil || !reflect.DeepEqual(formats, want) {
		t.Fatalf("the shared capture named %+v, %v; want %+v", formats, err, want)
	}
	if _, err := (&streamCapture{key: key}).DmabufFormats(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("a capture with no session of its own named %v, want ErrUnsupported", err)
	}
}

// A source's claim key is the source on its compositor, and nothing a stream
// asks of the pointer: the capture carries none, and each stream paints its
// own.
func TestAClaimKeyIsTheSourceOnItsCompositor(t *testing.T) {
	window := streamSource{socket: "/run/wayland-lys-test", kind: streamToplevel, name: "id"}
	if again := (streamSource{socket: "/run/wayland-lys-test", kind: streamToplevel, name: "id"}); window.claimKey() != again.claimKey() {
		t.Fatalf("one window keyed apart: %v, %v", window.claimKey(), again.claimKey())
	}
	other := streamSource{socket: "/run/wayland-other", kind: streamToplevel, name: "id"}
	if window.claimKey() == other.claimKey() {
		t.Fatal("two compositors' windows share one key")
	}
	region := streamSource{socket: "/run/wayland-lys-test", kind: streamRegion, name: "id"}
	if window.claimKey() == region.claimKey() {
		t.Fatal("a window and a region of the output of its name share one key")
	}
}

func TestClaimKeyOfEverySource(t *testing.T) {
	const socket = "/run/wayland-lys-test"
	for _, tc := range []struct {
		src  Source
		want claimKey
	}{
		{Output{Name: "DP-1"}, claimKey{socket: socket, kind: streamOutput, name: "DP-1"}},
		{Toplevel{Identifier: "abc"}, claimKey{socket: socket, kind: streamToplevel, name: "abc"}},
		{Dynamic{}, claimKey{socket: socket, kind: streamDynamic}},
	} {
		got, err := claimKeyOf(socket, tc.src)
		if err != nil || got != tc.want {
			t.Errorf("claimKeyOf(%T) = %v, %v; want %v", tc.src, got, err, tc.want)
		}
	}
	if _, err := claimKeyOf(socket, unclaimableSource{}); err == nil {
		t.Fatal("a source no capture claims got a key")
	}
}

// unclaimableSource is a Source of the interface's own, which no capture
// opens.
type unclaimableSource struct{ Source }

func TestARevokedSessionSaysWhy(t *testing.T) {
	revoked := &DmabufSession{key: testKey("window")}
	revoked.revoked.Store(true)
	if err := revoked.usable(); !errors.Is(err, ErrRevoked) {
		t.Fatalf("a revoked session's use = %v, want ErrRevoked", err)
	}
	closed := &DmabufSession{key: testKey("window")}
	closed.closing.Store(true)
	if err := closed.usable(); !errors.Is(err, ErrClosed) {
		t.Fatalf("a closed session's use = %v, want ErrClosed", err)
	}
}

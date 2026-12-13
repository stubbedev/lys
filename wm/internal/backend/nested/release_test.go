package nested

import (
	"errors"
	"image"
	"maps"
	"slices"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/wm/internal/loop"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	xdg "github.com/stubbedev/lys/wm/internal/protocol/client/xdgshell"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/wire"
	"github.com/stubbedev/lys/wm/internal/wlclient"
)

var errNoIDs = errors.New("the host ran out of ids")

type rationedHost struct {
	*wlclient.Display
	ids  int
	live map[wire.ObjectID]string
}

func newRationedHost(t *testing.T) *rationedHost {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(fds[1]) })
	d, err := wlclient.FromFD(fds[0])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return &rationedHost{Display: d, ids: 1 << 20, live: map[wire.ObjectID]string{}}
}

func (h *rationedHost) NewID() (wire.ObjectID, error) {
	if h.ids == 0 {
		return 0, errNoIDs
	}
	h.ids--
	return h.Display.NewID()
}

func (h *rationedHost) Add(r wire.Resource) error {
	if err := h.Display.Add(r); err != nil {
		return err
	}
	h.live[r.Base().ID()] = r.Base().Interface().Name
	return nil
}

func (h *rationedHost) Remove(id wire.ObjectID) error {
	delete(h.live, id)
	return h.Display.Remove(id)
}

func (h *rationedHost) objects() []string {
	return slices.Sorted(maps.Values(h.live))
}

func TestAFailedShmAllocationLeavesNoHostObject(t *testing.T) {
	for ids := range 2 {
		h := newRationedHost(t)
		shm, err := cw.NewWlShm(h, 1, shmEvents{})
		if err != nil {
			t.Fatal(err)
		}
		before := h.objects()
		h.ids = 1 + ids
		c := &shmChain{shm: shm, soft: soft.New()}
		buffers, free, err := c.allocate(&Output{name: "NESTED-1"}, image.Pt(64, 32))
		if !errors.Is(err, errNoIDs) || buffers != nil || free != nil {
			t.Fatalf("with %d buffer ids, allocate = %d buffers, %v; want the host's refusal", ids, len(buffers), err)
		}
		if got := h.objects(); !slices.Equal(got, before) {
			t.Errorf("with %d buffer ids, a failed allocation left %v, want only %v", ids, got, before)
		}
	}
	h := newRationedHost(t)
	shm, err := cw.NewWlShm(h, 1, shmEvents{})
	if err != nil {
		t.Fatal(err)
	}
	buffers, free, err := (&shmChain{shm: shm, soft: soft.New()}).allocate(&Output{name: "NESTED-1"}, image.Pt(64, 32))
	if err != nil || len(buffers) != shmBuffers {
		t.Fatalf("allocate = %d buffers, %v; want %d", len(buffers), err, shmBuffers)
	}
	if err := errors.Join(destroyBuffers(buffers), free()); err != nil {
		t.Fatal(err)
	}
}

func TestAFailedOutputLeavesNoHostObject(t *testing.T) {
	const steps = 3
	for ids := range steps {
		h := newRationedHost(t)
		l, err := loop.New()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Close() })
		b := &Backend{loop: l}
		if b.compositor, err = cw.NewWlCompositor(h, 4); err != nil {
			t.Fatal(err)
		}
		if b.wmBase, err = xdg.NewXdgWmBase(h, 1, wmBaseEvents{}); err != nil {
			t.Fatal(err)
		}
		before := h.objects()
		h.ids = ids
		o, err := b.AddOutput()
		if !errors.Is(err, errNoIDs) || o != nil {
			t.Fatalf("with %d ids, AddOutput = %v, %v; want the host's refusal", ids, o, err)
		}
		if got := h.objects(); !slices.Equal(got, before) {
			t.Errorf("with %d ids, a failed output left %v, want only %v", ids, got, before)
		}
		if len(b.outputs) != 0 {
			t.Errorf("with %d ids, a failed output was listed", ids)
		}
	}
}

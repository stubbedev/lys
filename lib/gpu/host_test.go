package gpu

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/fourcc"
)

func hostDevice(t *testing.T) *Device {
	t.Helper()
	d := openDevice(t)
	if !d.ImportsHostMemory() {
		t.Skipf("%s does not import host memory", d.Name())
	}
	return d
}

func TestATextureUpdatesFromHostMemoryWithNoStagingCopy(t *testing.T) {
	d := hostDevice(t)
	tx, err := d.NewTexture(fourcc.ARGB8888, 8, 6)
	if err != nil {
		t.Fatal(err)
	}
	const stride = 48
	m, err := NewHostMemory(stride * 6)
	if err != nil {
		t.Fatal(err)
	}
	a, b := [4]byte{1, 2, 3, 4}, [4]byte{50, 60, 70, 80}
	copy(m.Bytes(), fill(8, 6, stride, a))
	h, err := d.ImportHostMemory(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.UpdateFromHost(image.Rect(0, 0, 8, 6), h, 0, stride); err != nil {
		t.Fatal(err)
	}
	if idle, err := h.Idle(); err != nil || idle {
		t.Fatalf("Idle with a copy recorded and not submitted: %v, %v", idle, err)
	}
	if err := d.idle(); err != nil {
		t.Fatal(err)
	}
	if idle, err := h.Idle(); err != nil || !idle {
		t.Fatalf("Idle after the device finished: %v, %v", idle, err)
	}
	r := image.Rect(2, 1, 5, 4)
	copy(m.Bytes()[1*stride+2*4:], fill(3, 3, stride, b))
	ring := d.uploads
	if err := tx.UpdateFromHost(r, h, 1*stride+2*4, stride); err != nil {
		t.Fatal(err)
	}
	if d.uploads != ring {
		t.Fatalf("an update from host memory took staging ring bytes: %+v, was %+v", d.uploads, ring)
	}
	got := textureBytes(t, tx)
	for y := range 6 {
		for x := range 8 {
			want := a
			if image.Pt(x, y).In(r) {
				want = b
			}
			if px := [4]byte(got[(y*8+x)*4:]); px != want {
				t.Fatalf("pixel %d,%d is %v, want %v", x, y, px, want)
			}
		}
	}
	h.Close()
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAnUpdateFromHostMemoryRefusesWhatItCannotCopy(t *testing.T) {
	d := hostDevice(t)
	tx, err := d.NewTexture(fourcc.ARGB8888, 8, 6)
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewHostMemory(32 * 6)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.Close() }()
	h, err := d.ImportHostMemory(m)
	if err != nil {
		t.Fatal(err)
	}
	full := image.Rect(0, 0, 8, 6)
	for name, update := range map[string]func() error{
		"outside the texture":    func() error { return tx.UpdateFromHost(image.Rect(0, 0, 9, 6), h, 0, 32) },
		"past the memory":        func() error { return tx.UpdateFromHost(full, h, m.pages.Len()-32, 32) },
		"an unaligned offset":    func() error { return tx.UpdateFromHost(image.Rect(0, 0, 1, 1), h, 2, 32) },
		"a stride under the row": func() error { return tx.UpdateFromHost(full, h, 0, 16) },
	} {
		if err := update(); err == nil {
			t.Errorf("an update %s was taken", name)
		}
	}
	h.Close()
	if err := tx.UpdateFromHost(full, h, 0, 32); err == nil {
		t.Fatal("an update from a closed host buffer was taken")
	}
}

func TestHostMemoryOutlivesItsDeviceAndItsOwner(t *testing.T) {
	d := hostDevice(t)
	m, err := NewHostMemory(4096)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.ImportHostMemory(m); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if m.refs != 1 {
		t.Fatalf("closed memory an import holds has %d references, want 1", m.refs)
	}
	m.pages.Elems()[0] = 1
	d.Close()
	if m.refs != 0 {
		t.Fatalf("the device's close left %d references", m.refs)
	}
	if err := m.Close(); err == nil {
		t.Fatal("closing unmapped host memory again was taken")
	}
}

func TestHostMemoryStaysMappedForAnotherDeviceAfterTheFirstCloses(t *testing.T) {
	m, err := NewHostMemory(4096)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.Close() }()
	first := hostDevice(t)
	if _, err := first.ImportHostMemory(m); err != nil {
		t.Fatal(err)
	}
	first.Close()
	m.Bytes()[0] = 7
	second := hostDevice(t)
	tx, err := second.NewTexture(fourcc.ARGB8888, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	h, err := second.ImportHostMemory(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.UpdateFromHost(image.Rect(0, 0, 1, 1), h, 0, 4); err != nil {
		t.Fatal(err)
	}
	if got := textureBytes(t, tx); got[0] != 7 {
		t.Fatalf("the second device copied %v", got[:4])
	}
}

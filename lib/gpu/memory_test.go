package gpu

import (
	"testing"

	"github.com/stubbedev/lys/lib/third_party/vk"
)

func TestTheDeviceCountsTheMemoryItHolds(t *testing.T) {
	d := openDevice(t)
	before := d.MemoryBytes()
	tg, err := d.NewOffscreen(256, 128)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.MemoryBytes() - before; got < 256*128*4 {
		t.Errorf("a 256x128 target raised the device memory held by %d bytes, want at least its pixels, %d", got, 256*128*4)
	}
	prepared, err := d.PrepareOffscreen(64, 64)
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.newBuffer(stagingMin, vk.BufferUsageTransferSrcBit)
	if err != nil {
		t.Fatal(err)
	}
	b.close()
	b.close()
	tg.Close()
	prepared.Close()
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
	if got := d.MemoryBytes(); got != before {
		t.Errorf("the device holds %d bytes after everything made on it closed, want the %d it opened with", got, before)
	}
}

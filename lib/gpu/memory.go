package gpu

import (
	"sync"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// memoryLedger is the live device memory allocations and their sizes, which
// Vulkan does not report back. Allocations come from the device's workers too
// (PrepareTarget, a large still's upload), so it locks.
type memoryLedger struct {
	mu    sync.Mutex
	sizes map[vk.DeviceMemory]vk.DeviceSize
	total vk.DeviceSize
}

func (l *memoryLedger) add(mem vk.DeviceMemory, size vk.DeviceSize) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sizes == nil {
		l.sizes = map[vk.DeviceMemory]vk.DeviceSize{}
	}
	l.sizes[mem] = size
	l.total += size
}

func (l *memoryLedger) remove(mem vk.DeviceMemory) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.total -= l.sizes[mem]
	delete(l.sizes, mem)
}

func (l *memoryLedger) bytes() vk.DeviceSize {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.total
}

// MemoryBytes is the device memory the device holds, allocated and imported.
func (d *Device) MemoryBytes() int { return intconv.Must[int](d.memory.bytes()) }

// free frees *mem, if any, and zeroes it.
func (d *Device) free(mem *vk.DeviceMemory) {
	if *mem == 0 {
		return
	}
	d.memory.remove(*mem)
	d.cmds.FreeMemory(d.device, *mem, nil)
	*mem = 0
}

func (d *Device) freeMemory(mems []vk.DeviceMemory) {
	for i := range mems {
		d.free(&mems[i])
	}
}

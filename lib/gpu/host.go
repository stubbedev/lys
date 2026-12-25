package gpu

import (
	"errors"
	"fmt"
	"image"
	"os"
	"runtime"
	"unsafe"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

const hostMemoryExtension = "VK_EXT_external_memory_host"

// HostMemory is anonymous memory the CPU owns: any goroutine may write
// it, and a device that imports it (ImportHostMemory) copies from it in
// place of a staging buffer. It outlives every device that imported it:
// the pages stay mapped until Close and the last import are both done.
type HostMemory struct {
	pages *memory.Region[byte]
	n     int
	refs  int
}

// NewHostMemory maps n bytes, rounded up to whole pages, of zeroed memory.
func NewHostMemory(n int) (*HostMemory, error) {
	if n <= 0 {
		return nil, fmt.Errorf("gpu: host memory of %d bytes", n)
	}
	page := os.Getpagesize()
	size := (n + page - 1) / page * page
	pages, err := memory.NewRegion[byte](size)
	if err != nil {
		return nil, fmt.Errorf("gpu: map %d bytes of host memory: %w", n, err)
	}
	if _, err := pages.Grow(size); err != nil {
		return nil, errors.Join(fmt.Errorf("gpu: commit %d bytes of host memory: %w", n, err), pages.Close())
	}
	return &HostMemory{pages: pages, n: n, refs: 1}, nil
}

// Bytes is the memory's n bytes.
func (m *HostMemory) Bytes() []byte { return m.pages.Elems()[:m.n] }

// Close gives the memory up: its pages unmap once no import holds them.
func (m *HostMemory) Close() error {
	if m.refs == 0 {
		return errors.New("gpu: host memory closed twice")
	}
	return m.unref()
}

func (m *HostMemory) unref() error {
	m.refs--
	if m.refs > 0 {
		return nil
	}
	if err := m.pages.Close(); err != nil {
		return fmt.Errorf("gpu: unmap %d bytes of host memory: %w", m.n, err)
	}
	return nil
}

// HostBuffer is HostMemory a device imported (VK_EXT_external_memory_host)
// and copies textures from (Texture.UpdateFromHost).
type HostBuffer struct {
	d       *Device
	m       *HostMemory
	buf     vk.Buffer
	memory  vk.DeviceMemory
	batched uint64
	closed  bool
}

// ImportsHostMemory reports whether the device imports HostMemory.
func (d *Device) ImportsHostMemory() bool { return d.hostImports }

// probeHostImports reports whether p imports host memory at page
// alignment, which is what NewHostMemory maps.
func (d *Device) probeHostImports(p vk.PhysicalDevice, have map[string]bool) bool {
	if !have[hostMemoryExtension] {
		return false
	}
	host := vk.PhysicalDeviceExternalMemoryHostPropertiesEXT{SType: vk.StructureTypePhysicalDeviceExternalMemoryHostPropertiesExt}
	props2 := vk.PhysicalDeviceProperties2{SType: vk.StructureTypePhysicalDeviceProperties2, PNext: (*uintptr)(unsafe.Pointer(&host))}
	d.cmds.GetPhysicalDeviceProperties2(p, &props2)
	runtime.KeepAlive(&host)
	align := intconv.Must[int](host.MinImportedHostPointerAlignment)
	return align > 0 && os.Getpagesize()%align == 0
}

// ImportHostMemory imports m for copies from it. m stays mapped until the
// buffer is closed and the device has finished with it, even past m.Close.
func (d *Device) ImportHostMemory(m *HostMemory) (*HostBuffer, error) {
	if !d.hostImports {
		return nil, fmt.Errorf("gpu: %s does not import host memory (%s)", d.name, hostMemoryExtension)
	}
	if m.refs == 0 {
		return nil, errors.New("gpu: import of closed host memory")
	}
	size, err := deviceSize(m.pages.Len())
	if err != nil {
		return nil, err
	}
	h := &HostBuffer{d: d, m: m}
	ext := vk.ExternalMemoryBufferCreateInfo{SType: vk.StructureTypeExternalMemoryBufferCreateInfo, HandleTypes: vk.ExternalMemoryHandleTypeFlags(vk.ExternalMemoryHandleTypeHostAllocationBitExt)}
	bci := vk.BufferCreateInfo{
		SType: vk.StructureTypeBufferCreateInfo, PNext: (*uintptr)(unsafe.Pointer(&ext)), Size: size,
		Usage: flags[vk.BufferUsageFlags](vk.BufferUsageTransferSrcBit), SharingMode: vk.SharingModeExclusive,
	}
	r := d.cmds.CreateBuffer(d.device, &bci, nil, &h.buf)
	runtime.KeepAlive(&ext)
	if r != vk.Success {
		return nil, fmt.Errorf("gpu: vkCreateBuffer importing %d bytes of host memory: %w", size, resultError(r))
	}
	if err := h.bind(size); err != nil {
		h.release()
		return nil, err
	}
	m.refs++
	d.hosts[h] = struct{}{}
	return h, nil
}

func (h *HostBuffer) bind(size vk.DeviceSize) error {
	d := h.d
	ptr := (*uintptr)(unsafe.Pointer(&h.m.pages.Elems()[0]))
	props := vk.MemoryHostPointerPropertiesEXT{SType: vk.StructureTypeMemoryHostPointerPropertiesExt}
	if r := d.cmds.GetMemoryHostPointerPropertiesEXT(d.device, vk.ExternalMemoryHandleTypeHostAllocationBitExt, ptr, &props); r != vk.Success {
		return fmt.Errorf("gpu: vkGetMemoryHostPointerPropertiesEXT: %w", resultError(r))
	}
	var req vk.MemoryRequirements
	d.cmds.GetBufferMemoryRequirements(d.device, h.buf, &req)
	req.MemoryTypeBits &= props.MemoryTypeBits
	req.Size = size
	info := vk.ImportMemoryHostPointerInfoEXT{SType: vk.StructureTypeImportMemoryHostPointerInfoExt, HandleType: vk.ExternalMemoryHandleTypeHostAllocationBitExt, PHostPointer: ptr}
	mem, err := d.allocate(req, vk.MemoryPropertyHostVisibleBit|vk.MemoryPropertyHostCoherentBit, unsafe.Pointer(&info))
	runtime.KeepAlive(&info)
	if err != nil {
		return fmt.Errorf("gpu: import %d bytes of host memory: %w", size, err)
	}
	h.memory = mem
	if r := d.cmds.BindBufferMemory(d.device, h.buf, h.memory, 0); r != vk.Success {
		return fmt.Errorf("gpu: vkBindBufferMemory (host memory): %w", resultError(r))
	}
	return nil
}

// Idle reports whether the device has finished every copy recorded from
// the buffer, so its memory may be written again; an error for a device
// found lost.
func (h *HostBuffer) Idle() (bool, error) {
	if h.closed {
		return true, nil
	}
	d := h.d
	if d.batch != 0 && h.batched > d.submitted {
		return false, nil
	}
	return d.reached(h.batched)
}

// Close releases the import once the device has finished with it;
// closing it again, or after its device, does nothing.
func (h *HostBuffer) Close() {
	if h.closed {
		return
	}
	h.closed = true
	delete(h.d.hosts, h)
	h.d.discard(h)
}

func (h *HostBuffer) batchedIn() uint64 { return h.batched }

func (h *HostBuffer) destroy() {
	h.release()
	if err := h.m.unref(); err != nil {
		panic(err)
	}
}

func (h *HostBuffer) release() {
	d := h.d
	if h.buf != 0 {
		d.cmds.DestroyBuffer(d.device, h.buf, nil)
		h.buf = 0
	}
	d.free(&h.memory)
}

// UpdateFromHost copies r of the texture from h, its first row at offset
// and rows stride bytes apart, with no copy on the CPU: h must not be
// written again until Idle reports the copy done.
func (t *Texture) UpdateFromHost(r image.Rectangle, h *HostBuffer, offset, stride int) error {
	if h.closed || h.d != t.d {
		return errors.New("gpu: update from a closed host buffer or one of another device")
	}
	if err := t.checkUpdate(r, stride, h.m.pages.Len()-offset); err != nil {
		return err
	}
	if offset < 0 || offset%t.pf.size != 0 {
		return fmt.Errorf("gpu: host buffer offset %d for %d-byte pixels", offset, t.pf.size)
	}
	cb, err := t.d.batchCommands()
	if err != nil {
		return err
	}
	h.batched = t.d.nextSubmission()
	t.recordCopy(cb, h.buf, offset, stride/t.pf.size, r)
	return t.d.endBatchOp()
}

package pipewire

import (
	"fmt"

	"github.com/stubbedev/memory-go"
	"golang.org/x/sys/unix"
)

// idInvalid is SPA_ID_INVALID: no object, no memory, no buffer.
const idInvalid = 0xffffffff

// Memblock flags (pw_memblock_flags) the server marks a block with.
const (
	memFlagReadable = 1 << 0
	memFlagWritable = 1 << 1
)

// memBlock is one shared memory block the server announced (core
// add_mem), referenced by id from the client-node events.
type memBlock struct {
	fd    int
	flags uint32
}

// memPool holds the announced blocks by id; the server allocates ids
// densely from 0.
type memPool struct {
	blocks []memBlock
}

// maxMemBlocks bounds the ids the pool grows to.
const maxMemBlocks = 1 << 16

func (p *memPool) add(id uint32, fd int, flags uint32) error {
	if id >= maxMemBlocks {
		_ = unix.Close(fd)
		return fmt.Errorf("pipewire: memory id %d exceeds %d", id, maxMemBlocks)
	}
	for len(p.blocks) <= int(id) {
		p.blocks = append(p.blocks, memBlock{fd: -1})
	}
	if p.blocks[id].fd >= 0 {
		_ = unix.Close(fd)
		return fmt.Errorf("pipewire: memory id %d announced twice", id)
	}
	p.blocks[id] = memBlock{fd: fd, flags: flags}
	return nil
}

// remove closes a block's fd; its mappings stay valid until unmapped.
func (p *memPool) remove(id uint32) error {
	if int(id) >= len(p.blocks) || p.blocks[id].fd < 0 {
		return fmt.Errorf("pipewire: removing unknown memory id %d", id)
	}
	_ = unix.Close(p.blocks[id].fd)
	p.blocks[id] = memBlock{fd: -1}
	return nil
}

// mapID maps size bytes at offset of block id read-write.
func (p *memPool) mapID(id, offset, size uint32) (*memory.Mapping, error) {
	if int(id) >= len(p.blocks) || p.blocks[id].fd < 0 {
		return nil, fmt.Errorf("pipewire: map unknown memory id %d", id)
	}
	b := p.blocks[id]
	if b.flags&(memFlagReadable|memFlagWritable) != memFlagReadable|memFlagWritable {
		return nil, fmt.Errorf("pipewire: memory id %d is not read-write (flags %#x)", id, b.flags)
	}
	m, err := memory.NewMapping(uintptr(b.fd), int64(offset), int(size))
	if err != nil {
		return nil, fmt.Errorf("pipewire: map memory id %d: %w", id, err)
	}
	return m, nil
}

func (p *memPool) close() {
	for _, b := range p.blocks {
		if b.fd >= 0 {
			_ = unix.Close(b.fd)
		}
	}
	p.blocks = nil
}

// unmap releases m, which may be nil: no memory.
func unmap(m *memory.Mapping) {
	if m != nil {
		_ = m.Close()
	}
}

// view is a T laid over off in mem, which must hold it and align it.
func view[T any](mem []byte, off uint32) (*T, error) {
	one, err := memory.BorrowRange[T](mem, int(off), 1)
	if err != nil {
		return nil, err
	}
	return &one[0], nil
}

// viewSlice is n Ts laid over off in mem.
func viewSlice[T any](mem []byte, off, n uint32) ([]T, error) {
	return memory.BorrowRange[T](mem, int(off), int(n))
}

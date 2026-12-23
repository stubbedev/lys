// Package lockedmem holds secrets outside the Go heap: each Buf is an
// anonymous mapping of its own, so the collector never copies it, locked
// against swap where RLIMIT_MEMLOCK allows unless it is asked for unlocked,
// excluded from core dumps, and zeroed before it is unmapped.
package lockedmem

import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Buf is n bytes of mapped memory. The zero Buf, and a destroyed one, hold
// nothing.
type Buf struct {
	page []byte
	n    int
}

// Memory maps locked buffers, and says once through logf when the kernel
// will not lock one against swap: every page after the first fails for
// the same reason.
type Memory struct {
	mlock  func([]byte) error
	limit  func() (uint64, error)
	logf   func(format string, args ...any)
	warned sync.Once
}

// NewMemory maps buffers locked against swap where RLIMIT_MEMLOCK allows,
// logging to logf once when it does not.
func NewMemory(logf func(format string, args ...any)) *Memory {
	return &Memory{mlock: unix.Mlock, limit: memlockLimit, logf: logf}
}

func memlockLimit() (uint64, error) {
	var lim unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_MEMLOCK, &lim); err != nil {
		return 0, fmt.Errorf("read RLIMIT_MEMLOCK: %w", err)
	}
	return lim.Cur, nil
}

func (m *Memory) pin(page []byte) {
	err := m.mlock(page)
	if err == nil {
		return
	}
	m.warned.Do(func() {
		limit := "unknown"
		if n, limErr := m.limit(); limErr == nil {
			limit = strconv.FormatUint(n, 10) + " bytes"
		}
		m.logf("lockedmem: secrets may reach swap: mlock of a %d-byte page failed: %v (RLIMIT_MEMLOCK %s; raise LimitMEMLOCK= for the unit, or use encrypted or no swap)", len(page), err, limit)
	})
}

// New maps n zeroed bytes of locked memory.
func (m *Memory) New(n int) (*Buf, error) {
	b, err := NewUnlocked(n)
	if err != nil {
		return nil, err
	}
	m.pin(b.page)
	return b, nil
}

// NewUnlocked maps n zeroed bytes as New does but leaves them open to swap:
// working memory far beyond what RLIMIT_MEMLOCK allows.
func NewUnlocked(n int) (*Buf, error) {
	if n <= 0 {
		return nil, fmt.Errorf("lockedmem: a buffer of %d bytes", n)
	}
	size := (n + os.Getpagesize() - 1) / os.Getpagesize() * os.Getpagesize()
	page, err := unix.Mmap(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANONYMOUS)
	if err != nil {
		return nil, fmt.Errorf("lockedmem: map %d bytes: %w", size, err)
	}
	_ = unix.Madvise(page, unix.MADV_DONTDUMP)
	return &Buf{page: page, n: n}, nil
}

// Copy is a new Buf holding a copy of src.
func (m *Memory) Copy(src []byte) (*Buf, error) {
	b, err := m.New(len(src))
	if err != nil {
		return nil, err
	}
	copy(b.Bytes(), src)
	return b, nil
}

// Bytes is the buffer's memory, nil once destroyed. It must not be kept
// past Destroy.
func (b *Buf) Bytes() []byte {
	if b == nil || b.page == nil {
		return nil
	}
	return b.page[:b.n:b.n]
}

// Holds reports whether p lies wholly inside the buffer.
func (b *Buf) Holds(p []byte) bool {
	if b == nil || b.page == nil || len(p) == 0 {
		return false
	}
	start := uintptr(unsafe.Pointer(unsafe.SliceData(b.page))) //nolint:gosec // an address compared, never dereferenced
	at := uintptr(unsafe.Pointer(unsafe.SliceData(p)))         //nolint:gosec // an address compared, never dereferenced
	return at >= start && at+uintptr(len(p)) <= start+uintptr(b.n)
}

// Destroyed reports whether the buffer holds nothing any more.
func (b *Buf) Destroyed() bool { return b == nil || b.page == nil }

// Destroy zeroes and unmaps the buffer. It is safe to call more than once.
func (b *Buf) Destroy() { b.release(unix.Munmap) }

func (b *Buf) release(unmap func([]byte) error) {
	if b == nil || b.page == nil {
		return
	}
	clear(b.page)
	_ = unix.Munlock(b.page)
	_ = unmap(b.page)
	b.page = nil
	b.n = 0
}

// Package lockedmem holds secrets outside the Go heap: each Buf is a
// memory.Secret, pages of its own that the collector never copies, left out
// of core dumps and zeroed before they are unmapped, locked against swap
// where RLIMIT_MEMLOCK allows unless it is asked for unlocked.
package lockedmem

import (
	"fmt"
	"strconv"
	"sync"

	"github.com/stubbedev/memory-go"
	"golang.org/x/sys/unix"
)

// Buf is bytes of memory outside the heap. The zero Buf, and a destroyed
// one, hold nothing.
type Buf memory.Secret

// Memory maps locked buffers, and says once through logf when the kernel
// will not lock one against swap: every one after the first fails for the
// same reason.
type Memory struct {
	mlock  func(*memory.Secret) error
	limit  func() (uint64, error)
	logf   func(format string, args ...any)
	warned sync.Once
}

// NewMemory maps buffers locked against swap where RLIMIT_MEMLOCK allows,
// logging to logf once when it does not.
func NewMemory(logf func(format string, args ...any)) *Memory {
	return &Memory{mlock: (*memory.Secret).Lock, limit: memlockLimit, logf: logf}
}

func memlockLimit() (uint64, error) {
	var lim unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_MEMLOCK, &lim); err != nil {
		return 0, fmt.Errorf("read RLIMIT_MEMLOCK: %w", err)
	}
	return lim.Cur, nil
}

func (m *Memory) pin(secret *memory.Secret) {
	err := m.mlock(secret)
	if err == nil {
		return
	}
	m.warned.Do(func() {
		limit := "unknown"
		if n, limErr := m.limit(); limErr == nil {
			limit = strconv.FormatUint(n, 10) + " bytes"
		}
		m.logf("lockedmem: secrets may reach swap: %v (RLIMIT_MEMLOCK %s; raise LimitMEMLOCK= for the unit, or use encrypted or no swap)", err, limit)
	})
}

// New maps n zeroed bytes of locked memory.
func (m *Memory) New(n int) (*Buf, error) {
	b, err := NewUnlocked(n)
	if err != nil {
		return nil, err
	}
	m.pin(b.secret())
	return b, nil
}

// NewUnlocked maps n zeroed bytes as New does but leaves them open to swap:
// working memory far beyond what RLIMIT_MEMLOCK allows.
func NewUnlocked(n int) (*Buf, error) {
	s, err := memory.NewSecret(n)
	if err != nil {
		return nil, fmt.Errorf("lockedmem: %w", err)
	}
	return (*Buf)(s), nil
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

func (b *Buf) secret() *memory.Secret { return (*memory.Secret)(b) }

// Bytes is the buffer's memory, nil once destroyed. It must not be kept
// past Destroy.
func (b *Buf) Bytes() []byte {
	if b.Destroyed() {
		return nil
	}
	return b.secret().Bytes()
}

// Holds reports whether p lies wholly inside the buffer.
func (b *Buf) Holds(p []byte) bool {
	_, held := memory.OffsetWithin(b.Bytes(), p)
	return held
}

// Destroyed reports whether the buffer holds nothing any more.
func (b *Buf) Destroyed() bool { return b == nil || b.secret().Closed() }

// Destroy zeroes and unmaps the buffer. It is safe to call more than once.
func (b *Buf) Destroy() {
	if b != nil {
		_ = b.secret().Close()
	}
}

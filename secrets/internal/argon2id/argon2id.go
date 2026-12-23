// Package argon2id derives keys from passwords with Argon2id in a matrix
// mapped for the one derivation: it never enters the Go heap, and it is
// zeroed and unmapped before the key is handed back.
package argon2id

import (
	"fmt"
	"unsafe"

	"github.com/stubbedev/lys/lib/third_party/argon2"
	"github.com/stubbedev/lys/secrets/internal/lockedmem"
)

// Cost is what a derivation is made to take: Time passes over MemKiB of
// memory in Threads lanes, none of them zero.
type Cost struct {
	Time    uint32
	MemKiB  uint32
	Threads uint8
}

// Key derives a key of keyLen bytes from password and salt.
func Key(password, salt []byte, cost Cost, keyLen uint32) ([]byte, error) {
	return derive(lockedmem.NewUnlocked, password, salt, cost, keyLen)
}

func derive(mapZeroed func(n int) (*lockedmem.Buf, error), password, salt []byte, cost Cost, keyLen uint32) ([]byte, error) {
	blocks := int(argon2.Blocks(cost.MemKiB, cost.Threads))
	matrix, err := mapZeroed(blocks * int(unsafe.Sizeof(argon2.Block{})))
	if err != nil {
		return nil, fmt.Errorf("argon2id: a matrix for %+v: %w", cost, err)
	}
	defer matrix.Destroy()
	view := unsafe.Slice((*argon2.Block)(unsafe.Pointer(unsafe.SliceData(matrix.Bytes()))), blocks) //nolint:gosec // a page-aligned mapping of exactly blocks blocks
	return argon2.IDKey(view, password, salt, cost.Time, cost.MemKiB, cost.Threads, keyLen), nil
}

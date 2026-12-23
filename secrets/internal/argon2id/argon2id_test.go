package argon2id

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/secrets/internal/lockedmem"
)

var (
	password = []byte("correct horse battery")
	salt     = []byte("saltsaltsaltsalt")
)

const keyLen = 32

type mapper struct{ mapped []*lockedmem.Buf }

func (m *mapper) mapZeroed(n int) (*lockedmem.Buf, error) {
	b, err := lockedmem.NewUnlocked(n)
	m.mapped = append(m.mapped, b)
	return b, err
}

func (m *mapper) requireReleased(t *testing.T) {
	t.Helper()
	if len(m.mapped) != 1 {
		t.Fatalf("mapped %d matrices, want 1", len(m.mapped))
	}
	if !m.mapped[0].Destroyed() {
		t.Error("the matrix is still mapped")
	}
}

func TestTheMatrixStaysOffTheHeapAndIsUnmapped(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	cost := Cost{Time: 3, MemKiB: 64 * 1024, Threads: 4}
	var m mapper
	var got []byte
	allocated := testbuild.Allocated(func() {
		var err error
		if got, err = derive(m.mapZeroed, password, salt, cost, keyLen); err != nil {
			t.Error(err)
		}
	})
	t.Logf("one derivation: %d allocs, %d B on the heap", allocated.Mallocs, allocated.Bytes)
	if allocated.Bytes >= 1<<20 {
		t.Errorf("one derivation allocated %d B on the heap, want under 1 MiB", allocated.Bytes)
	}
	m.requireReleased(t)
	if want := argon2.IDKey(password, salt, cost.Time, cost.MemKiB, cost.Threads, keyLen); !bytes.Equal(got, want) {
		t.Errorf("derived %x, want %x", got, want)
	}
}

func TestAPanickingDerivationReleasesTheMatrix(t *testing.T) {
	var m mapper
	defer func() {
		if recover() == nil {
			t.Error("derived a key in no passes")
		}
		m.requireReleased(t)
	}()
	_, _ = derive(m.mapZeroed, password, salt, Cost{Time: 0, MemKiB: 64, Threads: 1}, keyLen)
}

func TestAMatrixThatCannotBeMappedIsAnError(t *testing.T) {
	key, err := derive(func(int) (*lockedmem.Buf, error) { return nil, unix.ENOMEM }, password, salt, Cost{Time: 1, MemKiB: 64, Threads: 1}, keyLen)
	if key != nil || !errors.Is(err, unix.ENOMEM) || !strings.Contains(err.Error(), "MemKiB:64") {
		t.Errorf("derived %x, %v; want an ENOMEM naming the cost", key, err)
	}
}

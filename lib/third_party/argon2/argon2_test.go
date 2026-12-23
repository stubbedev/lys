package argon2

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"testing"

	upstream "golang.org/x/crypto/argon2"
)

func forEachBlockFunction(t *testing.T, test func(t *testing.T)) {
	detected := useSSE4
	t.Cleanup(func() { useSSE4 = detected })
	if detected {
		t.Run("SSE4.1", test)
	}
	useSSE4 = false
	t.Run("portable", test)
}

func TestRFC9106Vectors(t *testing.T) {
	password, salt := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 16)
	secret, data := bytes.Repeat([]byte{3}, 8), bytes.Repeat([]byte{4}, 12)
	forEachBlockFunction(t, func(t *testing.T) {
		for _, tc := range []struct {
			name string
			mode int
			want string
		}{
			{"Argon2d", argon2d, "512b391b6f1162975371d30919734294f868e3be3984f3c1a13a4db9fabe4acb"},
			{"Argon2i", argon2i, "c814d9d1dc7f37aa13f0d77f2494bda1c8de6b016dd388d29952a4c4672b6ce8"},
			{"Argon2id", argon2id, "0d640df58d78766c08c037a34a8b53c9d01ef0452d75b65eb52520e96b01e659"},
		} {
			got := hex.EncodeToString(deriveKey(make([]Block, Blocks(32, 4)), tc.mode, password, salt, secret, data, 3, 32, 4, 32))
			if got != tc.want {
				t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
			}
		}
	})
}

func TestIDKeyDerivesUpstreamsKeys(t *testing.T) {
	forEachBlockFunction(t, func(t *testing.T) {
		for _, tc := range []struct {
			time, memory uint32
			threads      uint8
			keyLen       uint32
		}{
			{1, 0, 1, 32},
			{1, 8, 1, 4},
			{1, 63, 4, 32},
			{1, 64, 1, 32},
			{2, 1000, 3, 24},
			{3, 4096, 4, 32},
			{4, 2048, 16, 64},
			{2, 512, 255, 65},
			{3, 64 * 1024, 4, 32},
			{2, 16 * 1024, 1, 200},
		} {
			for _, password := range []string{"", "correct horse battery"} {
				salt := []byte("saltsaltsaltsalt")
				got := IDKey(make([]Block, Blocks(tc.memory, tc.threads)), []byte(password), salt, tc.time, tc.memory, tc.threads, tc.keyLen)
				if want := upstream.IDKey([]byte(password), salt, tc.time, tc.memory, tc.threads, tc.keyLen); !bytes.Equal(got, want) {
					t.Errorf("%+v, password %q: %x, upstream derives %x", tc, password, got, want)
				}
			}
		}
	})
}

func TestIDKeyRefusesCostsAndMatricesItCannotUse(t *testing.T) {
	for _, tc := range []struct {
		blocks  int
		time    uint32
		threads uint8
	}{
		{64, 0, 1},
		{64, 1, 0},
		{63, 1, 1},
		{65, 1, 1},
		{0, 1, 1},
	} {
		t.Run(fmt.Sprintf("%+v", tc), func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("derived a key")
				}
			}()
			IDKey(make([]Block, tc.blocks), []byte("pw"), []byte("saltsalt"), tc.time, 64, tc.threads, 32)
		})
	}
}

package process

import (
	"bytes"
	"io"
	"sync"

	"github.com/stubbedev/lys/agents/internal/secret"
)

// fewestHidden is how many bytes a secret has at least to be left out of an
// output, where a shorter one stands by chance.
const fewestHidden = 4

// veil leaves secrets out of what goes through it to out, however it is cut
// into writes.
type veil struct {
	out io.Writer

	mu      sync.Mutex
	secrets [][]byte
	// held is the end of what was written, where a secret may have begun.
	held []byte
}

func (v *veil) hide(one string) {
	if len(one) < fewestHidden {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.secrets = append(v.secrets, []byte(one))
}

// Write implements io.Writer.
func (v *veil) Write(p []byte) (int, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	text := append(v.held, p...)
	var out []byte
	for {
		at, size := v.first(text)
		if at < 0 {
			break
		}
		out = append(append(out, text[:at]...), secret.LeftOut...)
		text = text[at+size:]
	}
	whole := len(text) - v.begun(text)
	out = append(out, text[:whole]...)
	v.held = bytes.Clone(text[whole:])
	if len(out) == 0 {
		return len(p), nil
	}
	if _, err := v.out.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

// first is where the first secret in text is, the longest of those that begin
// there, -1 for none.
func (v *veil) first(text []byte) (at, size int) {
	at = -1
	for _, one := range v.secrets {
		if i := bytes.Index(text, one); i >= 0 && (at < 0 || i < at || i == at && len(one) > size) {
			at, size = i, len(one)
		}
	}
	return at, size
}

// begun is how many bytes at the end of text may be the beginning of a secret.
func (v *veil) begun(text []byte) int {
	most := 0
	for _, one := range v.secrets {
		for n := min(len(one)-1, len(text)); n > most; n-- {
			if bytes.HasSuffix(text, one[:n]) {
				most = n
			}
		}
	}
	return most
}

// lift writes what is held, as nothing more comes. What may be most of a secret
// is left out as one.
func (v *veil) lift() {
	v.mu.Lock()
	defer v.mu.Unlock()
	switch {
	case len(v.held) >= fewestHidden:
		_, _ = io.WriteString(v.out, secret.LeftOut)
	case len(v.held) > 0:
		_, _ = v.out.Write(v.held)
	}
	v.held = nil
}

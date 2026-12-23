package endpoint

import (
	"testing"

	"github.com/stubbedev/lys/lib/urischeme"
)

func TestOnlyAnAddressNothingCrossesInTheClearIsTaken(t *testing.T) {
	for _, raw := range []string{"https://dav.example.org/book/", "http://localhost:5000", "http://127.0.0.1:5000/x", "http://[::1]:5000"} {
		if _, err := Parse(raw); err != nil {
			t.Errorf("%q: %v", raw, err)
		}
	}
	for _, raw := range []string{"http://dav.example.org/", "ftp://localhost/", urischeme.HTTPS, "dav.example.org", "", "http://10.0.0.1/", "%zz"} {
		if u, err := Parse(raw); err == nil {
			t.Errorf("%q taken as %v", raw, u)
		}
	}
}

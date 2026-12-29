package retryafter

import (
	"net/http"
	"testing"
	"time"
)

func TestIn(t *testing.T) {
	const now = "Tue, 29 Dec 2026 12:00:00 GMT"
	for name, tc := range map[string]struct {
		value, date string
		want        time.Duration
	}{
		"nothing":             {"", now, 0},
		"seconds":             {" 12 ", "", 12 * time.Second},
		"seconds before now":  {"-12", "", 0},
		"more than there are": {"99999999999", "", 0},
		"a date":              {"Tue, 29 Dec 2026 12:01:30 GMT", now, 90 * time.Second},
		"a date that is past": {"Tue, 29 Dec 2026 11:00:00 GMT", now, 0},
		"a date of no clock":  {"Tue, 29 Dec 2026 12:01:30 GMT", "", 0},
		"words":               {"soon", now, 0},
	} {
		h := http.Header{}
		h.Set(Header, tc.value)
		h.Set("Date", tc.date)
		if got := In(h); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

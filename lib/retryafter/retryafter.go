// Package retryafter reads how long a server asks to be left alone.
package retryafter

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Header is where a refusal says it.
const Header = "Retry-After"

// In is what the headers of a refusal ask for, 0 for nothing that can be read.
// A date is taken by the server's own clock.
func In(h http.Header) time.Duration {
	value := strings.TrimSpace(h.Get(Header))
	if seconds, err := strconv.ParseUint(value, 10, 31); err == nil {
		return time.Duration(seconds) * time.Second
	}
	until, err := http.ParseTime(value)
	if err != nil {
		return 0
	}
	now, err := http.ParseTime(h.Get("Date"))
	if err != nil {
		return 0
	}
	return max(0, until.Sub(now))
}

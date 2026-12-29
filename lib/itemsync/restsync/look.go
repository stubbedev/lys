package restsync

import (
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/itemsync"
)

// LooksThrough is how often everything is looked through on a server that
// does not tell of all that changes.
const LooksThrough = 24 * time.Hour

// Look is how far the changes of such a server were read.
type Look struct {
	// Through is when everything was last looked through.
	Through time.Time
	// From is where the server goes on from.
	From string
}

// Token is l as a token.
func (l Look) Token() itemsync.Token {
	return itemsync.Token(strconv.FormatInt(l.Through.Unix(), 10) + " " + l.From)
}

// ParseLook reads what Token wrote, false for another token.
func ParseLook(t itemsync.Token) (Look, bool) {
	when, from, ok := strings.Cut(string(t), " ")
	seconds, err := strconv.ParseInt(when, 10, 64)
	return Look{Through: time.Unix(seconds, 0), From: from}, ok && err == nil
}

// Stale reports that it is time to look through everything again. A clock
// that was set back does not put that off.
func (l Look) Stale(now time.Time) bool {
	age := now.Sub(l.Through)
	return age < 0 || age >= LooksThrough
}

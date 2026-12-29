package gtasks

import (
	"crypto/sha256"
	"strings"

	"github.com/stubbedev/lys/lib/itemsync"
)

// A task is found by the name it was made under when the answer to its
// making is lost. Google has no property for that, no ID that a client may
// choose and no way to make a request twice safely, so the notes end in a
// marker until the task is recorded with its ID: characters that take no room
// and show nothing. A task whose notes another client replaced whole before it
// was found is made again.
const (
	markerEdge   = "\u2063"
	markerDigits = "\u200b\u200c\u200d\u2060"
	// markerBytes is how much of the hash of a name a marker has, each
	// byte in digitsPerByte digits.
	markerBytes   = 8
	digitsPerByte = 4
)

// marker is what the notes of the task made under name end in.
func marker(name itemsync.Name) string {
	digits := []rune(markerDigits)
	base := uint(len(digits))
	sum := sha256.Sum256([]byte(name))
	var b strings.Builder
	b.WriteString(markerEdge)
	for _, one := range sum[:markerBytes] {
		value := uint(one)
		for range digitsPerByte {
			b.WriteRune(digits[value%base])
			value /= base
		}
	}
	b.WriteString(markerEdge)
	return b.String()
}

// parted is notes without the markers in it, and those.
func parted(notes string) (text string, markers []string) {
	var out strings.Builder
	for {
		before, rest, ok := strings.Cut(notes, markerEdge)
		out.WriteString(before)
		if !ok {
			return out.String(), markers
		}
		inside, after, closed := strings.Cut(rest, markerEdge)
		if !closed || strings.Trim(inside, markerDigits) != "" {
			out.WriteString(markerEdge)
			notes = rest
			continue
		}
		markers = append(markers, markerEdge+inside+markerEdge)
		notes = after
	}
}

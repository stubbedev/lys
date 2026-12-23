// Package rowranges reads the lists of row indexes that rofi's flags and its
// script modes take.
package rowranges

import (
	"strconv"
	"strings"
)

// Parse reads a dmenu-style index list, "1,3-5,8"; parts that do
// not parse are skipped.
func Parse(raw string) []uint32 {
	var out []uint32
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if start, end, isRange := strings.Cut(part, "-"); isRange {
			a, errA := strconv.ParseUint(strings.TrimSpace(start), 10, 32)
			b, errB := strconv.ParseUint(strings.TrimSpace(end), 10, 32)
			if errA == nil && errB == nil && a <= b {
				for v := uint32(a); ; v++ {
					out = append(out, v)
					if v == uint32(b) {
						break
					}
				}
			}
			continue
		}
		if v, err := strconv.ParseUint(part, 10, 32); err == nil {
			out = append(out, uint32(v))
		}
	}
	return out
}

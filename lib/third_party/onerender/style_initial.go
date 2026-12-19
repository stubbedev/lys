package onerender

import "strconv"

// parseInitialLetter reads initial-letter (CSS Inline 3 section 5.1) into its
// size and sink: both zero for normal. A single number sinks that many whole
// lines (drop); raise sinks one; two numbers give the sink outright.
func parseInitialLetter(ps *PaintStyle, get func(string) string) {
	ps.InitialLetter = [2]float64{}
	var buf [4]string
	fs := appendSpaces(buf[:0], get("initial-letter"))
	if len(fs) == 0 || len(fs) > 2 || fs[0] == "normal" {
		return
	}
	size, err := strconv.ParseFloat(fs[0], 64)
	if err != nil || !(size >= 1) || size > 1000 {
		return
	}
	sink := float64(int(size))
	if len(fs) == 2 {
		switch fs[1] {
		case "drop":
		case "raise":
			sink = 1
		default:
			n, err := strconv.Atoi(fs[1])
			if err != nil || n < 1 || n > 1000 {
				return
			}
			sink = float64(n)
		}
	}
	ps.InitialLetter = [2]float64{size, sink}
}

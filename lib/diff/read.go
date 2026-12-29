package diff

import (
	"fmt"
	"strconv"
	"strings"
)

// Piece is a hunk read back from a patch: the lines it shows of the text
// before and of the one after, changed or not, and how many lines of each
// text stand above them.
type Piece struct {
	Old, New           string
	OldAbove, NewAbove int
}

// Around is the piece with no more than context unchanged lines above its first
// change and below its last.
func (p Piece) Around(context int) Piece {
	before, after := splitLines(p.Old), splitLines(p.New)
	same := func(at func(lines []string, i int) string) int {
		n := 0
		for n < min(len(before), len(after)) && at(before, n) == at(after, n) {
			n++
		}
		return n
	}
	above := same(func(lines []string, i int) string { return lines[i] })
	if above == len(before) && above == len(after) {
		return p
	}
	cut := max(0, above-context)
	before, after = before[cut:], after[cut:]
	below := max(0, same(func(lines []string, i int) string { return lines[len(lines)-1-i] })-context)
	return Piece{
		Old: strings.Join(before[:len(before)-below], ""), New: strings.Join(after[:len(after)-below], ""),
		OldAbove: p.OldAbove + cut, NewAbove: p.NewAbove + cut,
	}
}

// ReadUnified reads the hunks Unified writes.
func ReadUnified(patch string) ([]Piece, error) {
	var out []Piece
	rest := patch
	for rest != "" {
		header, below, _ := strings.Cut(rest, "\n")
		old, now, err := readHeader(header)
		if err != nil {
			return nil, fmt.Errorf("read a patch: hunk %d: %w", len(out)+1, err)
		}
		p := Piece{OldAbove: old.From, NewAbove: now.From}
		if p.Old, p.New, rest, err = readLines(below, old.Len(), now.Len()); err != nil {
			return nil, fmt.Errorf("read a patch: hunk %d: %w", len(out)+1, err)
		}
		out = append(out, p)
	}
	return out, nil
}

func readHeader(line string) (old, now Span, err error) {
	ranges, ok := strings.CutPrefix(line, "@@ -")
	if !ok {
		return old, now, fmt.Errorf("%q heads no hunk", line)
	}
	ranges, _, ok = strings.Cut(ranges, " @@")
	before, after, two := strings.Cut(ranges, " +")
	if !ok || !two {
		return old, now, fmt.Errorf("%q names no lines", line)
	}
	if old, err = readRange(before); err != nil {
		return old, now, err
	}
	now, err = readRange(after)
	return old, now, err
}

// readRange is the span patchRange wrote.
func readRange(s string) (Span, error) {
	first, count, counted := strings.Cut(s, ",")
	from, err := strconv.ParseUint(first, 10, 31)
	n := uint64(1)
	if err == nil && counted {
		n, err = strconv.ParseUint(count, 10, 31)
	}
	if err != nil {
		return Span{}, fmt.Errorf("lines %q: %w", s, err)
	}
	if n > 0 {
		if from == 0 {
			return Span{}, fmt.Errorf("lines %q: the first line is 1", s)
		}
		from--
	}
	return Span{From: int(from), To: int(from + n)}, nil
}

// readLines takes a hunk's lines off patch, old of the text before and now
// of the one after.
func readLines(patch string, old, now int) (before, after, rest string, err error) {
	var texts [2][]byte
	left := [2]int{old, now}
	for left[0] > 0 || left[1] > 0 {
		line, below, _ := strings.Cut(patch, "\n")
		if line == "" {
			return "", "", "", fmt.Errorf("it ends %d and %d lines early", left[0], left[1])
		}
		text := line[1:] + "\n"
		if after, ends := strings.CutPrefix(below, noNewline[1:]); ends {
			text, below = line[1:], after
		}
		var in [2]bool
		switch line[0] {
		case keptMark:
			in = [2]bool{true, true}
		case removedMark:
			in[0] = true
		case addedMark:
			in[1] = true
		default:
			return "", "", "", fmt.Errorf("%q is no line of it", line)
		}
		for side, has := range in {
			if !has {
				continue
			}
			if left[side] == 0 {
				return "", "", "", fmt.Errorf("%q is a line too many", line)
			}
			left[side]--
			texts[side] = append(texts[side], text...)
		}
		patch = below
	}
	return string(texts[0]), string(texts[1]), patch, nil
}

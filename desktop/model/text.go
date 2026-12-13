package model

import (
	"bytes"
	"fmt"
	"iter"
	"strconv"
)

// lines are data's lines, numbered from 0, without their ends.
func lines(data []byte) iter.Seq2[int, []byte] {
	return func(yield func(int, []byte) bool) {
		for n := 0; len(data) > 0; n++ {
			line := data
			if i := bytes.IndexByte(data, '\n'); i >= 0 {
				line, data = data[:i], data[i+1:]
			} else {
				data = nil
			}
			if !yield(n, bytes.TrimSuffix(line, []byte{'\r'})) {
				return
			}
		}
	}
}

// fields splits line at runs of spaces, tabs and line ends into dst,
// reusing it.
func fields(line []byte, dst [][]byte) [][]byte {
	dst = dst[:0]
	start := -1
	for i, c := range line {
		space := c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == '\v'
		switch {
		case space && start >= 0:
			dst = append(dst, line[start:i])
			start = -1
		case !space && start < 0:
			start = i
		}
	}
	if start >= 0 {
		dst = append(dst, line[start:])
	}
	return dst
}

// number is b as a finite float.
func number(b []byte) (float64, error) {
	v, err := strconv.ParseFloat(string(b), 64)
	if err != nil {
		return 0, fmt.Errorf("%w: the number %q: %w", ErrDamaged, b, err)
	}
	if !(vec3{v}).finite() {
		return 0, fmt.Errorf("%w: the number %q", ErrDamaged, b)
	}
	return v, nil
}

// numbers are the numbers bs hold, into dst.
func numbers(bs [][]byte, dst []float64) ([]float64, error) {
	dst = dst[:0]
	for _, b := range bs {
		v, err := number(b)
		if err != nil {
			return nil, err
		}
		dst = append(dst, v)
	}
	return dst, nil
}

// integer is b as an int.
func integer(b []byte) (int, error) {
	v, err := strconv.Atoi(string(b))
	if err != nil {
		return 0, fmt.Errorf("%w: the integer %q: %w", ErrDamaged, b, err)
	}
	return v, nil
}

// withoutComment is line up to a # that begins a comment.
func withoutComment(line []byte) []byte {
	before, _, _ := bytes.Cut(line, []byte{'#'})
	return before
}

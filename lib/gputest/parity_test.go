package gputest

import (
	"errors"
	"image"
	"image/color"
	"strings"
	"testing"
)

type columnBlends []int

func (c columnBlends) At(x, _ int) int { return c[x] }

func TestCompareHoldsEachPixelToItsOwnBound(t *testing.T) {
	cpu := ARGB8888{Pix: []byte{10, 20, 30, 255, 10, 20, 30, 255, 10, 20, 30, 255}, Stride: 12}
	size := image.Pt(3, 1)
	blends := columnBlends{0, 1, 2}
	tests := []struct {
		name string
		gpu  [3]color.RGBA
		base int
		want string
	}{
		{"the CPU's bytes", [3]color.RGBA{{30, 20, 10, 255}, {30, 20, 10, 255}, {30, 20, 10, 255}}, 0, ""},
		{"each pixel off by its blends", [3]color.RGBA{{30, 20, 10, 255}, {31, 20, 10, 255}, {30, 18, 10, 255}}, 0, ""},
		{"off by one where nothing blends", [3]color.RGBA{{31, 20, 10, 255}, {30, 20, 10, 255}, {30, 20, 10, 255}}, 0, "1 of 3, first (0, 0): gpu {31 20 10 255} cpu {30 20 10 255}, bound 0"},
		{"off by one more than its blends", [3]color.RGBA{{30, 20, 10, 255}, {30, 20, 12, 255}, {30, 20, 13, 255}}, 0, "2 of 3, first (1, 0): gpu {30 20 12 255} cpu {30 20 10 255}, bound 1"},
		{"off by one more within the base", [3]color.RGBA{{31, 20, 10, 255}, {30, 20, 12, 255}, {30, 20, 13, 255}}, 1, ""},
	}
	for _, tt := range tests {
		gpu := image.NewRGBA(image.Rectangle{Max: size})
		for x, c := range tt.gpu {
			gpu.SetRGBA(x, 0, c)
		}
		err := Compare(gpu, cpu, size, Bound{Base: tt.base, Blends: blends})
		switch {
		case tt.want == "" && err != nil:
			t.Errorf("%s: %v", tt.name, err)
		case tt.want != "" && (!errors.Is(err, ErrBeyondBound) || !strings.HasSuffix(err.Error(), tt.want)):
			t.Errorf("%s: %v, want %q", tt.name, err, tt.want)
		}
	}
}

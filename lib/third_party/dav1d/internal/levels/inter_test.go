package levels

import "testing"

func TestMaskLayoutOf(t *testing.T) {
	for l, want := range map[PixelLayout]MaskLayout{
		PixelLayoutI400: MaskLayout444,
		PixelLayoutI420: MaskLayout420,
		PixelLayoutI422: MaskLayout422,
		PixelLayoutI444: MaskLayout444,
	} {
		if got := MaskLayoutOf(l); got != want {
			t.Errorf("MaskLayoutOf(%d) = %d, want %d", l, got, want)
		}
	}
}

package imagedecodetest

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"time"
)

// Loops is how many times a GIF's frames play, 0 for ever.
type Loops int

// GIF is a w by h GIF of a frame of each colour, shown for hold.
func GIF(w, h int, loops Loops, hold time.Duration, frames ...color.Color) []byte {
	g := &gif.GIF{LoopCount: int(loops) - 1}
	if loops == 0 {
		g.LoopCount = 0
	}
	for _, c := range frames {
		g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{c}))
		g.Delay = append(g.Delay, int(hold/(10*time.Millisecond)))
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		panic(err)
	}
	return b.Bytes()
}

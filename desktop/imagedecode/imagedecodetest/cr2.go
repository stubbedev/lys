package imagedecodetest

// CR2Options describe a Canon CR2 file: its model (as EXIF names it,
// "Canon EOS 5D Mark II"), its sensor's raw image (W x H samples, the
// masked borders included, an RGGB colour filter array from its first
// pixel), stored as lossless JPEG of Comps components and Bits bits, of
// JPEGRows rows (0 for H), in vertical slices (Slices: how many of the
// first width, that width, the last's width; all 0 for no slices tag),
// the visible area its maker note's
// sensor info gives (Left, Top, Right, Bottom, inclusive; all 0 for no
// sensor info), its white balance as shot (RGGB levels in colour data
// of ColorDataCount values, at its version's place or, for a length of
// no known version, first; nil for none), a preview JPEG (nil none) and
// IFD0's orientation.
type CR2Options struct {
	Model                    string
	W, H                     int
	Samples                  []uint16
	Comps, Bits              int
	JPEGRows                 int
	Slices                   [3]int
	Left, Top, Right, Bottom int
	WB                       []uint16
	ColorDataCount           int
	Preview                  []byte
	Orientation              uint16
}

// CR2 is a Canon CR2 file as o describes it: IFD0 (Canon, the model, the
// preview, the Exif IFD and its maker note) and, three IFDs on, the raw
// image's IFD, its lossless JPEG strip and slices.
func CR2(o CR2Options) []byte {
	raw := &RawIFD{Compression: 6, Strip: CR2Strip(o)}
	if o.Slices != [3]int{} {
		raw.Tags = append(raw.Tags, TIFFTag{0xC640, 3, []float64{float64(o.Slices[0]), float64(o.Slices[1]), float64(o.Slices[2])}})
	}
	note := &RawIFD{}
	if o.Right > 0 {
		note.Tags = append(note.Tags, TIFFTag{0x00E0, 3, []float64{34, float64(o.W), float64(o.H), 1, 1, float64(o.Left), float64(o.Top), float64(o.Right), float64(o.Bottom), 0, 0, 0, 0, 0, 0, 0, 0}})
	}
	if o.WB != nil {
		data := make([]float64, o.ColorDataCount)
		at := max(ColorDataAsShot(o.ColorDataCount), 0)
		for i, v := range o.WB {
			data[at+i] = float64(v)
		}
		note.Tags = append(note.Tags, TIFFTag{0x4001, 3, data})
	}
	exifIFD := &RawIFD{MakerNotes: []MakerNote{{0x927C, note}}}
	ifd2 := &RawIFD{Next: raw}
	ifd1 := &RawIFD{Next: ifd2}
	ifd0 := &RawIFD{Orientation: o.Orientation, JPEG: o.Preview, Next: ifd1, Pointers: []IFDPointer{{0x8769, exifIFD}}, Tags: []TIFFTag{
		{0x010F, 2, ascii("Canon")},
		{0x0110, 2, ascii(o.Model)},
	}}
	return TIFFRaw("II*\x00", ifd0)
}

// ColorDataAsShot is where Canon's colour data of count values holds
// the white balance as shot (RGGB levels), by its version's length; -1
// for a length of no known version.
func ColorDataAsShot(count int) int {
	switch count {
	case 582:
		return 25
	case 653:
		return 34
	case 796, 674, 692, 702, 1227, 1250, 1251, 1337, 1338, 1346, 1273, 1275, 1312, 1313, 1316, 1506, 1560, 1592, 1353, 1602:
		return 63
	case 5120, 1816, 1820, 1824:
		return 71
	case 2024, 3656:
		return 85
	case 3973, 3778:
		return 105
	}
	return -1
}

// CR2Strip is o's raw image as Canon stores it: the samples of each
// slice in turn, row by row within it, run together and cut into the
// lossless JPEG's rows of W/Comps samples of Comps components.
func CR2Strip(o CR2Options) []byte {
	widths := []int{o.W}
	if o.Slices != [3]int{} {
		widths = nil
		for range o.Slices[0] {
			widths = append(widths, o.Slices[1])
		}
		widths = append(widths, o.Slices[2])
	}
	stream := make([]uint16, 0, o.W*o.H)
	x0 := 0
	for _, sw := range widths {
		for y := range o.H {
			stream = append(stream, o.Samples[y*o.W+x0:y*o.W+x0+sw]...)
		}
		x0 += sw
	}
	rows := o.H
	if o.JPEGRows > 0 {
		rows = o.JPEGRows
	}
	return LJ92(stream, o.W*o.H/rows/o.Comps, rows, o.Comps, o.Bits)
}

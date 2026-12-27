package demux

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// flvMetaData is the script tag that describes an FLV file.
const flvMetaData = "onMetaData"

// The AMF 0 type markers script data uses (FLV File Format Specification
// 10.1, E.4.4.2).
const (
	amfNumber      = 0
	amfBoolean     = 1
	amfString      = 2
	amfObject      = 3
	amfMovieClip   = 4
	amfNull        = 5
	amfUndefined   = 6
	amfReference   = 7
	amfECMAArray   = 8
	amfObjectEnd   = 9
	amfStrictArray = 10
	amfDate        = 11
	amfLongString  = 12
	// amfMaxDepth bounds how deep values nest.
	amfMaxDepth = 16
)

// amfValue is a script data value, as far as a reader wants one: a
// number, a string, an array's numbers or an object's properties; the
// zero value for any other.
type amfValue struct {
	number  float64
	text    string
	numbers []float64
	object  map[string]amfValue
}

// readAMF reads the value at f's start, nested in depth others.
func readAMF(f *fields, depth int) (amfValue, error) {
	if depth > amfMaxDepth {
		return amfValue{}, fmt.Errorf("script data nested past %d deep: %w", amfMaxDepth, ErrMalformed)
	}
	var v amfValue
	var err error
	switch marker := f.u8(); marker {
	case amfNumber:
		v.number = math.Float64frombits(f.u64())
	case amfBoolean:
		f.skip(1)
	case amfString, amfMovieClip:
		v.text = validUTF8(f.take(int(f.u16())))
	case amfLongString:
		v.text = validUTF8(f.take(int(f.u32())))
	case amfNull, amfUndefined:
	case amfReference:
		f.skip(2)
	case amfDate:
		f.skip(10)
	case amfECMAArray:
		f.skip(4)
		v.object, err = readAMFObject(f, depth)
	case amfObject:
		v.object, err = readAMFObject(f, depth)
	case amfStrictArray:
		count := f.u32()
		for i := uint32(0); i < count && !f.short && err == nil; i++ {
			var item amfValue
			item, err = readAMF(f, depth+1)
			v.numbers = append(v.numbers, item.number)
		}
	default:
		return amfValue{}, fmt.Errorf("script data of type %d: %w", marker, ErrMalformed)
	}
	if err == nil && f.short {
		err = fmt.Errorf("script data cut short: %w", ErrMalformed)
	}
	return v, err
}

// readAMFObject reads properties up to the end marker, or to the end of
// the data where a writer left the marker out.
func readAMFObject(f *fields, depth int) (map[string]amfValue, error) {
	object := map[string]amfValue{}
	for len(f.b) > 0 {
		name := string(f.take(int(f.u16())))
		if name == "" && len(f.b) > 0 && f.b[0] == amfObjectEnd {
			f.skip(1)
			break
		}
		v, err := readAMF(f, depth+1)
		if err != nil {
			return nil, fmt.Errorf("property %q: %w", name, err)
		}
		object[strings.ToLower(name)] = v
	}
	return object, nil
}

// readScript takes what the script tag t says of the file, when it is the
// first onMetaData of it: how long it is, its frame size, its keyframes
// and its tags.
func (f *flvFile) readScript(t flvTag) error {
	if f.script != nil {
		return nil
	}
	b, err := f.src.load(t.data(), t.size, "script tag")
	if err != nil {
		return err
	}
	data := fields{b: b}
	name, err := readAMF(&data, 0)
	if err != nil || name.text != flvMetaData {
		return err
	}
	v, err := readAMF(&data, 0)
	if err != nil {
		return fmt.Errorf("%s: %w", flvMetaData, err)
	}
	f.script = v.object
	if seconds := v.object["duration"].number; seconds > 0 && seconds < math.MaxInt64/float64(time.Second) {
		f.dur = time.Duration(math.Round(seconds * float64(time.Second)))
	}
	for _, p := range v.object["keyframes"].object["filepositions"].numbers {
		if p >= float64(f.first) && p < float64(f.src.size) {
			f.listed = append(f.listed, int64(p))
		}
	}
	f.meta.offerTag(tagTitle, v.object["title"].text)
	for _, field := range [...]string{"artist", "author", "creator"} {
		f.meta.offerTag(tagArtist, v.object[field].text)
	}
	f.meta.offerTag(tagAlbum, v.object["album"].text)
	return nil
}

// scriptInt is the whole number the file's metadata gives name, zero for
// none.
func (f *flvFile) scriptInt(name string) int {
	if n := f.script[name].number; n >= 1 && n <= math.MaxInt32 {
		return int(n)
	}
	return 0
}

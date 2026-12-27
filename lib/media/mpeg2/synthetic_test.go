package mpeg2

import "slices"

// synthetic is a stream the writer writes, and what its macroblocks must
// use for it to test what it is there to.
type synthetic struct {
	name  string
	write func(w *streamWriter)
	uses  []string
}

var (
	fieldModes = []string{"field picture true motion 1", "field picture true motion 2", "field picture true motion 3", "skipped", "intra", "escape"}
	frameModes = []string{"field picture false motion 1", "field picture false motion 2", "field picture false motion 3", "field DCT", "skipped", "intra", "escape"}
)

// syntheticStreams are functions rather than values, so that the package
// a test builds still runs nothing when it is linked.
func syntheticStreams() []synthetic {
	interlaced := synthSequence{width: 64, height: 64}
	interlaced422 := interlaced
	interlaced422.chroma422 = true
	fields := func(s synthSequence, common synthPicture) func(w *streamWriter) {
		return func(w *streamWriter) {
			w.sequence(s)
			w.group(true, false)
			for i, coding := range []codingType{codingI, codingP, codingB, codingP, codingB} {
				p := common
				p.coding, p.temporalReference = coding, i
				p.structure = topField
				if !p.topFieldFirst {
					p.structure = bottomField
				}
				w.picture(s, p)
				p.structure = frameStructure &^ p.structure
				if coding == codingI {
					p.coding, p.second = codingP, true
				}
				w.picture(s, p)
			}
		}
	}
	frames := func(s synthSequence, common synthPicture) func(w *streamWriter) {
		return func(w *streamWriter) {
			w.sequence(s)
			w.group(true, false)
			common.structure = frameStructure
			for i, coding := range []codingType{codingI, codingB, codingP, codingP, codingB, codingB} {
				p := common
				p.coding, p.temporalReference = coding, i
				p.backwardOnly = i == 1
				w.picture(s, p)
			}
		}
	}
	return []synthetic{
		{"fields-tff", fields(interlaced, synthPicture{topFieldFirst: true, alternateScan: true, dcPrecision: 1}), fieldModes},
		{"fields-bff-422", fields(interlaced422, synthPicture{concealment: true, nonLinear: true, intraTable: 1, dcPrecision: 3}), fieldModes},
		{"frames-tff", frames(interlaced, synthPicture{topFieldFirst: true, concealment: true, intraTable: 1}), frameModes},
		{"frames-bff-422", frames(interlaced422, synthPicture{alternateScan: true, nonLinear: true, dcPrecision: 2}), frameModes},
		{"mpeg1-fullpel", frames(synthSequence{width: 64, height: 64, mpeg1: true, progressive: true}, synthPicture{framePred: true, fullPel: true}), []string{"field picture false motion 2", "skipped", "intra", "escape"}},
	}
}

func (s synthetic) stream(seed uint64) (es []byte, used []string) {
	w := newStreamWriter(seed)
	s.write(w)
	for name := range w.used {
		used = append(used, name)
	}
	slices.Sort(used)
	return w.b, used
}

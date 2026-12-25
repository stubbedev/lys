package onerender

import (
	"fmt"
	"sync"

	"recursiveai.org/go/onefont"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
)

type sfntFile struct {
	data  []byte
	index int
}

type typefaceOnce struct {
	once sync.Once
	tf   *render.Typeface
	err  error
}

type lysFace struct {
	file *typefaceOnce
	own  typefaceOnce
}

func newLysFace() *lysFace { return &lysFace{file: &typefaceOnce{}} }

func (l *lysFace) variant() *lysFace { return &lysFace{file: l.file} }

// Typeface is the lib/render typeface the face's glyphs are drawn with, as
// lys draws its own text: the face of the font file it was read from, at the
// variation instance the face draws its outlines with.
func (f *FontFace) Typeface() (*render.Typeface, error) {
	o := &f.lys.own
	o.once.Do(func() {
		base, err := f.fileTypeface()
		if err != nil {
			o.err = err
			return
		}
		in, ok := f.inst.(*onefont.Instance)
		if !ok {
			o.tf = base
			return
		}
		vars := in.Variations()
		vs := make([]render.Variation, len(vars))
		for i, v := range vars {
			vs[i] = render.Variation{Tag: v.Tag.String(), Value: v.Value}
		}
		o.tf = base.WithVariations(vs...)
	})
	return o.tf, o.err
}

func (f *FontFace) fileTypeface() (*render.Typeface, error) {
	o := f.lys.file
	o.once.Do(func() {
		var ft *font.Font
		if f.sys != nil {
			ft, o.err = f.sys.parsed(f.file)
		} else {
			ft, o.err = render.ParseFont(f.file.data, f.file.index)
		}
		if o.err == nil {
			o.tf, o.err = render.NewTypeface(font.NewFace(ft))
		}
		if o.err != nil {
			o.err = fmt.Errorf("onerender: the typeface of %q: %w", f.Family, o.err)
		}
	})
	return o.tf, o.err
}

// Repaletted reports whether the face draws its colour glyphs in a palette
// font-palette chose rather than the font's first.
func (f *FontFace) Repaletted() bool { return f.palette != nil }

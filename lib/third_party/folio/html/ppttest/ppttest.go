// Package ppttest writes PowerPoint 97–2003 (.ppt) presentations for
// tests: a document of fonts, pictures and slide lists, one main master
// of a colour scheme, text styles and a drawing, and slides of drawings,
// found through a persist directory and a user edit, in a compound file.
package ppttest

import (
	"encoding/binary"
	"slices"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/cfb/cfbtest"
	"github.com/stubbedev/lys/lib/intconv"
)

// PF is a paragraph's properties (TextPFException), each written where
// set: its bullet, bullet character and font, alignment (0 left, 1
// centre, 2 right), left margin, indent and space before.
type PF struct {
	Bullet      *bool
	BulletChar  *rune
	BulletFont  *int
	Align       *int
	LeftMargin  *int
	Indent      *int
	SpaceBefore *int
}

// CF is a run's properties (TextCFException), each written where set:
// bold, italic, underline, font, size in points, and colour, by red,
// green and blue (0xRRGGBB) or by an index into the colour scheme.
type CF struct {
	Bold, Italic, Underline *bool
	Font                    *int
	Size                    *int
	RGB                     *uint32
	Scheme                  *int
}

// Bool, Int and Rune are pointers to their values.
func Bool(v bool) *bool { return &v }

// Int is a pointer to v.
func Int(v int) *int { return &v }

// Rune is a pointer to v.
func Rune(v rune) *rune { return &v }

// U32 is a pointer to v.
func U32(v uint32) *uint32 { return &v }

// Level is a level of a master's text style.
type Level struct {
	PF PF
	CF CF
}

// ParaRun is a run of characters of a paragraph's properties and level.
type ParaRun struct {
	N, Level int
	PF       PF
}

// CharRun is a run of characters of a run's properties.
type CharRun struct {
	N  int
	CF CF
}

// Text is a text of a type (0 title, 1 body, 4 other), its characters
// (paragraphs ending at \r), and its runs, which cover it and one more.
type Text struct {
	Type  int
	Chars string
	Paras []ParaRun
	Runs  []CharRun
}

// Prop is a shape property.
type Prop struct {
	ID      uint16
	Value   uint32
	Complex []byte
}

// Shape is a shape: its anchor (left, top, right, bottom, in master
// units, 576 to an inch) or, in a group, its place in the group's
// coordinates; its type and properties; its picture (from one, of the
// deck's Pictures); the placeholder it fills (OEPlaceholderAtom's
// placementId); its own text, or the text of its slide's outline it
// shows (from one); and for a group, its coordinates and members.
type Shape struct {
	Anchor      [4]int
	Kind        uint16
	Props       []Prop
	Picture     int
	Placeholder byte
	Text        *Text
	Outline     int
	Space       [4]int
	Members     []Shape
}

// Master is the main master: its colour scheme (COLORREFs), its text
// styles by text type, its background's properties and its shapes.
type Master struct {
	Scheme     [8]uint32
	Styles     map[int][]Level
	Background []Prop
	Shapes     []Shape
}

// Slide is a slide: the texts its outline keeps for its placeholders,
// its shapes, its own background (none for its master's), its own
// colour scheme (none for its master's), and whether it hides its
// master's shapes.
type Slide struct {
	Texts          []Text
	Shapes         []Shape
	Background     []Prop
	Scheme         *[8]uint32
	NoMasterShapes bool
}

// Deck is a presentation: its slide size in master units, fonts,
// master, slides and pictures (PNGs, kept in the Pictures stream), its
// title, and whether its current user says it is encrypted.
type Deck struct {
	Width, Height int
	Fonts         []string
	Master        Master
	Slides        []Slide
	Pictures      [][]byte
	Title         string
	Encrypted     bool
}

func u16(b []byte, v int) []byte { return binary.LittleEndian.AppendUint16(b, intconv.Must[uint16](v)) }
func u32(b []byte, v int) []byte { return binary.LittleEndian.AppendUint32(b, intconv.Must[uint32](v)) }

// record is a record of a version, an instance, a type and data.
func record(ver, inst, kind int, body []byte) []byte {
	return append(u32(u16(u16(nil, ver|inst<<4), kind), len(body)), body...)
}

// container is a container record of a type holding records.
func container(inst, kind int, records ...[]byte) []byte {
	return record(0xF, inst, kind, slices.Concat(records...))
}

// color is a ColorIndexStruct of the colour cf names.
func color(cf CF) []byte {
	if cf.Scheme != nil {
		return []byte{0, 0, 0, byte(*cf.Scheme)}
	}
	v := *cf.RGB
	return []byte{byte(v >> 16), byte(v >> 8), byte(v), 0xFE}
}

// pf writes a TextPFException.
func pf(p PF) []byte {
	mask, body := 0, []byte{}
	if p.Bullet != nil {
		mask |= 0x01
		flags := 0
		if *p.Bullet {
			flags = 1
		}
		body = u16(body, flags)
	}
	if p.BulletChar != nil {
		mask |= 0x80
		body = u16(body, int(*p.BulletChar))
	}
	if p.BulletFont != nil {
		mask |= 0x10
		body = u16(body, *p.BulletFont)
	}
	if p.Align != nil {
		mask |= 0x800
		body = u16(body, *p.Align)
	}
	if p.SpaceBefore != nil {
		mask |= 0x2000
		body = u16(body, *p.SpaceBefore&0xFFFF)
	}
	if p.LeftMargin != nil {
		mask |= 0x100
		body = u16(body, *p.LeftMargin)
	}
	if p.Indent != nil {
		mask |= 0x400
		body = u16(body, *p.Indent)
	}
	return append(u32(nil, mask), body...)
}

// cf writes a TextCFException.
func cf(c CF) []byte {
	mask, style := 0, 0
	for bit, v := range map[int]*bool{0x1: c.Bold, 0x2: c.Italic, 0x4: c.Underline} {
		if v != nil {
			mask |= bit
			if *v {
				style |= bit
			}
		}
	}
	var body []byte
	if mask != 0 {
		body = u16(body, style)
	}
	if c.Font != nil {
		mask |= 0x10000
		body = u16(body, *c.Font)
	}
	if c.Size != nil {
		mask |= 0x20000
		body = u16(body, *c.Size)
	}
	if c.RGB != nil || c.Scheme != nil {
		mask |= 0x40000
		body = append(body, color(c)...)
	}
	return append(u32(nil, mask), body...)
}

// text writes a text's header, characters and style.
func text(t Text) []byte {
	units := utf16.Encode([]rune(t.Chars))
	chars := []byte{}
	for _, u := range units {
		chars = u16(chars, int(u))
	}
	var style []byte
	for _, p := range t.Paras {
		style = append(u16(u32(style, p.N), p.Level), pf(p.PF)...)
	}
	for _, r := range t.Runs {
		style = append(u32(style, r.N), cf(r.CF)...)
	}
	return slices.Concat(record(0, 0, 0x0F9F, u32(nil, t.Type)), record(0, 0, 0x0FA0, chars), record(0, 0, 0x0FA1, style))
}

// props writes a shape's properties (FOPT), its picture's first.
func props(ps []Prop, picture int) []byte {
	if picture > 0 {
		ps = append([]Prop{{ID: 0x4104, Value: uint32(picture)}}, ps...)
	}
	var opts, complexes []byte
	for _, p := range ps {
		v := p.Value
		if p.Complex != nil {
			v = uint32(len(p.Complex))
			complexes = append(complexes, p.Complex...)
		}
		opts = binary.LittleEndian.AppendUint32(u16(opts, int(p.ID)), v)
	}
	return record(3, len(ps), 0xF00B, append(opts, complexes...))
}

// drawing writes a drawing: its shapes numbered from id, and its
// background, if any.
func drawing(shapes []Shape, background []Prop, id int) []byte {
	rect := func(r [4]int) []byte { return u32(u32(u32(u32(nil, r[0]), r[1]), r[2]), r[3]) }
	var shape func(s Shape, member bool) []byte
	shape = func(s Shape, member bool) []byte {
		id++
		flags := 0x0A00
		kind := int(s.Kind)
		if s.Members != nil {
			flags |= 0x0001
			kind = 0
		}
		parts := [][]byte{record(2, kind, 0xF00A, u32(u32(nil, id), flags)), props(s.Props, s.Picture)}
		if member {
			parts = append(parts, record(0, 0, 0xF00F, rect(s.Anchor)))
		} else {
			a := s.Anchor
			parts = append(parts, record(0, 0, 0xF010, u16(u16(u16(u16(nil, a[1]), a[0]), a[2]), a[3])))
		}
		if s.Placeholder != 0 {
			parts = append(parts, container(0, 0xF011, record(0, 0, 0x0BC3, append(u32(nil, 0), s.Placeholder, 0, 0, 0))))
		}
		switch {
		case s.Text != nil:
			parts = append(parts, record(0xF, 0, 0xF00D, text(*s.Text)))
		case s.Outline > 0:
			parts = append(parts, record(0xF, 0, 0xF00D, record(0, 0, 0x0F9E, u32(nil, s.Outline-1))))
		}
		if s.Members == nil {
			return container(0, 0xF004, parts...)
		}
		group := container(0, 0xF004, append([][]byte{record(1, 0, 0xF009, rect(s.Space))}, parts...)...)
		for _, m := range s.Members {
			group = append(group, shape(m, true)...)
		}
		return record(0xF, 0, 0xF003, group)
	}
	id++
	tree := container(0, 0xF004, record(1, 0, 0xF009, make([]byte, 16)), record(2, 0, 0xF00A, u32(u32(nil, id), 0x0005)))
	for _, s := range shapes {
		tree = append(tree, shape(s, false)...)
	}
	parts := [][]byte{record(0, 1, 0xF008, make([]byte, 8)), record(0xF, 0, 0xF003, tree)}
	if background != nil {
		id++
		parts = append(parts, container(0, 0xF004, record(2, 1, 0xF00A, u32(u32(nil, id), 0x0C00)), props(background, 0)))
	}
	return container(0, 0x040C, container(0, 0xF002, parts...))
}

// slideAtom is a SlideAtom of a master and the flags of what it takes
// from it.
func slideAtom(master uint32, flags int) []byte {
	b := append(u32(nil, 0), make([]byte, 8)...)
	b = binary.LittleEndian.AppendUint32(b, master)
	return record(2, 0, 0x03EF, u16(u16(u32(b, 0), flags), 0))
}

// scheme is a colour scheme atom.
func scheme(s [8]uint32) []byte {
	var b []byte
	for _, c := range s {
		b = binary.LittleEndian.AppendUint32(b, c)
	}
	return record(0, 1, 0x07F0, b)
}

// Build writes d as a PowerPoint 97 presentation in a compound file.
func Build(d Deck) []byte {
	const masterID = 0x80000000
	var stream []byte
	offsets := map[int]int{}
	put := func(persist int, rec []byte) {
		offsets[persist] = len(stream)
		stream = append(stream, rec...)
	}
	var fonts [][]byte
	for i, f := range d.Fonts {
		face := make([]byte, 68)
		for k, u := range utf16.Encode([]rune(f)) {
			binary.LittleEndian.PutUint16(face[2*k:], u)
		}
		fonts = append(fonts, record(0, i, 0x0FB7, face))
	}
	var store, pictures []byte
	for _, p := range d.Pictures {
		blip := record(0, 0x6E0, 0xF01E, slices.Concat(make([]byte, 16), []byte{0xFF}, p))
		fbse := make([]byte, 36)
		binary.LittleEndian.PutUint32(fbse[20:], intconv.Must[uint32](len(blip)))
		binary.LittleEndian.PutUint32(fbse[28:], intconv.Must[uint32](len(pictures)))
		pictures = append(pictures, blip...)
		store = append(store, record(2, 6, 0xF007, fbse)...)
	}
	dgg := container(0, 0xF000, record(0, 0, 0xF006, make([]byte, 16)), record(0xF, len(d.Pictures), 0xF001, store))
	slideList := [][]byte{}
	for i, s := range d.Slides {
		slideList = append(slideList, record(0, 0, 0x03F3, u32(u32(u32(u32(u32(nil, 3+i), 0), len(s.Texts)), 256+i), 0)))
		for _, t := range s.Texts {
			slideList = append(slideList, text(t))
		}
	}
	docAtom := u32(u32(nil, d.Width), d.Height)
	docAtom = append(docAtom, make([]byte, 32)...)
	doc := container(0, 0x03E8, record(1, 0, 0x03E9, docAtom), container(0, 0x03F2, container(0, 0x07D5, fonts...)),
		container(0, 0x040B, dgg),
		container(1, 0x0FF0, record(0, 0, 0x03F3, u32(binary.LittleEndian.AppendUint32(u32(u32(u32(nil, 2), 0), 0), masterID), 0))),
		container(0, 0x0FF0, slideList...))
	put(1, doc)
	master := [][]byte{slideAtom(0, 0), scheme(d.Master.Scheme)}
	for _, kind := range []int{0, 1, 2, 4, 5, 6, 7, 8} {
		levels, ok := d.Master.Styles[kind]
		if !ok {
			continue
		}
		b := u16(nil, len(levels))
		for i, l := range levels {
			if kind >= 5 {
				b = u16(b, i)
			}
			b = append(append(b, pf(l.PF)...), cf(l.CF)...)
		}
		master = append(master, record(0, kind, 0x0FA3, b))
	}
	master = append(master, drawing(d.Master.Shapes, d.Master.Background, 1024))
	put(2, container(0, 0x03F8, master...))
	for i, s := range d.Slides {
		flags := 0x2
		if !s.NoMasterShapes {
			flags |= 0x1
		}
		if s.Background == nil {
			flags |= 0x4
		}
		parts := [][]byte{slideAtom(masterID, flags)}
		if s.Scheme != nil {
			parts[0] = slideAtom(masterID, flags&^0x2)
			parts = append(parts, scheme(*s.Scheme))
		}
		parts = append(parts, drawing(s.Shapes, s.Background, 2048+1024*i))
		put(3+i, container(0, 0x03EE, parts...))
	}
	dirAt := len(stream)
	n := 2 + len(d.Slides)
	dir := u32(nil, 1|n<<20)
	for p := 1; p <= n; p++ {
		dir = u32(dir, offsets[p])
	}
	stream = append(stream, record(0, 0, 0x1772, dir)...)
	editAt := len(stream)
	edit := u32(nil, 0)
	edit = append(u16(edit, 0), 0, 3)
	edit = u32(u32(u32(u32(edit, 0), dirAt), 1), n+1)
	stream = append(stream, record(0, 0, 0x0FF5, u32(u16(u16(edit, 1), 0), 0))...)
	token := 0xE391C05F
	if d.Encrypted {
		token = 0xF3D1C4DF
	}
	user := record(0, 0, 0x0FF6, u32(u32(u32(u32(nil, 0x14), token), editAt), 0))
	files := []cfbtest.File{{Path: "PowerPoint Document", Data: stream}, {Path: "Current User", Data: user}}
	if len(pictures) > 0 {
		files = append(files, cfbtest.File{Path: "Pictures", Data: pictures})
	}
	if d.Title != "" {
		files = append(files, cfbtest.File{Path: "\x05SummaryInformation", Data: cfbtest.Summary(d.Title)})
	}
	return cfbtest.Build(files, 9)
}

// rgb is a COLORREF of red, green and blue.
func rgb(r, g, b uint32) uint32 { return r | g<<8 | b<<16 }

// Sample is a PowerPoint 97 presentation titled "Review" of two 10 by
// 7.5 inch slides on a master of a white background, a navy title
// style centred at 44 points, a body style of bullets at 32 and 28
// points, a teal bar along its foot and a title placeholder whose
// prompt never shows. The first slide: its outline's title "Quarterly
// Review" and body of two bulleted points, the first bold, and a
// deeper one; a red picture; a green ellipse; and a text box of its
// own, "Free text", blue italic at 20 points aligned right. The second
// slide: a yellow background of its own, its master's bar hidden, its
// title "Second slide", and a group of a red and a blue square.
func Sample(png []byte) []byte {
	fill := func(c uint32) Prop { return Prop{ID: 0x0181, Value: c} }
	noLine := Prop{ID: 0x01FF, Value: 0x00080000}
	return Build(Deck{
		Width: 5760, Height: 4320, Title: "Review",
		Fonts:    []string{"Arial"},
		Pictures: [][]byte{png},
		Master: Master{
			Scheme: [8]uint32{rgb(255, 255, 255), rgb(0, 0, 0), rgb(128, 128, 128), rgb(0, 0, 128), rgb(0, 128, 128), rgb(0, 128, 0), rgb(0, 0, 255), rgb(128, 0, 128)},
			Styles: map[int][]Level{
				0: {{PF: PF{Align: Int(1)}, CF: CF{Size: Int(44), Scheme: Int(3), Font: Int(0)}}},
				1: {
					{PF: PF{Bullet: Bool(true), BulletChar: Rune('•'), LeftMargin: Int(432), Indent: Int(0)}, CF: CF{Size: Int(32), Scheme: Int(1), Font: Int(0)}},
					{PF: PF{Bullet: Bool(true), BulletChar: Rune('–'), LeftMargin: Int(936), Indent: Int(504)}, CF: CF{Size: Int(28), Scheme: Int(1), Font: Int(0)}},
				},
				4: {{CF: CF{Size: Int(18), Scheme: Int(1), Font: Int(0)}}},
			},
			Background: []Prop{fill(0x08000000), noLine},
			Shapes: []Shape{
				{Anchor: [4]int{0, 4200, 5760, 4320}, Kind: 1, Props: []Prop{fill(0x08000004), noLine}},
				{Anchor: [4]int{288, 288, 5472, 1008}, Kind: 1, Placeholder: 1, Props: []Prop{{ID: 0x01BF, Value: 0x00100000}, noLine},
					Text: &Text{Type: 0, Chars: "Click to edit Master title style"}},
			},
		},
		Slides: []Slide{
			{
				Texts: []Text{
					{Type: 0, Chars: "Quarterly Review", Paras: []ParaRun{{N: 17}}, Runs: []CharRun{{N: 17}}},
					{Type: 1, Chars: "First point\rSecond point\rDeeper", Paras: []ParaRun{{N: 12}, {N: 13}, {N: 7, Level: 1}},
						Runs: []CharRun{{N: 5, CF: CF{Bold: Bool(true)}}, {N: 27}}},
				},
				Shapes: []Shape{
					{Anchor: [4]int{288, 288, 5472, 1008}, Kind: 1, Placeholder: 13, Outline: 1, Props: []Prop{{ID: 0x01BF, Value: 0x00100000}, noLine, {ID: 0x0087, Value: 1}}},
					{Anchor: [4]int{288, 1152, 3456, 3456}, Kind: 1, Placeholder: 14, Outline: 2, Props: []Prop{{ID: 0x01BF, Value: 0x00100000}, noLine}},
					{Anchor: [4]int{3744, 1152, 4608, 1728}, Kind: 75, Picture: 1},
					{Anchor: [4]int{4032, 2304, 5184, 3456}, Kind: 3, Props: []Prop{fill(rgb(0, 255, 0)), noLine}},
					{Anchor: [4]int{288, 3600, 5472, 3960}, Kind: 202, Props: []Prop{{ID: 0x01BF, Value: 0x00100000}, noLine},
						Text: &Text{Type: 4, Chars: "Free text", Paras: []ParaRun{{N: 10, PF: PF{Align: Int(2)}}},
							Runs: []CharRun{{N: 10, CF: CF{Italic: Bool(true), Size: Int(20), RGB: U32(0x0000FF)}}}}},
				},
			},
			{
				Texts:          []Text{{Type: 0, Chars: "Second slide", Paras: []ParaRun{{N: 13}}, Runs: []CharRun{{N: 13}}}},
				Background:     []Prop{fill(rgb(255, 255, 0)), noLine},
				NoMasterShapes: true,
				Shapes: []Shape{
					{Anchor: [4]int{288, 288, 5472, 1008}, Kind: 1, Placeholder: 13, Outline: 1, Props: []Prop{{ID: 0x01BF, Value: 0x00100000}, noLine}},
					{Anchor: [4]int{1152, 1728, 2304, 2304}, Space: [4]int{0, 0, 200, 100}, Members: []Shape{
						{Anchor: [4]int{0, 0, 100, 100}, Kind: 1, Props: []Prop{fill(rgb(255, 0, 0)), noLine}},
						{Anchor: [4]int{100, 0, 200, 100}, Kind: 1, Props: []Prop{fill(rgb(0, 0, 255)), noLine}},
					}},
				},
			},
		},
	})
}

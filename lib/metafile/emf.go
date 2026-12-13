package metafile

import (
	"fmt"
	"math"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The EMF records drawn (MS-EMF 2.1.1).
const (
	emrHeader               = 1
	emrPolyBezier           = 2
	emrPolygon              = 3
	emrPolyline             = 4
	emrPolyBezierTo         = 5
	emrPolylineTo           = 6
	emrPolyPolyline         = 7
	emrPolyPolygon          = 8
	emrSetWindowExtEx       = 9
	emrSetWindowOrgEx       = 10
	emrSetViewportExtEx     = 11
	emrSetViewportOrgEx     = 12
	emrEOF                  = 14
	emrSetMapMode           = 17
	emrSetBkMode            = 18
	emrSetPolyFillMode      = 19
	emrSetTextAlign         = 22
	emrSetTextColor         = 24
	emrSetBkColor           = 25
	emrMoveToEx             = 27
	emrSaveDC               = 33
	emrRestoreDC            = 34
	emrSetWorldTransform    = 35
	emrModifyWorldTransform = 36
	emrSelectObject         = 37
	emrCreatePen            = 38
	emrCreateBrushIndirect  = 39
	emrDeleteObject         = 40
	emrEllipse              = 42
	emrRectangle            = 43
	emrRoundRect            = 44
	emrArc                  = 45
	emrChord                = 46
	emrPie                  = 47
	emrLineTo               = 54
	emrBeginPath            = 59
	emrEndPath              = 60
	emrCloseFigure          = 61
	emrFillPath             = 62
	emrStrokeAndFillPath    = 63
	emrStrokePath           = 64
	emrBitBlt               = 76
	emrStretchBlt           = 77
	emrStretchDIBits        = 81
	emrExtCreateFontW       = 82
	emrExtTextOutW          = 84
	emrPolyBezier16         = 85
	emrPolygon16            = 86
	emrPolyline16           = 87
	emrPolyBezierTo16       = 88
	emrPolylineTo16         = 89
	emrPolyPolyline16       = 90
	emrPolyPolygon16        = 91
	emrExtCreatePen         = 95

	emrExcludeClipRect         = 29
	emrIntersectClipRect       = 30
	emrAngleArc                = 41
	emrArcTo                   = 55
	emrPolyDraw                = 56
	emrSetArcDirection         = 57
	emrSelectClipPath          = 67
	emrExtSelectClipRgn        = 75
	emrExtTextOutA             = 83
	emrPolyDraw16              = 92
	emrCreateMonoBrush         = 93
	emrCreateDIBPatternBrushPt = 94
	emrSmallTextOut            = 108
)

// playEMF plays an EMF: its header's bounds, in device units, are the
// view box, and its frame, in hundredths of a millimetre, its size.
func playEMF(b []byte) ([]byte, error) {
	p := newPlayer()
	if len(b) < 88 {
		return nil, fmt.Errorf("%w: an EMF header cut short", ErrFormat)
	}
	bl, bt, br, bb := s32(b[8:]), s32(b[12:]), s32(b[16:]), s32(b[20:])
	fl, ft, fr, fb := s32(b[24:]), s32(b[28:]), s32(b[32:]), s32(b[36:])
	devW, devH, mmW, mmH := s32(b[72:]), s32(b[76:]), s32(b[80:]), s32(b[84:])
	w, h := math.Abs(float64(float64(float64((fr-fl)/100)/25.4)*96)), math.Abs(float64(float64(float64((fb-ft)/100)/25.4)*96))
	view := [4]float64{bl, bt, br - bl + 1, bb - bt + 1}
	if (view[2] <= 1 || view[3] <= 1) && mmW > 0 && mmH > 0 {
		view = [4]float64{float64(float64(float64(fl/100)*devW) / mmW), float64(float64(float64(ft/100)*devH) / mmH), float64(float64(float64((fr-fl)/100)*devW) / mmW), float64(float64(float64((fb-ft)/100)*devH) / mmH)}
	}
	if w == 0 || h == 0 {
		w, h = view[2], view[3]
	}
	p.view = view
	p.plus = plus{dpiX: 96, dpiY: 96, state: plusState{world: identity}}
	for at, n := 0, 0; at+8 <= len(b) && n < maxRecords; n++ {
		if p.out.Len()+p.path.Len() > maxOutput {
			return nil, fmt.Errorf("%w: past %d bytes of SVG", ErrTooLarge, maxOutput)
		}
		kind, size := le32(b[at:]), int(le32(b[at+4:]))
		if size < 8 || at+size > len(b) {
			break
		}
		r := b[at+8 : at+size]
		at += size
		if kind == emrEOF {
			break
		}
		if kind == emrComment {
			p.muted = false
			p.plusComment(r)
			continue
		}
		p.muted = p.plus.on && !p.plus.getDC
		p.emfRecord(kind, r)
	}
	if view[2] <= 0 || view[3] <= 0 || w <= 0 || h <= 0 {
		return nil, fmt.Errorf("%w: an EMF of no extent", ErrFormat)
	}
	return p.document(w, h, view), nil
}

// emfPoints reads n points of 32-bit (wide) or 16-bit coordinates.
func emfPoints(r []byte, n int, wide bool) []point {
	size := 4
	if wide {
		size = 8
	}
	if n < 0 || n*size > len(r) {
		return nil
	}
	ps := make([]point, n)
	for i := range ps {
		if wide {
			ps[i] = point{s32(r[8*i:]), s32(r[8*i+4:])}
		} else {
			ps[i] = point{s16(r[4*i:]), s16(r[4*i+2:])}
		}
	}
	return ps
}

// beziers flattens cubic Bézier segments from start through the control
// and end points of ps, three a segment.
func beziers(start point, ps []point) []point {
	out := []point{start}
	for i := 0; i+2 < len(ps); i += 3 {
		a, c1, c2, z := out[len(out)-1], ps[i], ps[i+1], ps[i+2]
		for k := 1; k <= 12; k++ {
			t := float64(float64(k) / 12)
			u := 1 - t
			bx := float64(float64(float64(u*u)*u)*a.x) + float64(float64(float64(float64(3*u)*u)*t)*c1.x) + float64(float64(float64(float64(3*u)*t)*t)*c2.x) + float64(float64(float64(t*t)*t)*z.x)
			by := float64(float64(float64(u*u)*u)*a.y) + float64(float64(float64(float64(3*u)*u)*t)*c1.y) + float64(float64(float64(float64(3*u)*t)*t)*c2.y) + float64(float64(float64(t*t)*t)*z.y)
			out = append(out, point{bx, by})
		}
	}
	return out
}

// emfRecord plays one EMF record.
func (p *player) emfRecord(kind uint32, r []byte) {
	i32 := func(i int) float64 {
		if 4*i+4 > len(r) {
			return 0
		}
		return s32(r[4*i:])
	}
	u32 := func(i int) uint32 {
		if 4*i+4 > len(r) {
			return 0
		}
		return le32(r[4*i:])
	}
	switch kind {
	case emrSaveDC:
		p.save()
	case emrRestoreDC:
		n := int(i32(0))
		if n < 0 && -n <= len(p.saved) {
			k := len(p.saved) + n
			p.dc, p.saved = p.saved[k], p.saved[:k]
		}
	case emrSetMapMode:
		p.dc.mapMode = int(i32(0))
	case emrSetWindowExtEx:
		p.dc.winExt = point{i32(0), i32(1)}
	case emrSetWindowOrgEx:
		p.dc.winOrg = point{i32(0), i32(1)}
	case emrSetViewportExtEx:
		p.dc.vpExt = point{i32(0), i32(1)}
	case emrSetViewportOrgEx:
		p.dc.vpOrg = point{i32(0), i32(1)}
	case emrSetBkMode:
		p.dc.bkOpaque = i32(0) == 2
	case emrSetPolyFillMode:
		p.dc.fill = map[bool]string{true: "nonzero", false: "evenodd"}[i32(0) == 2]
	case emrSetTextAlign:
		p.dc.align = int(i32(0))
	case emrSetTextColor:
		if len(r) >= 4 {
			p.dc.text = colorRef(r)
		}
	case emrSetBkColor:
		if len(r) >= 4 {
			p.dc.bk = colorRef(r)
		}
	case emrMoveToEx:
		p.dc.cur = point{i32(0), i32(1)}
		if p.inPath {
			q := p.pt(p.dc.cur.x, p.dc.cur.y)
			p.path.WriteString("M" + num(q.x) + " " + num(q.y))
		}
	case emrLineTo:
		to := point{i32(0), i32(1)}
		p.lineTo([]point{to})
	case emrSetWorldTransform:
		if len(r) >= 24 {
			p.dc.world = xform(r)
		}
	case emrModifyWorldTransform:
		if len(r) >= 28 {
			m := xform(r)
			switch u32(6) {
			case 1:
				p.dc.world = identity
			case 2:
				p.dc.world = m.then(p.dc.world)
			case 3:
				p.dc.world = p.dc.world.then(m)
			case 4:
				p.dc.world = m
			}
		}
	case emrCreatePen:
		if len(r) >= 20 {
			o := &object{kind: objPen, pen: pen{style: int(u32(1)), width: i32(2), color: colorRef(r[16:])}}
			if o.pen.style&0x0F == 5 {
				o.pen.color = ""
			}
			p.put(int(u32(0)), o)
		}
	case emrExtCreatePen:
		if len(r) >= 36 {
			o := &object{kind: objPen, pen: pen{style: int(u32(5)), width: i32(6), color: colorRef(r[32:])}}
			if o.pen.style&0x0F == 5 {
				o.pen.color = ""
			}
			p.put(int(u32(0)), o)
		}
	case emrCreateBrushIndirect:
		if len(r) >= 16 {
			o := &object{kind: objBrush, brush: brush{color: colorRef(r[8:])}}
			switch u32(1) {
			case 1:
				o.brush.color = ""
			case 2:
				o.brush = p.hatchBrush(int(u32(3)), o.brush.color)
			}
			p.put(int(u32(0)), o)
		}
	case emrExtCreateFontW:
		if len(r) >= 4+92 {
			lf := r[4:]
			f := font{height: s32(lf), escapement: s32(lf[8:]), weight: int(s32(lf[16:])), italic: lf[20] != 0, under: lf[21] != 0, strike: lf[22] != 0}
			var units []uint16
			for i := 28; i+1 < 92; i += 2 {
				u := le16(lf[i:])
				if u == 0 {
					break
				}
				units = append(units, u)
			}
			f.face = string(utf16.Decode(units))
			p.put(int(u32(0)), &object{kind: objFont, font: f})
		}
	case emrSelectObject:
		if i := u32(0); i&0x80000000 != 0 {
			p.stock(int(i & 0x7FFFFFFF))
		} else {
			p.sel(int(i))
		}
	case emrDeleteObject:
		if i := int(u32(0)); i < len(p.objects) {
			p.objects[i] = nil
		}
	case emrRectangle:
		p.rect(box{i32(0), i32(1), i32(2), i32(3)}, 0, 0)
	case emrRoundRect:
		p.rect(box{i32(0), i32(1), i32(2), i32(3)}, i32(4), i32(5))
	case emrEllipse:
		p.ellipse(box{i32(0), i32(1), i32(2), i32(3)})
	case emrArc:
		p.arc(box{i32(0), i32(1), i32(2), i32(3)}, point{i32(4), i32(5)}, point{i32(6), i32(7)}, arcOpen)
	case emrChord:
		p.arc(box{i32(0), i32(1), i32(2), i32(3)}, point{i32(4), i32(5)}, point{i32(6), i32(7)}, arcChord)
	case emrPie:
		p.arc(box{i32(0), i32(1), i32(2), i32(3)}, point{i32(4), i32(5)}, point{i32(6), i32(7)}, arcPie)
	case emrPolygon, emrPolyline, emrPolygon16, emrPolyline16:
		wide := kind == emrPolygon || kind == emrPolyline
		ps := emfPoints(r[min(20, len(r)):], int(u32(4)), wide)
		p.poly([][]point{ps}, kind == emrPolygon || kind == emrPolygon16)
	case emrPolyBezier, emrPolyBezier16:
		ps := emfPoints(r[min(20, len(r)):], int(u32(4)), kind == emrPolyBezier)
		if len(ps) > 0 {
			p.poly([][]point{beziers(ps[0], ps[1:])}, false)
		}
	case emrPolylineTo, emrPolylineTo16:
		p.lineTo(emfPoints(r[min(20, len(r)):], int(u32(4)), kind == emrPolylineTo))
	case emrPolyBezierTo, emrPolyBezierTo16:
		ps := emfPoints(r[min(20, len(r)):], int(u32(4)), kind == emrPolyBezierTo)
		curve := beziers(p.dc.cur, ps)
		p.lineTo(curve[1:])
	case emrPolyPolygon, emrPolyPolyline, emrPolyPolygon16, emrPolyPolyline16:
		wide := kind == emrPolyPolygon || kind == emrPolyPolyline
		n, total := int(u32(4)), int(u32(5))
		if n < 0 || 24+4*n > len(r) {
			return
		}
		ps := emfPoints(r[24+4*n:], total, wide)
		var subs [][]point
		at := 0
		for k := range n {
			count := int(le32(r[24+4*k:]))
			if count < 0 || at+count > len(ps) {
				break
			}
			subs = append(subs, ps[at:at+count])
			at += count
		}
		p.poly(subs, kind == emrPolyPolygon || kind == emrPolyPolygon16)
	case emrBeginPath:
		p.inPath = true
		p.path.Reset()
	case emrEndPath:
		p.inPath = false
	case emrCloseFigure:
		if p.inPath {
			p.path.WriteString("Z")
		}
	case emrFillPath, emrStrokeAndFillPath, emrStrokePath:
		if p.path.Len() > 0 {
			p.emit(`<path d="` + p.path.String() + `" ` + p.paint(kind != emrStrokePath, kind != emrFillPath) + "/>")
		}
		p.path.Reset()
	case emrExtTextOutW, emrExtTextOutA:
		if len(r) < 68 {
			return
		}
		x, y := i32(7), i32(8)
		n, off, offDx := int(u32(9)), int(u32(10))-8, int(u32(16))-8
		wide := kind == emrExtTextOutW
		size := n
		if wide {
			size = 2 * n
		}
		if n <= 0 || off < 0 || off+size > len(r) {
			return
		}
		text := string(fromCP1252(r[off : off+n]))
		if wide {
			units := make([]uint16, n)
			for i := range units {
				units[i] = le16(r[off+2*i:])
			}
			text = string(utf16.Decode(units))
		}
		var dx []float64
		if offDx > 0 && offDx+4*n <= len(r) && len([]rune(text)) == n {
			for i := range n {
				dx = append(dx, s32(r[offDx+4*i:]))
			}
		}
		p.textAt(x, y, text, dx)
	case emrSmallTextOut:
		if len(r) < 28 {
			return
		}
		x, y, n, opts := i32(0), i32(1), int(u32(2)), u32(3)
		at := 28
		if opts&0x100 == 0 {
			at += 16
		}
		if n <= 0 {
			return
		}
		if opts&0x200 != 0 {
			if at+n <= len(r) {
				p.textOut(x, y, string(fromCP1252(r[at:at+n])))
			}
			return
		}
		if at+2*n <= len(r) {
			units := make([]uint16, n)
			for i := range units {
				units[i] = le16(r[at+2*i:])
			}
			p.textOut(x, y, string(utf16.Decode(units)))
		}
	case emrIntersectClipRect:
		p.clipRect(box{i32(0), i32(1), i32(2), i32(3)}, rgnAnd)
	case emrExcludeClipRect:
		p.clipRect(box{i32(0), i32(1), i32(2), i32(3)}, rgnDiff)
	case emrSelectClipPath:
		if p.path.Len() > 0 {
			p.clipTo(p.path.String(), int(i32(0)))
			p.path.Reset()
		}
	case emrExtSelectClipRgn:
		size, mode := int(u32(0)), int(u32(1))
		if size < 32 || 8+size > len(r) {
			if mode == rgnCopy {
				p.dc.clip = nil
			}
			return
		}
		rgn := r[8 : 8+size]
		count := int(le32(rgn[8:]))
		var rects [][]point
		for i := 0; i < count && 32+16*i+16 <= len(rgn); i++ {
			q := rgn[32+16*i:]
			l, t, rr, b := s32(q), s32(q[4:]), s32(q[8:]), s32(q[12:])
			rects = append(rects, []point{{l, t}, {rr, t}, {rr, b}, {l, b}})
		}
		p.clipTo(pathData(rects, true), mode)
	case emrSetArcDirection:
		p.dc.clockwise = i32(0) == 2
	case emrArcTo:
		start := point{i32(4), i32(5)}
		p.arcTo(box{i32(0), i32(1), i32(2), i32(3)}, start, point{i32(6), i32(7)})
	case emrAngleArc:
		cx, cy, radius := i32(0), i32(1), float64(u32(2))
		a0, sweep := float64(math.Float32frombits(u32(3))), float64(math.Float32frombits(u32(4)))
		start := point{cx + float64(radius*gomath.Cos(float64(float64(a0*math.Pi)/180))), cy - float64(radius*gomath.Sin(float64(float64(a0*math.Pi)/180)))}
		end := point{cx + float64(radius*gomath.Cos(float64(float64((a0+sweep)*math.Pi)/180))), cy - float64(radius*gomath.Sin(float64(float64((a0+sweep)*math.Pi)/180)))}
		was := p.dc.clockwise
		p.dc.clockwise = sweep < 0
		p.arcTo(box{cx - radius, cy - radius, cx + radius, cy + radius}, start, end)
		p.dc.clockwise = was
	case emrPolyDraw, emrPolyDraw16:
		n := int(u32(4))
		ps := emfPoints(r[min(20, len(r)):], n, kind == emrPolyDraw)
		size := 4
		if kind == emrPolyDraw {
			size = 8
		}
		types := 20 + size*n
		if ps == nil || types+n > len(r) {
			return
		}
		p.polyDraw(ps, r[types:types+n])
	case emrCreateDIBPatternBrushPt, emrCreateMonoBrush:
		if len(r) >= 24 {
			off, size := int(u32(2))-8, int(u32(3))
			bits, bitsSize := int(u32(4))-8, int(u32(5))
			if off >= 0 && off+size <= len(r) && bits >= 0 && bits+bitsSize <= len(r) {
				b := p.bitmapBrush(append(append([]byte{}, r[off:off+size]...), r[bits:bits+bitsSize]...))
				p.put(int(u32(0)), &object{kind: objBrush, brush: b})
			}
		}
	case emrStretchDIBits:
		if len(r) >= 72 {
			off, size := int(u32(10))-8, int(u32(11))
			bits, bitsSize := int(u32(12))-8, int(u32(13))
			if off >= 0 && off+size <= len(r) && bits >= 0 && bits+bitsSize <= len(r) {
				p.bitmap(i32(4), i32(5), i32(16), i32(17), append(append([]byte{}, r[off:off+size]...), r[bits:bits+bitsSize]...))
			}
		}
	case emrStretchBlt, emrBitBlt:
		const at = 76
		if len(r) >= at+16 {
			off, size := int(le32(r[at:]))-8, int(le32(r[at+4:]))
			bits, bitsSize := int(le32(r[at+8:]))-8, int(le32(r[at+12:]))
			w, h := i32(6), i32(7)
			if size > 0 && off >= 0 && off+size <= len(r) && bits >= 0 && bits+bitsSize <= len(r) {
				p.bitmap(i32(4), i32(5), w, h, append(append([]byte{}, r[off:off+size]...), r[bits:bits+bitsSize]...))
			}
		}
	}
}

// lineTo draws lines from the current position through ps, into the open
// path when one is being recorded.
func (p *player) lineTo(ps []point) {
	if len(ps) == 0 {
		return
	}
	if p.inPath {
		for _, q := range ps {
			o := p.pt(q.x, q.y)
			p.path.WriteString("L" + num(o.x) + " " + num(o.y))
		}
	} else {
		p.poly([][]point{append([]point{p.dc.cur}, ps...)}, false)
	}
	p.dc.cur = ps[len(ps)-1]
}

// xform reads an XFORM: eM11, eM12, eM21, eM22, eDx, eDy, as float32s.
func xform(r []byte) matrix {
	f := func(i int) float64 { return float64(math.Float32frombits(le32(r[4*i:]))) }
	return matrix{a: f(0), b: f(1), c: f(2), d: f(3), e: f(4), f: f(5)}
}

// arcTo draws a line from the current position to the start of an arc
// and the arc, and leaves the current position at its end.
func (p *player) arcTo(bx box, start, end point) {
	if pts := p.arcPoints(bx, start, end, arcOpen); len(pts) > 0 {
		p.lineTo(pts)
	}
}

// polyDraw draws points by their types (PT_*): moves, lines and Bézier
// curves, figures closed where a point says.
func (p *player) polyDraw(ps []point, types []byte) {
	var subs [][]point
	var cur []point
	start := p.dc.cur
	for i := 0; i < len(ps); i++ {
		switch types[i] &^ 1 {
		case 6:
			if len(cur) > 1 {
				subs = append(subs, cur)
			}
			cur = []point{ps[i]}
		case 2:
			if len(cur) == 0 {
				cur = []point{start}
			}
			cur = append(cur, ps[i])
		case 4:
			if i+2 >= len(ps) {
				i = len(ps)
				continue
			}
			if len(cur) == 0 {
				cur = []point{start}
			}
			cur = append(cur, beziers(cur[len(cur)-1], ps[i:i+3])[1:]...)
			i += 2
		}
		if types[min(i, len(types)-1)]&1 != 0 && len(cur) > 0 {
			cur = append(cur, cur[0])
		}
	}
	if len(cur) > 1 {
		subs = append(subs, cur)
	}
	if len(subs) > 0 {
		last := subs[len(subs)-1]
		p.poly(subs, false)
		p.dc.cur = last[len(last)-1]
	}
}

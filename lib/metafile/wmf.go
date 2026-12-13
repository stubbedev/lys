package metafile

import (
	"fmt"
	"math"
	"strings"
)

// The WMF records drawn (MS-WMF 2.1.1.1).
const (
	wmfEOF               = 0x0000
	wmfSaveDC            = 0x001E
	wmfSetBkMode         = 0x0102
	wmfSetPolyFillMode   = 0x0106
	wmfRestoreDC         = 0x0127
	wmfSelectObject      = 0x012D
	wmfSetTextAlign      = 0x012E
	wmfDeleteObject      = 0x01F0
	wmfSetBkColor        = 0x0201
	wmfSetTextColor      = 0x0209
	wmfSetWindowOrg      = 0x020B
	wmfSetWindowExt      = 0x020C
	wmfSetViewportOrg    = 0x020D
	wmfSetViewportExt    = 0x020E
	wmfLineTo            = 0x0213
	wmfMoveTo            = 0x0214
	wmfCreatePen         = 0x02FA
	wmfCreateFont        = 0x02FB
	wmfCreateBrush       = 0x02FC
	wmfPolygon           = 0x0324
	wmfPolyline          = 0x0325
	wmfEllipse           = 0x0418
	wmfRectangle         = 0x041B
	wmfTextOut           = 0x0521
	wmfPolyPolygon       = 0x0538
	wmfRoundRect         = 0x061C
	wmfArc               = 0x0817
	wmfPie               = 0x081A
	wmfChord             = 0x0830
	wmfDIBBitBlt         = 0x0940
	wmfExtTextOut        = 0x0A32
	wmfDIBStretchBlt     = 0x0B41
	wmfStretchDIB        = 0x0F43
	wmfCreatePalette     = 0x00F7
	wmfCreatePattern     = 0x01F9
	wmfCreateRegion      = 0x06FF
	wmfDIBCreatePattern  = 0x0142
	wmfExcludeClipRect   = 0x0415
	wmfIntersectClipRect = 0x0416
)

// playWMF plays a WMF: its placeable header's bounds and resolution, when
// it has one, size the picture; else its window does.
func playWMF(b []byte) ([]byte, error) {
	p := newPlayer()
	p.logical = true
	p.view = [4]float64{-1 << 20, -1 << 20, 1 << 21, 1 << 21}
	at := 0
	var view [4]float64
	w, h := 0.0, 0.0
	if le32(b) == 0x9AC6CDD7 {
		l, t, r, bt, inch := s16(b[6:]), s16(b[8:]), s16(b[10:]), s16(b[12:]), float64(le16(b[14:]))
		if inch <= 0 {
			inch = 1440
		}
		view = [4]float64{l, t, r - l, bt - t}
		p.view = view
		w, h = math.Abs(float64((r-l)/inch*96)), math.Abs(float64((bt-t)/inch*96))
		at = 22
	}
	if at+18 > len(b) {
		return nil, fmt.Errorf("%w: a WMF header cut short", ErrFormat)
	}
	header := int(le16(b[at+2:])) * 2
	at += header
	for n := 0; at+6 <= len(b) && n < maxRecords; n++ {
		if p.out.Len()+p.path.Len() > maxOutput {
			return nil, fmt.Errorf("%w: past %d bytes of SVG", ErrTooLarge, maxOutput)
		}
		size := int(le32(b[at:])) * 2
		fn := le16(b[at+4:])
		if size < 6 || at+size > len(b) {
			break
		}
		r := b[at+6 : at+size]
		at += size
		if fn == wmfEOF {
			break
		}
		p.wmfRecord(fn, r)
	}
	if view[2] == 0 || view[3] == 0 {
		view = [4]float64{p.dc.winOrg.x, p.dc.winOrg.y, p.dc.winExt.x, p.dc.winExt.y}
		w, h = math.Abs(view[2]), math.Abs(view[3])
	}
	if view[2] == 0 || view[3] == 0 || w == 0 || h == 0 {
		return nil, fmt.Errorf("%w: a WMF of no extent", ErrFormat)
	}
	return p.document(w, h, view), nil
}

// wmfRecord plays one WMF record; the viewport is left the window's, so
// logical units are the picture's.
func (p *player) wmfRecord(fn uint16, r []byte) {
	arg := func(i int) float64 {
		if 2*i+2 > len(r) {
			return 0
		}
		return s16(r[2*i:])
	}
	switch fn {
	case wmfSaveDC:
		p.save()
	case wmfRestoreDC:
		if n := len(p.saved); n > 0 {
			p.dc, p.saved = p.saved[n-1], p.saved[:n-1]
		}
	case wmfSetBkMode:
		p.dc.bkOpaque = arg(0) == 2
	case wmfSetPolyFillMode:
		p.dc.fill = map[bool]string{true: "nonzero", false: "evenodd"}[arg(0) == 2]
	case wmfSetTextAlign:
		p.dc.align = int(arg(0))
	case wmfSetBkColor:
		if len(r) >= 4 {
			p.dc.bk = colorRef(r)
		}
	case wmfSetTextColor:
		if len(r) >= 4 {
			p.dc.text = colorRef(r)
		}
	case wmfSetWindowOrg:
		p.dc.winOrg = point{arg(1), arg(0)}
	case wmfSetWindowExt:
		p.dc.winExt = point{arg(1), arg(0)}
	case wmfMoveTo:
		p.dc.cur = point{arg(1), arg(0)}
	case wmfLineTo:
		to := point{arg(1), arg(0)}
		p.poly([][]point{{p.dc.cur, to}}, false)
		p.dc.cur = to
	case wmfCreatePen:
		if len(r) >= 10 {
			o := &object{kind: objPen, pen: pen{style: int(le16(r)), width: s16(r[2:]), color: colorRef(r[6:])}}
			if o.pen.style&0x0F == 5 {
				o.pen.color = ""
			}
			p.put(-1, o)
		}
	case wmfCreateBrush:
		if len(r) >= 6 {
			o := &object{kind: objBrush, brush: brush{color: colorRef(r[2:])}}
			switch le16(r) {
			case 1:
				o.brush.color = ""
			case 2:
				o.brush = p.hatchBrush(int(arg(3)), o.brush.color)
			}
			p.put(-1, o)
		}
	case wmfDIBCreatePattern:
		if len(r) >= 4 {
			p.put(-1, &object{kind: objBrush, brush: p.bitmapBrush(r[4:])})
		}
	case wmfIntersectClipRect:
		p.clipRect(box{arg(3), arg(2), arg(1), arg(0)}, rgnAnd)
	case wmfExcludeClipRect:
		p.clipRect(box{arg(3), arg(2), arg(1), arg(0)}, rgnDiff)
	case wmfCreateFont:
		if len(r) >= 18 {
			f := font{height: s16(r), escapement: s16(r[4:]), weight: int(le16(r[8:])), italic: r[10] != 0, under: r[11] != 0, strike: r[12] != 0}
			face := r[18:]
			if i := strings.IndexByte(string(face), 0); i >= 0 {
				face = face[:i]
			}
			f.face = string(face)
			p.put(-1, &object{kind: objFont, font: f})
		}
	case wmfCreatePalette, wmfCreatePattern, wmfCreateRegion:
		p.put(-1, &object{kind: objOther})
	case wmfSelectObject:
		p.sel(int(arg(0)))
	case wmfDeleteObject:
		if i := int(arg(0)); i >= 0 && i < len(p.objects) {
			p.objects[i] = nil
		}
	case wmfRectangle:
		p.rect(box{arg(3), arg(2), arg(1), arg(0)}, 0, 0)
	case wmfRoundRect:
		p.rect(box{arg(5), arg(4), arg(3), arg(2)}, arg(1), arg(0))
	case wmfEllipse:
		p.ellipse(box{arg(3), arg(2), arg(1), arg(0)})
	case wmfArc:
		p.arc(box{arg(7), arg(6), arg(5), arg(4)}, point{arg(3), arg(2)}, point{arg(1), arg(0)}, arcOpen)
	case wmfPie:
		p.arc(box{arg(7), arg(6), arg(5), arg(4)}, point{arg(3), arg(2)}, point{arg(1), arg(0)}, arcPie)
	case wmfChord:
		p.arc(box{arg(7), arg(6), arg(5), arg(4)}, point{arg(3), arg(2)}, point{arg(1), arg(0)}, arcChord)
	case wmfPolygon, wmfPolyline:
		n := min(int(arg(0)), (len(r)/2-1)/2)
		var ps []point
		for i := range n {
			ps = append(ps, point{arg(1 + 2*i), arg(2 + 2*i)})
		}
		p.poly([][]point{ps}, fn == wmfPolygon)
	case wmfPolyPolygon:
		words := len(r) / 2
		n := min(int(arg(0)), words-1)
		at := 1 + n
		var subs [][]point
		for k := range max(n, 0) {
			count := min(int(arg(1+k)), (words-at)/2)
			if count < 0 {
				break
			}
			var ps []point
			for i := range count {
				ps = append(ps, point{arg(at + 2*i), arg(at + 1 + 2*i)})
			}
			at += 2 * count
			subs = append(subs, ps)
		}
		p.poly(subs, true)
	case wmfTextOut:
		n := max(int(arg(0)), 0)
		at := 2 + (n+1)/2*2
		if 2+n > len(r) || at+4 > len(r) {
			return
		}
		p.textOut(s16(r[at+2:]), s16(r[at:]), string(fromCP1252(r[2:2+n])))
	case wmfExtTextOut:
		if len(r) < 8 {
			return
		}
		y, x, n, opts := s16(r), s16(r[2:]), int(le16(r[4:])), le16(r[6:])
		at := 8
		if opts&0x0006 != 0 {
			at += 8
		}
		if at+n > len(r) {
			return
		}
		p.textOut(x, y, string(fromCP1252(r[at:at+n])))
	case wmfStretchDIB:
		if len(r) >= 22 {
			p.bitmap(arg(10), arg(9), arg(8), arg(7), r[22:])
		}
	case wmfDIBStretchBlt:
		if len(r) >= 20 {
			p.bitmap(arg(9), arg(8), arg(7), arg(6), r[20:])
		}
	case wmfDIBBitBlt:
		if len(r) >= 16 {
			p.bitmap(arg(7), arg(6), arg(5), arg(4), r[16:])
		}
	}
}

// fromCP1252 is Windows-1252 text as UTF-8.
func fromCP1252(b []byte) []byte {
	high := [32]rune{
		0x20ac, 0x81, 0x201a, 0x0192, 0x201e, 0x2026, 0x2020, 0x2021, 0x02c6, 0x2030, 0x0160, 0x2039, 0x0152, 0x8d, 0x017d, 0x8f,
		0x90, 0x2018, 0x2019, 0x201c, 0x201d, 0x2022, 0x2013, 0x2014, 0x02dc, 0x2122, 0x0161, 0x203a, 0x0153, 0x9d, 0x017e, 0x0178,
	}
	var out strings.Builder
	for _, c := range b {
		switch {
		case c < 0x80:
			out.WriteByte(c)
		case c < 0xa0:
			out.WriteRune(high[c-0x80])
		default:
			out.WriteRune(rune(c))
		}
	}
	return []byte(out.String())
}

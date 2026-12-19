package raster

import (
	"fmt"
	"math"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"recursiveai.org/go/oneimage"
	"recursiveai.org/go/oneimage/svg"
)

type svgItemKey struct {
	key  uint64
	w, h int
}

// rewriteRoot sets width, height and the colour of the root <svg> element and
// leaves everything else alone, so viewBox and preserveAspectRatio fit the
// content into the rectangle.
func rewriteRoot(markup string, w, h float64, c onerender.Color) string {
	i := strings.Index(markup, "<svg")
	if i < 0 {
		return markup
	}
	j := i + 4
	var quote byte
	for j < len(markup) {
		ch := markup[j]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
		} else if ch == '"' || ch == '\'' {
			quote = ch
		} else if ch == '>' {
			break
		}
		j++
	}
	if j >= len(markup) {
		return markup
	}
	tag := markup[i+4 : j]
	selfClose := strings.HasSuffix(tag, "/")
	if selfClose {
		tag = tag[:len(tag)-1]
	}
	// Drop the attributes being replaced.
	var kept strings.Builder
	k := 0
	for k < len(tag) {
		if tag[k] == ' ' || tag[k] == '\t' || tag[k] == '\n' || tag[k] == '\r' {
			kept.WriteByte(tag[k])
			k++
			continue
		}
		s := k
		for k < len(tag) && tag[k] != '=' && tag[k] != ' ' && tag[k] != '\t' && tag[k] != '\n' {
			k++
		}
		name := tag[s:k]
		for k < len(tag) && (tag[k] == ' ' || tag[k] == '\t' || tag[k] == '\n') {
			k++
		}
		if k < len(tag) && tag[k] == '=' {
			k++
			for k < len(tag) && (tag[k] == ' ' || tag[k] == '\t' || tag[k] == '\n') {
				k++
			}
			if k < len(tag) && (tag[k] == '"' || tag[k] == '\'') {
				q := tag[k]
				k++
				for k < len(tag) && tag[k] != q {
					k++
				}
				k++
			} else {
				for k < len(tag) && tag[k] != ' ' && tag[k] != '\t' && tag[k] != '\n' {
					k++
				}
			}
		}
		if name == "width" || name == "height" || name == "color" {
			continue
		}
		kept.WriteString(tag[s:k])
	}
	cc := toNRGBA(c)
	attrs := fmt.Sprintf(` width="%s" height="%s" color="rgba(%d,%d,%d,%s)"`, num(w), num(h), cc.R, cc.G, cc.B, num(float64(cc.A)/255))
	end := ">"
	if selfClose {
		end = "/>"
	}
	return markup[:i+4] + kept.String() + attrs + end + markup[j+1:]
}

func num(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e9 {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%g", v)
}

// drawSVG draws inline SVG markup as an image the size of the item's
// rectangle.
func (r *renderer) drawSVG(i int, it *onerender.Item) {
	d := r.l.SVGOf(i)
	if !(it.Rect.W > 0 && it.Rect.H > 0) {
		return
	}
	sx, sy := r.scales()
	w, h := int(math.Ceil(it.Rect.W*sx)), int(math.Ceil(it.Rect.H*sy))
	if w < 1 || h < 1 || w > 8192 || h > 8192 || w*h > r.maxLive/4 {
		return
	}
	k := svgItemKey{d.Key, w, h}
	t, ok := r.svgItems[k]
	if !ok {
		if r.svgItems == nil {
			r.svgItems = map[svgItemKey]*tex{}
		}
		doc, err := svg.Parse([]byte(rewriteRoot(d.Markup, it.Rect.W, it.Rect.H, d.Color)), r.svgFontOptions(d.Markup)...)
		if err == nil {
			var pm *oneimage.Pixmap
			if pm, err = doc.Render(w, h); err == nil {
				t = pixmapTex(pm)
			}
		}
		if err != nil && r.opt != nil && r.opt.Diagnose != nil {
			r.opt.Diagnose(onerender.Diagnostic{Kind: onerender.DiagUnsupported, Message: "inline SVG not drawn: " + err.Error()})
		}
		r.svgItems[k] = t
	}
	if t == nil {
		return
	}
	r.drawTexture(t, onerender.Rect{W: float64(t.w), H: float64(t.h)}, it.Rect, true, nil)
}

// svgFontOptions gives the SVG renderer the page's font files when the
// markup has text to draw, with the generic families on the faces the rest
// of the page uses for them.
func (r *renderer) svgFontOptions(markup string) []svg.Option {
	if !strings.Contains(markup, "<text") {
		return nil
	}
	fs, ok := r.opt.pixelSource().(SVGFontSource)
	if !ok {
		return nil
	}
	var opts []svg.Option
	for _, data := range fs.SVGFonts() {
		opts = append(opts, svg.WithFont(data))
	}
	return append(opts,
		svg.WithGenericFamily("serif", "Liberation Serif"),
		svg.WithGenericFamily("sans-serif", "Liberation Sans"),
		svg.WithGenericFamily("monospace", "Liberation Mono"),
	)
}

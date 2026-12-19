package onerender

import (
	"strconv"
	"strings"
)

// parseImageSetOption reads one option of an image-set(): an image, then an
// optional resolution and an optional type() in either order (CSS Images 4
// section 2.4). ok is false when the option is invalid, which makes the whole
// image-set invalid (a resolution must be positive). An option whose type is
// not one the library decodes yields no image.
func parseImageSetOption(alt string, cur Color) (BgImage, bool) {
	f := fieldsTop(alt)
	if len(f) == 0 {
		return BgImage{}, true
	}
	var im BgImage
	if len(f[0]) >= 2 && (f[0][0] == '"' || f[0][0] == '\'') {
		if u, _, good := readCSSString(f[0]); good {
			im = BgImage{URL: u}
		}
	} else {
		im = parseImageValue(f[0], cur)
	}
	density := 1.0
	for _, w := range f[1:] {
		lw := asciiLower(w)
		switch {
		case strings.HasPrefix(lw, "type(") && strings.HasSuffix(lw, ")"):
			t := trimSpace(w[5 : len(w)-1])
			if len(t) >= 2 && (t[0] == '"' || t[0] == '\'') {
				if u, _, good := readCSSString(t); good {
					t = u
				}
			}
			if !decodableImageType(asciiLower(trimSpace(t))) {
				return BgImage{}, true
			}
		default:
			v, good := parseResolution(lw)
			if !good {
				return BgImage{}, false
			}
			density = v
		}
	}
	if im.URL != "" && density != 1 {
		im.Density = density
	}
	return im, true
}

// parseResolution reads a positive <resolution> as dppx.
func parseResolution(s string) (float64, bool) {
	var unit float64
	switch {
	case strings.HasSuffix(s, "dppx"):
		s, unit = s[:len(s)-4], 1
	case strings.HasSuffix(s, "dpcm"):
		s, unit = s[:len(s)-4], 2.54/96
	case strings.HasSuffix(s, "dpi"):
		s, unit = s[:len(s)-3], 1.0/96
	case strings.HasSuffix(s, "x"):
		s, unit = s[:len(s)-1], 1
	default:
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || !(v > 0) || v > 1e9 {
		return 0, false
	}
	return v * unit, true
}

// decodableImageType reports whether a MIME type names an image format the
// library can draw.
func decodableImageType(t string) bool {
	switch t {
	case "image/png", "image/apng", "image/jpeg", "image/jpg", "image/gif", "image/webp", "image/svg+xml", "image/bmp", "image/x-icon", "image/vnd.microsoft.icon", "image/avif":
		return true
	}
	return false
}

// pickImageSet chooses the option for a display of dpr device pixels per CSS
// px: the lowest density that is at least dpr, else the highest one (CSS
// Images 4 section 2.4; observed in browsers). Ties keep the first.
func pickImageSet(c []BgImage, dpr float64) BgImage {
	if len(c) == 0 {
		return BgImage{}
	}
	if !(dpr > 0) {
		dpr = 1
	}
	dens := func(b BgImage) float64 {
		if b.Density > 0 {
			return b.Density
		}
		return 1
	}
	best := -1
	for i, b := range c {
		d := dens(b)
		if best < 0 {
			best = i
			continue
		}
		bd := dens(c[best])
		switch {
		case bd >= dpr && d >= dpr:
			if d < bd {
				best = i
			}
		case bd < dpr && d >= dpr:
			best = i
		case bd < dpr && d < dpr:
			if d > bd {
				best = i
			}
		}
	}
	return c[best]
}

// imgSource returns the image an img element draws and its density: the best
// candidate of srcset for the display, else src at 1x (HTML Standard section
// 4.8.4.3, width descriptors and sizes are not used).
func (p *Page) imgSource(id NodeID) (string, float64) {
	t := p.tree
	srcAttr := "src"
	// An element whose content is an image draws that image, an img
	// included: the content value replaces what src names (CSS Generated
	// Content 3 section 2).
	if u, d, ok := p.elementContentImage(id); ok {
		return u, d
	}
	if t.nodes[id].tag != "img" {
		// Embedded content that is an image resource shows the image: an
		// object names it in data, a video that has no frames yet shows its
		// poster (HTML Standard sections 4.8.7, 4.8.8 and 4.8.9).
		switch t.nodes[id].tag {
		case "object":
			srcAttr = "data"
		case "video":
			srcAttr = "poster"
		}
	}
	src, _ := t.Attr(id, srcAttr)
	ss, ok := t.Attr(id, "srcset")
	if t.nodes[id].tag == "img" {
		if ps := p.pictureSrcset(id); ps != "" {
			ss, ok = ps, true
		}
	}
	if !ok || trimSpace(ss) == "" {
		return src, 1
	}
	var cands []BgImage
	for _, c := range parseSrcset(ss) {
		cands = append(cands, BgImage{URL: c.url, Density: c.density})
	}
	if src != "" {
		cands = append(cands, BgImage{URL: src, Density: 1})
	}
	if len(cands) == 0 {
		return src, 1
	}
	b := pickImageSet(cands, p.opts.DevicePixelRatio)
	d := b.Density
	if !(d > 0) {
		d = 1
	}
	return b.URL, d
}

type srcsetCand struct {
	url     string
	density float64
}

// parseSrcset reads the image candidates of a srcset attribute that carry no
// width descriptor (HTML Standard section 4.8.4.3.1): a url, then an optional
// density such as 2x. A malformed candidate is skipped.
func parseSrcset(s string) []srcsetCand {
	var out []srcsetCand
	i := 0
	for i < len(s) && len(out) < 64 {
		for i < len(s) && (isCSSSpace(s[i]) || s[i] == ',') {
			i++
		}
		j := i
		for j < len(s) && !isCSSSpace(s[j]) {
			j++
		}
		u := s[i:j]
		i = j
		if u == "" {
			break
		}
		desc := ""
		if strings.HasSuffix(u, ",") {
			u = strings.TrimRight(u, ",")
		} else {
			k := i
			for k < len(s) && s[k] != ',' {
				k++
			}
			desc = trimSpace(s[i:k])
			i = k
		}
		if u == "" {
			continue
		}
		d := 1.0
		if desc != "" {
			ld := asciiLower(desc)
			if !strings.HasSuffix(ld, "x") {
				continue
			}
			v, err := strconv.ParseFloat(ld[:len(ld)-1], 64)
			if err != nil || !(v > 0) {
				continue
			}
			d = v
		}
		out = append(out, srcsetCand{u, d})
	}
	return out
}

// pictureSrcset returns the srcset of the first source sibling before an img
// inside a picture that applies (HTML Standard section 4.8.3, "update the
// source set"): it must name candidates, carry no media condition other than
// all, and have no type or a type that names an image format.
func (p *Page) pictureSrcset(id NodeID) string {
	t := p.tree
	par := t.Parent(id)
	if par == NoNode || t.nodes[par].tag != "picture" {
		return ""
	}
	for c := t.FirstChild(par); c != NoNode && c != id; c = t.NextSibling(c) {
		if t.nodes[c].tag != "source" {
			continue
		}
		ss, _ := t.Attr(c, "srcset")
		if trimSpace(ss) == "" {
			continue
		}
		if m, ok := t.Attr(c, "media"); ok {
			if m = trimSpace(m); m != "" && asciiLower(m) != "all" {
				continue
			}
		}
		if ty, ok := t.Attr(c, "type"); ok {
			ty = trimSpace(ty)
			if ty != "" && !hasPrefixFold(ty, "image/") {
				continue
			}
		}
		return ss
	}
	return ""
}

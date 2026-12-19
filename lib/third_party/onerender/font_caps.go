package onerender

import (
	"math"
	"recursiveai.org/go/onefont"
	"unicode"
	"unicode/utf8"
)

// FontCaps is the computed font-variant-caps.
type FontCaps uint8

// The font-variant-caps keywords.
const (
	CapsNormal FontCaps = iota
	CapsSmall
	CapsAllSmall
	CapsPetite
	CapsAllPetite
	CapsUnicase
	CapsTitling
)

func parseFontCaps(v string) FontCaps {
	switch asciiLower(trimSpace(v)) {
	case "small-caps":
		return CapsSmall
	case "all-small-caps":
		return CapsAllSmall
	case "petite-caps":
		return CapsPetite
	case "all-petite-caps":
		return CapsAllPetite
	case "unicase":
		return CapsUnicase
	case "titling-caps":
		return CapsTitling
	}
	return CapsNormal
}

// hasGSUBFeature reports whether the face's GSUB table lists a feature, in
// any script or language. The tags are read once per face.
func (ff *FontFace) hasGSUBFeature(tag string) bool {
	if ff.gsubTags == nil {
		ff.gsubTags = map[string]bool{}
		for _, t := range gsubFeatureTags(ff.Face.Table(onefont.TagGSUB)) {
			ff.gsubTags[t] = true
		}
	}
	return ff.gsubTags[tag]
}

// gsubFeatureTags lists the feature tags of a GSUB table (OpenType GSUB
// header and FeatureList); a malformed table lists none.
func gsubFeatureTags(t []byte) []string {
	if len(t) < 10 {
		return nil
	}
	fl := int(t[6])<<8 | int(t[7])
	if fl+2 > len(t) {
		return nil
	}
	n := int(t[fl])<<8 | int(t[fl+1])
	var out []string
	for i := 0; i < n; i++ {
		o := fl + 2 + i*6
		if o+4 > len(t) {
			break
		}
		out = append(out, string(t[o:o+4]))
	}
	return out
}

// syntheticCaps returns how to synthesise the caps variant of a style's text,
// or CapsNormal when the first available font has the OpenType features for
// the variant (they are used instead) or font-synthesis forbids it (CSS
// Fonts 4 section 6.3 and 11.3, font-synthesis-small-caps). Observed in
// browsers: petite capitals are synthesised as small capitals, all-petite as
// all-small, and titling capitals are not synthesised.
func (c *layoutCtx) syntheticCaps(chain *fontChain, st *Style) FontCaps {
	if st.FontNoSynthSmallCaps || chain.primary == nil {
		return CapsNormal
	}
	has := chain.primary.hasGSUBFeature
	switch st.FontCaps {
	case CapsSmall:
		if !has("smcp") {
			return CapsSmall
		}
	case CapsAllSmall:
		if !has("smcp") || !has("c2sc") {
			return CapsAllSmall
		}
	case CapsPetite:
		if !has("pcap") {
			return CapsSmall
		}
	case CapsAllPetite:
		if !has("pcap") || !has("c2pc") {
			return CapsAllSmall
		}
	case CapsUnicase:
		if !has("unic") {
			return CapsUnicase
		}
	}
	return CapsNormal
}

// capsSmall reports whether the character at ps[o] is set as a small capital
// under a synthesised variant: a lowercase letter; for all-small-caps every
// character; for unicase lowercase letters and digits (observed in browsers).
func capsSmall(ps []byte, o int, caps FontCaps) bool {
	r, _ := utf8.DecodeRune(ps[o:])
	switch caps {
	case CapsAllSmall:
		return true
	case CapsUnicase:
		return hasCapitalForm(r) || unicode.IsDigit(r)
	}
	return hasCapitalForm(r)
}

// hasCapitalForm reports whether r is a lowercase letter that has a capital,
// which may be several letters (the sharp s becomes SS).
func hasCapitalForm(r rune) bool {
	if unicode.ToUpper(r) != r {
		return true
	}
	_, ok := specialUpper[r]
	return ok
}

// capsFeatureTags are the OpenType feature tags font-variant-caps turns on;
// they are left out when the variant is synthesised instead.
var capsFeatureTags = [...]string{"smcp", "c2sc", "pcap", "c2pc", "unic"}

// dropCapsFeatures returns feats without the caps features.
func dropCapsFeatures(feats []onefont.Feature) []onefont.Feature {
	var out []onefont.Feature
	for _, f := range feats {
		keep := true
		for _, t := range capsFeatureTags {
			if f.Tag == onefont.MakeTag(t) {
				keep = false
			}
		}
		if keep {
			out = append(out, f)
		}
	}
	return out
}

// smallCapsSize is the size synthetic small capitals are set in: 0.7 of the
// font size (CSS Fonts 4 section 6.3 leaves it to the user agent).
func smallCapsSize(size float64) float64 { return math.Round(float64(size * 0.7)) }

// capsInVariant returns the font-variant-caps keyword a font-variant
// shorthand value names (CSS Fonts 4 section 6.12), or "".
func capsInVariant(v string) string {
	var buf [8]string
	for _, w := range appendSpaces(buf[:0], asciiLower(trimSpace(v))) {
		switch w {
		case "small-caps", "all-small-caps", "petite-caps", "all-petite-caps", "unicase", "titling-caps":
			return w
		}
	}
	return ""
}

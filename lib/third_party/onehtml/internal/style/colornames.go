package style

// namedColors is the named-color table of CSS Color 4 §6.1, as name and RGB
// hex pairs. The parsed form lives in namedColor.
const namedColorData = `aliceblue f0f8ff antiquewhite faebd7 aqua 00ffff aquamarine 7fffd4 azure f0ffff beige f5f5dc bisque ffe4c4
black 000000 blanchedalmond ffebcd blue 0000ff blueviolet 8a2be2 brown a52a2a burlywood deb887 cadetblue 5f9ea0
chartreuse 7fff00 chocolate d2691e coral ff7f50 cornflowerblue 6495ed cornsilk fff8dc crimson dc143c cyan 00ffff
darkblue 00008b darkcyan 008b8b darkgoldenrod b8860b darkgray a9a9a9 darkgreen 006400 darkgrey a9a9a9
darkkhaki bdb76b darkmagenta 8b008b darkolivegreen 556b2f darkorange ff8c00 darkorchid 9932cc darkred 8b0000
darksalmon e9967a darkseagreen 8fbc8f darkslateblue 483d8b darkslategray 2f4f4f darkslategrey 2f4f4f
darkturquoise 00ced1 darkviolet 9400d3 deeppink ff1493 deepskyblue 00bfff dimgray 696969 dimgrey 696969
dodgerblue 1e90ff firebrick b22222 floralwhite fffaf0 forestgreen 228b22 fuchsia ff00ff gainsboro dcdcdc
ghostwhite f8f8ff gold ffd700 goldenrod daa520 gray 808080 green 008000 greenyellow adff2f grey 808080
honeydew f0fff0 hotpink ff69b4 indianred cd5c5c indigo 4b0082 ivory fffff0 khaki f0e68c lavender e6e6fa
lavenderblush fff0f5 lawngreen 7cfc00 lemonchiffon fffacd lightblue add8e6 lightcoral f08080 lightcyan e0ffff
lightgoldenrodyellow fafad2 lightgray d3d3d3 lightgreen 90ee90 lightgrey d3d3d3 lightpink ffb6c1
lightsalmon ffa07a lightseagreen 20b2aa lightskyblue 87cefa lightslategray 778899 lightslategrey 778899
lightsteelblue b0c4de lightyellow ffffe0 lime 00ff00 limegreen 32cd32 linen faf0e6 magenta ff00ff maroon 800000
mediumaquamarine 66cdaa mediumblue 0000cd mediumorchid ba55d3 mediumpurple 9370db mediumseagreen 3cb371
mediumslateblue 7b68ee mediumspringgreen 00fa9a mediumturquoise 48d1cc mediumvioletred c71585
midnightblue 191970 mintcream f5fffa mistyrose ffe4e1 moccasin ffe4b5 navajowhite ffdead navy 000080
oldlace fdf5e6 olive 808000 olivedrab 6b8e23 orange ffa500 orangered ff4500 orchid da70d6 palegoldenrod eee8aa
palegreen 98fb98 paleturquoise afeeee palevioletred db7093 papayawhip ffefd5 peachpuff ffdab9 peru cd853f
pink ffc0cb plum dda0dd powderblue b0e0e6 purple 800080 rebeccapurple 663399 red ff0000 rosybrown bc8f8f
royalblue 4169e1 saddlebrown 8b4513 salmon fa8072 sandybrown f4a460 seagreen 2e8b57 seashell fff5ee
sienna a0522d silver c0c0c0 skyblue 87ceeb slateblue 6a5acd slategray 708090 slategrey 708090 snow fffafa
springgreen 00ff7f steelblue 4682b4 tan d2b48c teal 008080 thistle d8bfd8 tomato ff6347 turquoise 40e0d0
violet ee82ee wheat f5deb3 white ffffff whitesmoke f5f5f5 yellow ffff00 yellowgreen 9acd32`

// systemColorData lists the system colors of CSS Color 4 section 6.2 with the
// values of the light scheme and, after a slash, the dark scheme: six hex
// digits, or eight when the color has an alpha. The values are the ones Chrome
// reports on Linux. A value Chrome does not report differently under the dark
// scheme repeats the light one, except where the dark counterpart is the
// scheme's usual palette.
const systemColorData = `accentcolor 0075ff/0075ff accentcolortext ffffff/ffffff activetext ff0000/ff0000
buttonborder 000000/6b6b6b buttonface efefef/6b6b6b buttontext 000000/ffffff canvas ffffff/121212
canvastext 000000/ffffff field ffffff/3b3b3b fieldtext 000000/ffffff graytext 808080/808080
highlight 0041c6cc/0041c6cc highlighttext ffffff/ffffff linktext 0000ee/9e9eff mark ffff00/ffff00 marktext 000000/000000
selecteditem 1967d2/1967d2 selecteditemtext ffffff/ffffff visitedtext 551a8b/d0adf0`

// deprecatedSystemColors maps each deprecated system color onto the one that
// stands for it (CSS Color 4, section 6.3).
const deprecatedSystemColors = `activeborder buttonborder activecaption canvas appworkspace canvas background canvas
buttonhighlight buttonface buttonshadow buttonface captiontext canvastext inactiveborder buttonborder
inactivecaption canvas inactivecaptiontext graytext infobackground canvas infotext canvastext
menu canvas menutext canvastext scrollbar canvas threeddarkshadow buttonborder threedface buttonface
threedhighlight buttonborder threedlightshadow buttonborder threedshadow buttonborder window canvas
windowframe buttonborder windowtext canvastext`

var (
	namedColors = map[string][3]uint8{}
	systemLight = map[string][4]uint8{}
	systemDark  = map[string][4]uint8{}
)

func hex2rgb(h string) [3]uint8 {
	if len(h) == 3 {
		h = h[:1] + h[:1] + h[1:2] + h[1:2] + h[2:] + h[2:]
	}
	var v [3]uint8
	for i := 0; i < 3; i++ {
		v[i] = hexNib(h[2*i])<<4 | hexNib(h[2*i+1])
	}
	return v
}

// hex2rgba reads six or eight hex digits; the alpha defaults to opaque.
func hex2rgba(h string) [4]uint8 {
	v := hex2rgb(h[:6])
	a := uint8(255)
	if len(h) >= 8 {
		a = hexNib(h[6])<<4 | hexNib(h[7])
	}
	return [4]uint8{v[0], v[1], v[2], a}
}

func hexNib(c byte) uint8 {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	}
	return 0
}

func init() {
	f := splitSpace(replaceNewlines(namedColorData))
	for i := 0; i+1 < len(f); i += 2 {
		namedColors[f[i]] = hex2rgb(f[i+1])
	}
	f = splitSpace(replaceNewlines(systemColorData))
	for i := 0; i+1 < len(f); i += 2 {
		v := f[i+1]
		for j := 0; j < len(v); j++ {
			if v[j] == '/' {
				systemLight[f[i]], systemDark[f[i]] = hex2rgba(v[:j]), hex2rgba(v[j+1:])
			}
		}
	}
	f = splitSpace(replaceNewlines(deprecatedSystemColors))
	for i := 0; i+1 < len(f); i += 2 {
		systemLight[f[i]], systemDark[f[i]] = systemLight[f[i+1]], systemDark[f[i+1]]
	}
}

func replaceNewlines(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c == '\n' {
			b[i] = ' '
		}
	}
	return string(b)
}

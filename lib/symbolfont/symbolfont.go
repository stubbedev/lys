// Package symbolfont knows the characters of the fonts whose glyphs are
// pictures at codes of their own (Symbol, Wingdings, Webdings), so that text
// set in one can be drawn without it.
package symbolfont

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/stubbedev/lys/lib/text"
)

// Font is what a symbol font draws: the Unicode character of each code from
// firstSymbol on, and unicode.ReplacementChar at a code without one.
type Font []rune

const (
	firstSymbol = 0x20
	symbolBase  = 0xF000
)

// Named is the symbol font of the name family, in any case.
func Named(family string) (Font, bool) {
	switch strings.ToLower(family) {
	case "symbol":
		return []rune(symbolPictures), true
	case "webdings":
		return []rune(webdingsPictures), true
	case "wingdings":
		return []rune(wingdingsPictures), true
	case "wingdings 2":
		return []rune(wingdings2Pictures), true
	case "wingdings 3":
		return []rune(wingdings3Pictures), true
	}
	return nil, false
}

// IsName reports whether family is the name of a symbol font.
func IsName(family string) bool {
	_, ok := Named(family)
	return ok
}

// Private is the private use character a text writes the picture of r with: r
// itself, or the one of the letter r stands for by its Windows-1252 code. It
// is false for a character the font has no picture for, and for a space.
func (f Font) Private(r rune) (private rune, ok bool) {
	if r < symbolBase || r > symbolBase+0xFF {
		code, encoded := charmap.Windows1252.EncodeRune(r)
		if !encoded || !unicode.IsGraphic(r) || unicode.IsSpace(r) {
			return 0, false
		}
		r = PrivateOf(code)
	}
	at := int(r) - symbolBase - firstSymbol
	if at < 0 || at >= len(f) || f[at] == unicode.ReplacementChar {
		return 0, false
	}
	return r, true
}

// PrivateOf is the private use character of the font's picture at code.
func PrivateOf(code byte) rune { return symbolBase + rune(code) }

// Unicode is s, set in the font, as Unicode text (see AppendUnicode).
func (f Font) Unicode(s string) string {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		out = f.AppendUnicode(out, r)
	}
	return string(out)
}

// AppendUnicode appends to dst the picture the font draws r with as Unicode
// text, one shown as an emoji by default with the selector of its text form,
// and r itself where the font has none.
func (f Font) AppendUnicode(dst []byte, r rune) []byte {
	private, ok := f.Private(r)
	if !ok {
		return utf8.AppendRune(dst, r)
	}
	picture := f[private-symbolBase-firstSymbol]
	dst = utf8.AppendRune(dst, picture)
	if text.PresentationOf([]rune{picture}) == text.EmojiPresentation {
		dst = utf8.AppendRune(dst, text.TextSelector)
	}
	return dst
}

// The pictures of each font, sixteen to a row. Symbol's are Unicode's own
// mapping of it (Public/MAPPINGS/VENDORS/ADOBE/symbol.txt), the others' the
// characters Unicode has for them since version 7, except that a common arrow,
// bullet or box is the one of the same look most fonts have.
const (
	symbolPictures = "" +
		" !∀#∃%&∋()∗+,−./" +
		"0123456789:;<=>?" +
		"≅ΑΒΧΔΕΦΓΗΙϑΚΛΜΝΟ" +
		"ΠΘΡΣΤΥςΩΞΨΖ[∴]⊥_" +
		"‾αβχδεφγηιϕκλµνο" +
		"πθρστυϖωξψζ{|}∼�" +
		"����������������" +
		"����������������" +
		"€ϒ′≤⁄∞ƒ♣♦♥♠↔←↑→↓" +
		"°±″≥×∝∂•÷≠≡≈…⏐⎯↵" +
		"ℵℑℜ℘⊗⊕∅∩∪⊃⊇⊄⊂⊆∈∉" +
		"∠∇®©™∏√⋅¬∧∨⇔⇐⇑⇒⇓" +
		"◊⟨®©™∑⎛⎜⎝⎡⎢⎣⎧⎨⎩⎪" +
		"�⟩∫⌠⎮⌡⎞⎟⎠⎤⎥⎦⎫⎬⎭�"
	webdingsPictures = "" +
		" 🕷🕸🕲🕶🏆🎖🖇🗨🗩🗰🗱🌶🎗🙾🙼" +
		"🗕🗖🗗◀▶▲▼⏪⏩⏮⏭⏸⏹⏺🗚🗳" +
		"🛠🏗🏘🏙🏚🏜🏭🏛🏠🏖🏝🛣🔍🏔👁👂" +
		"🏞🏕🛤🏟🛳🕬🕫🕨🔈🎔🎕🗬🙽🗭🗪🗫" +
		"⮔✔🚲□🛡📦🛱■🚑🛈🛩🛰🟈🕴●🛥" +
		"🚔🗘✕❓🛲🚇🚍⛳⦸⊖🚭🗮⏐🗯🗲�" +
		"🚹🚺🛉🛊🚼👽🏋⛷🏂🏌🏊🏄🏍🏎🚘🗠" +
		"🛢💰🏷💳👪🗡🗢🗣✯🖄🖅🖃🖆🖹🖺🖻" +
		"🕵🕰🖽🖾📋🗒🗓🕮📚🗞🗟🗃🗂🖼🎭🎜" +
		"🎘🎙🎧💿🎞📷🎟🎬📽📹📾📻🎚🎛📺💻" +
		"🖥🖦🖧🕹🎮🕻🕼📟🖁🖀🖨🖩🖿🖪🗜🔒" +
		"🔓🗝📥📤🕳🌣🌤🌥🌦☁🌨🌧🌩🌪🌬🌫" +
		"🌜🌡🛋🛏🍽🍸🛎🛍Ⓟ♿🛆🖈🎓🗤🗥🗦" +
		"🗧🛪🐿🐦🐟🐕🐈🙬🙮🙭🙯🗺🌍🌏🌎🕊"
	wingdingsPictures = "" +
		" 🖉✂✁👓🕭🕮🕯🕿✆🖂🖃📪📫📬📭" +
		"🗀🗁🗎🗏🗐🗄⏳🖮🖰🖲🖳🖴🖫🖬✇✍" +
		"🖎✌🖏👍👎☜☞☝🖗🖐☺😐☹💣🕱🏳" +
		"🏱✈☼🌢❄🕆✞🕈✠✡☪☯🕉☸♈♉" +
		"♊♋♌♍♎♏♐♑♒♓🙰🙵●🔾■□" +
		"□❑❒⬧⧫◆❖⬥⌧⮹⌘🏵🏶🙶🙷�" +
		"🄋➀➁➂➃➄➅➆➇➈➉🄌➊➋➌➍" +
		"➎➏➐➑➒➓🙢🙠🙡🙣🙞🙜🙝🙟∙•" +
		"⬝○🞆🞈🞊🞋🔿▪◻🟁🟅★🟋🟏🟓🟑" +
		"⯐⌖⯎⯏⯑✪✰🕐🕑🕒🕓🕔🕕🕖🕗🕘" +
		"🕙🕚🕛⮰⮱⮲⮳⮴⮵⮶⮷🙪🙫🙕🙔🙗" +
		"🙖🙐🙑🙒🙓⌫⌦⮘➢⮙⮛⮈⮊⮉⮋←" +
		"→↑↓↖↗↙↘🡸➔🡹🡻🡼🡽🡿🡾⇦" +
		"⇨⇧⇩⬄⇳⬁⬀⬃⬂🢬🢭✗✓☒☑🪟"
	wingdings2Pictures = "" +
		" 🖊🖋🖌🖍✄✀🕾🕽🗅🗆🗇🗈🗉🗊🗋" +
		"🗌🗍📋🗑🗔🖵🖶🖷🖸🖭🖯🖱🖒🖓🖘🖙" +
		"🖚🖛👈👉🖜🖝🖞🖟🖠🖡👆👇🖢🖣🖑✗" +
		"✓☒☑⮽☒⮾⮿🛇⦸🙱🙴🙲🙳‽🙹🙺" +
		"🙻🙦🙤🙥🙧🙚🙘🙙🙛⓪①②③④⑤⑥" +
		"⑦⑧⑨⑩⓿❶❷❸❹❺❻❼❽❾❿�" +
		"☉🌕☽☾⸿✝🕇🕜🕝🕞🕟🕠🕡🕢🕣🕤" +
		"🕥🕦🕧🙨🙩⋅🞄⦁●○🞅🞇🞉⊙⦿🞌" +
		"🞍◾■□🞑🞒🞓🞔▣🞕🞖🞗🞘⬩⬥◇" +
		"🞚◈🞛🞜🞝🞞⬪⬧◊🞠◖◗⯊⯋⯀⯁" +
		"⬟⯂⬣⬢⯃⯄🞡🞢🞣🞤🞥🞦🞧🞨🞩🞪" +
		"🞫🞬🞭🞮🞯🞰🞱🞲🞳🞴🞵🞶🞷🞸🞹🞺" +
		"🞻🞼🞽🞾🞿🟀🟂🟄🟆🟉🟊✶🟌🟎🟐🟒" +
		"✹🟃🟇✯🟍🟔⯌⯍※⁂������"
	wingdings3Pictures = "" +
		" ←→↑↓↖↗↙↘⭰⭲⭱⭳⭶⭸⭻" +
		"⭽⭤⭥⭪⭬⭫⭭⭍⮠⮡⮢⮣⮤⮥⮦⮧" +
		"⮐⮑⮒⮓⮀⮃⭾⭿⮄⮆⮅⮇⮏⮍⮎⮌" +
		"⭮⭯⎋⌤⌃⌥␣⍽⇪⮸🢠🢡🢢🢣🢤🢥" +
		"🢦🢧🢨🢩🢪🢫🡐🡒🡑🡓🡔🡕🡗🡖🡘🡙" +
		"▲▼△▽◀▶◁▷◣◢◤◥◂▸▴�" +
		"▾⯅⯆⯇⯈⮜⮞⮝⮟🠐🠒🠑🠓🠔🠖🠕" +
		"🠗🠘🠚🠙🠛🠜🠞🠝🠟🠀🠂🠁🠃🠄🠆🠅" +
		"🠇🠈🠊🠉🠋🠠🠢🠤🠦🠨🠪🠬🢜🢝🢞🢟" +
		"🠮🠰🠲🠴🠶🠸🠺🠹🠻🢘🢚🢙🢛🠼🠾🠽" +
		"🠿🡀🡂🡁🡃🡄🡆🡅🡇⮨⮩⮪⮫⮬⮭⮮" +
		"⮯🡠🡢🡡🡣🡤🡥🡧🡦🡰🡲🡱🡳🡴🡵🡷" +
		"🡶🢀🢂🢁🢃🢄🢅🢇🢆🢐🢒🢑🢓🢔🢖🢕" +
		"🢗���������������"
)

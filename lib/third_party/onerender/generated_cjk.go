package onerender

import "strings"

// nativeCounterAlgos are the longhand algorithms of CSS Counter Styles 3
// section 7, by the system name the table of predefined styles gives them.
var nativeCounterAlgos = func() map[string]func(int) (string, bool) {
	m := map[string]func(int) (string, bool){"-x-ethiopic": ethiopicNumber}
	for name, spec := range cjkStyles {
		m["-x-cjk-"+name] = func(n int) (string, bool) { return cjkNumber(n, &spec) }
	}
	return m
}()

// cjkStyle describes one longhand style: its characters and the small
// differences between the algorithms of the Chinese, Japanese and Korean
// families (section 7.1.2).
type cjkStyle struct {
	digits   [10]string
	markers  [3]string // tens, hundreds, thousands
	groups   [3]string // ten-thousands, hundred-millions, trillions
	chinese  bool      // zeros are written as one digit zero
	informal bool      // a one before a digit marker is dropped
	korean   bool      // groups are separated by a space
}

var cjkStyles = map[string]cjkStyle{
	"simp-chinese-informal": {digits: [10]string{"零", "一", "二", "三", "四", "五", "六", "七", "八", "九"}, markers: [3]string{"十", "百", "千"}, groups: [3]string{"万", "亿", "万亿"}, chinese: true, informal: true},
	"simp-chinese-formal":   {digits: [10]string{"零", "壹", "贰", "叁", "肆", "伍", "陆", "柒", "捌", "玖"}, markers: [3]string{"拾", "佰", "仟"}, groups: [3]string{"万", "亿", "万亿"}, chinese: true},
	"trad-chinese-informal": {digits: [10]string{"零", "一", "二", "三", "四", "五", "六", "七", "八", "九"}, markers: [3]string{"十", "百", "千"}, groups: [3]string{"萬", "億", "兆"}, chinese: true, informal: true},
	"trad-chinese-formal":   {digits: [10]string{"零", "壹", "貳", "參", "肆", "伍", "陸", "柒", "捌", "玖"}, markers: [3]string{"拾", "佰", "仟"}, groups: [3]string{"萬", "億", "兆"}, chinese: true},
	"japanese-informal":     {digits: [10]string{"〇", "一", "二", "三", "四", "五", "六", "七", "八", "九"}, markers: [3]string{"十", "百", "千"}, groups: [3]string{"万", "億", "兆"}, informal: true},
	"japanese-formal":       {digits: [10]string{"零", "壱", "弐", "参", "四", "伍", "六", "七", "八", "九"}, markers: [3]string{"拾", "百", "阡"}, groups: [3]string{"萬", "億", "兆"}},
	"korean-hangul-formal":  {digits: [10]string{"영", "일", "이", "삼", "사", "오", "육", "칠", "팔", "구"}, markers: [3]string{"십", "백", "천"}, groups: [3]string{"만", "억", "조"}, korean: true},
	"korean-hanja-informal": {digits: [10]string{"零", "一", "二", "三", "四", "五", "六", "七", "八", "九"}, markers: [3]string{"十", "百", "千"}, groups: [3]string{"萬", "億", "兆"}, informal: true, korean: true},
	"korean-hanja-formal":   {digits: [10]string{"零", "壹", "貳", "參", "四", "五", "六", "七", "八", "九"}, markers: [3]string{"拾", "百", "仟"}, groups: [3]string{"萬", "億", "兆"}, korean: true},
}

// cjkNumber writes n, from 0 to 10^16-1, the way the longhand East Asian
// styles do (section 7.1.2): the decimal digits in groups of four, each
// non-zero digit followed by its digit marker and each non-zero group by its
// group marker, then the style's rules for ones and zeros.
func cjkNumber(n int, s *cjkStyle) (string, bool) {
	if n < 0 || n >= 1e16 {
		return "", false
	}
	if n == 0 {
		return s.digits[0], true
	}
	var g [4]int
	top := 0
	for k, v := 0, n; v > 0; k, v = k+1, v/10000 {
		g[k] = v % 10000
		top = k
	}
	var b strings.Builder
	pendingZero := false
	firstPart := true
	japaneseInformal := s.informal && !s.chinese && !s.korean
	for k := top; k >= 0; k-- {
		gv := g[k]
		if gv == 0 {
			pendingZero = pendingZero || s.chinese && b.Len() > 0
			continue
		}
		if s.korean && !firstPart {
			b.WriteByte(' ')
		}
		firstPart = false
		for i, dv := range [4]int{1000, 100, 10, 1} {
			p := 3 - i
			d := gv / dv % 10
			if d == 0 {
				pendingZero = pendingZero || s.chinese && b.Len() > 0
				continue
			}
			if pendingZero {
				b.WriteString(s.digits[0])
				pendingZero = false
			}
			if p == 0 {
				// The ones digit has no marker. In the informal Korean style
				// a ten-thousands group of exactly one is the bare marker.
				if !(s.korean && s.informal && k == 1 && gv == 1) {
					b.WriteString(s.digits[d])
				}
				continue
			}
			drop := false
			switch {
			case s.chinese:
				drop = s.informal && p == 1 && gv >= 10 && gv <= 19
			case s.korean && s.digits[0] == "영" && p == 3 && k == 3 && gv == 1000:
				// Hangul writes a group of exactly one thousand at the
				// 10^12 place without its one (observed in browsers).
				drop = true
			case s.informal && d == 1:
				// A one before a digit marker is dropped; the Japanese style
				// keeps it for the thousands of the leading group.
				drop = !(japaneseInformal && p == 3 && k == top && k > 0)
			}
			if !drop {
				b.WriteString(s.digits[d])
			}
			b.WriteString(s.markers[p-1])
		}
		pendingZero = false
		if k > 0 {
			b.WriteString(s.groups[k-1])
		}
	}
	return b.String(), true
}

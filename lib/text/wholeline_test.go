package text

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// The whole-line reference: word segmentation and visual caret order
// as they were computed before the walks went local, off one
// ClusterStarts table of the line. The local walks must land where
// these do on every line and position.

func clusterIndex(starts []int, at int) int {
	i, found := slices.BinarySearch(starts, at)
	if found {
		return i
	}
	return i - 1
}

func wholeWordStart(rs []rune, at int) int {
	starts := ClusterStarts(rs)
	word := func(k int) bool { return IsWordRune(rs[starts[k]]) }
	k := clusterIndex(starts, min(max(at, 0), len(rs)))
	for k > 0 && !word(k-1) {
		k--
	}
	for k > 0 && word(k-1) {
		k--
	}
	return starts[k]
}

func wholeWordEnd(rs []rune, at int) int {
	starts := ClusterStarts(rs)
	word := func(k int) bool { return IsWordRune(rs[starts[k]]) }
	k := clusterIndex(starts, min(max(at, 0), len(rs)))
	for k < len(starts)-1 && !word(k) {
		k++
	}
	for k < len(starts)-1 && word(k) {
		k++
	}
	return starts[k]
}

func wholeWordRun(rs []rune, at int) (start, end int) {
	if len(rs) == 0 {
		return 0, 0
	}
	starts := ClusterStarts(rs)
	word := func(k int) bool { return IsWordRune(rs[starts[k]]) }
	last := len(starts) - 2
	k := clusterIndex(starts, min(max(at, 0), len(rs)-1))
	class := word(k)
	start = k
	for start > 0 && word(start-1) == class {
		start--
	}
	end = k
	for end < last && word(end+1) == class {
		end++
	}
	return starts[start], starts[end+1]
}

func wholeVisualOrder(rs []rune, runs []Run) []int {
	starts := ClusterStarts(rs)
	order := make([]int, 0, len(starts))
	emitted := make([]bool, len(starts))
	emit := func(k int) {
		if !emitted[k] {
			emitted[k] = true
			order = append(order, starts[k])
		}
	}
	for _, r := range runs {
		if r.End <= r.Start {
			continue
		}
		k0 := clusterIndex(starts, r.Start)
		k1 := clusterIndex(starts, r.End-1)
		if r.RTL {
			for k := k1 + 1; k >= k0; k-- {
				emit(k)
			}
			continue
		}
		for k := k0; k <= k1+1; k++ {
			emit(k)
		}
	}
	for k := range starts {
		emit(k)
	}
	return order
}

func wholeOrderAt(rs []rune, order []int, at int) int {
	starts := ClusterStarts(rs)
	return slices.Index(order, starts[clusterIndex(starts, min(max(at, 0), len(rs)))])
}

func wholeVisualStep(rs []rune, runs []Run, at, delta int) (int, bool) {
	order := wholeVisualOrder(rs, runs)
	i := wholeOrderAt(rs, order, at)
	j := i + sign(delta)
	if j < 0 || j >= len(order) {
		return order[i], false
	}
	return order[j], true
}

func wholeVisualWordStep(rs []rune, runs []Run, at, delta int) int {
	order := wholeVisualOrder(rs, runs)
	i := wholeOrderAt(rs, order, at)
	starts := ClusterStarts(rs)
	word := func(b int) bool { return IsWordRune(rs[starts[clusterIndex(starts, b)]]) }
	isEnd := func(b int) bool { return b > 0 && word(b-1) && (b == len(rs) || !word(b)) }
	isStart := func(b int) bool { return b < len(rs) && word(b) && (b == 0 || !word(b-1)) }
	step := sign(delta)
	for j := i + step; j >= 0 && j < len(order); j += step {
		if b := order[j]; step > 0 && isEnd(b) || step < 0 && isStart(b) {
			return b
		}
	}
	return order[i]
}

// mixedLines mixes scripts, directions, numbers, clusters and
// paragraph separators, the lines the local walks are checked on.
func mixedLines() []string {
	return []string{
		"",
		"a",
		" ",
		"plain ascii words",
		"server.hostname.example",
		"  leading and trailing  ",
		"caf" + accentedE + " blues " + familyEmoji + "!",
		"hi " + flagEmoji + tonedEmoji + "_ok",
		"abc אבג",
		"אבג 123",
		"alpha אבג beta",
		"hello אבג 123 world",
		"שלום, עולם! hello (שלום) 42.5%",
		"مرحبا بالعالم 2024 abc",
		"a\u0301ב\u05b0ג x",
		"\u202babc\u202c def \u2067אבג\u2069 ghi",
		"line one\u2029שורה two\r\nthree",
		"中文" + accentedE + "字 mixed 한국어 text",
		"क\u094dषa क\u094d\u200dष द\u0947व",
		"x" + familyEmoji + "y" + strings.Repeat("\u0301", 40) + " z",
		"中文" + familyEmoji + "字" + flagEmoji + "🇺🇸🇫中\u200d文" + tonedEmoji + "語",
		"שָׁלוֹם עוֹלָם、ก้ำไทยกำ\u06dd١٢\u0600٣क्षत्रिय한국어각각",
		"\r\n中\r文\n\r\r\n字",
		"ab\U000113D1cd \U00016D63\U00016D67 ef\u1CF5\u0915 " + flagEmoji + "\u0915\u094D\u0937 \U0001F600\u0915",
	}
}

func TestLocalWalksMatchTheWholeLine(t *testing.T) {
	dirs := []Direction{DirectionAuto, DirectionLTR, DirectionRTL}
	for _, line := range mixedLines() {
		rs := []rune(line)
		for at := -1; at <= len(rs)+1; at++ {
			if got, want := WordStart(rs, at), wholeWordStart(rs, at); got != want {
				t.Errorf("WordStart(%q, %d) = %d, want %d", line, at, got, want)
			}
			if got, want := WordEnd(rs, at), wholeWordEnd(rs, at); got != want {
				t.Errorf("WordEnd(%q, %d) = %d, want %d", line, at, got, want)
			}
			gs, ge := WordRun(rs, at)
			if ws, we := wholeWordRun(rs, at); gs != ws || ge != we {
				t.Errorf("WordRun(%q, %d) = [%d, %d), want [%d, %d)", line, at, gs, ge, ws, we)
			}
		}
		for _, d := range dirs {
			runs := BidiRuns(line, d)
			for at := -1; at <= len(rs)+1; at++ {
				for _, delta := range []int{-1, 1} {
					got, gotOK := VisualStep(rs, runs, at, delta)
					want, wantOK := wholeVisualStep(rs, runs, at, delta)
					if got != want || gotOK != wantOK {
						t.Errorf("VisualStep(%q, dir %d, %d, %d) = %d, %v, want %d, %v", line, d, at, delta, got, gotOK, want, wantOK)
					}
					if got, want := VisualWordStep(rs, runs, at, delta), wholeVisualWordStep(rs, runs, at, delta); got != want {
						t.Errorf("VisualWordStep(%q, dir %d, %d, %d) = %d, want %d", line, d, at, delta, got, want)
					}
				}
			}
		}
	}
}

// A run edge inside a cluster still steps whole clusters, as the whole
// line's clipped order did, and every boundary is still visited once.
func TestLocalWalkClipsRunsInsideClusters(t *testing.T) {
	rs := []rune("ab" + accentedE + "cd" + familyEmoji + "ef")
	runs := []Run{
		{Start: 6, End: len(rs), Level: 1, RTL: true},
		{Start: 0, End: 3},
		{Start: 3, End: 6, Level: 1, RTL: true},
	}
	for at := -1; at <= len(rs)+1; at++ {
		for _, delta := range []int{-1, 1} {
			got, gotOK := VisualStep(rs, runs, at, delta)
			want, wantOK := wholeVisualStep(rs, runs, at, delta)
			if got != want || gotOK != wantOK {
				t.Errorf("VisualStep(%d, %d) = %d, %v, want %d, %v", at, delta, got, gotOK, want, wantOK)
			}
		}
	}
	got := visualSequence(rs, runs)
	want := wholeVisualOrder(rs, runs)
	if !slices.Equal(got, want) {
		t.Errorf("sequence = %v, want %v", got, want)
	}
}

// Word motion, word selection and visual caret steps segment the
// clusters around the caret, so each costs the same on a 500,000-rune
// line as on a 5,000-rune one, and allocates nothing.
func TestLocalWalksCostIsLocal(t *testing.T) {
	type op struct {
		name string
		do   func(w *visualWalk, at int)
	}
	ops := []op{
		{"WordStart", func(w *visualWalk, at int) { w.wordStart(at) }},
		{"WordEnd", func(w *visualWalk, at int) { w.wordEnd(at) }},
		{"WordRun", func(w *visualWalk, at int) { w.wordRun(at) }},
		{"VisualStep left", func(w *visualWalk, at int) { w.step(at, -1) }},
		{"VisualStep right", func(w *visualWalk, at int) { w.step(at, 1) }},
		{"VisualWordStep left", func(w *visualWalk, at int) { w.wordStep(at, -1) }},
		{"VisualWordStep right", func(w *visualWalk, at int) { w.wordStep(at, 1) }},
	}
	line := func(runes int) ([]rune, []Run) {
		half := strings.Repeat("word ", runes/10)
		rs := []rune(half + "אבג " + flagEmoji + " " + half)
		return rs, BidiRuns(string(rs), DirectionAuto)
	}
	shortRS, shortRuns := line(5000)
	longRS, longRuns := line(500000)
	for _, o := range ops {
		for _, at := range []int{2, 1, 0, -2, -6, -8} {
			scanned := func(rs []rune, runs []Run) int {
				w := visualWalk{clusters{rs: rs}, runs}
				o.do(&w, (len(rs)+1)/2+at)
				return w.scanned
			}
			short, long := scanned(shortRS, shortRuns), scanned(longRS, longRuns)
			if short != long || long == 0 {
				t.Errorf("%s at mid%+d segmented %d runes on a 5,000-rune line and %d on a 500,000-rune one, want the same, non-zero", o.name, at, short, long)
			}
		}
	}
	at := len(longRS) / 2
	for _, c := range []struct {
		name string
		f    func()
	}{
		{"WordStart", func() { WordStart(longRS, at) }},
		{"WordEnd", func() { WordEnd(longRS, at) }},
		{"WordRun", func() { WordRun(longRS, at) }},
		{"VisualStep", func() { VisualStep(longRS, longRuns, at, 1) }},
		{"VisualWordStep", func() { VisualWordStep(longRS, longRuns, at, -1) }},
	} {
		if allocs := testbuild.AllocsPerRun(20, c.f); allocs != 0 {
			t.Errorf("%s on a 500,000-rune line allocates %v, want 0", c.name, allocs)
		}
	}
}

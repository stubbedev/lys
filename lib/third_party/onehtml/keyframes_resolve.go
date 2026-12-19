package onehtml

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// ResolvedKeyframes is what one animation of an element is made of: the
// keyframes of the rule its name refers to, completed as CSS Animations 1,
// section 3, says. See [Styles.ResolveAnimations].
type ResolvedKeyframes struct {
	// Name is the animation name.
	Name string
	// TimingFunction and Composition are the animation's own, from the
	// element's animation-timing-function and animation-composition lists
	// (repeated to the length of the animation-name list).
	TimingFunction, Composition string
	// AnimatedProperties are the physical longhands any keyframe sets, sorted
	// by name. Logical properties are mapped under the element's writing mode
	// and direction.
	AnimatedProperties []string
	// Keyframes are ordered by offset. Blocks with one offset are one keyframe,
	// a later declaration of a property winning. With no animated property there
	// are none.
	Keyframes []ResolvedKeyframe
}

// ResolvedKeyframe is one keyframe of an animation.
type ResolvedKeyframe struct {
	// Offset is from 0 to 1.
	Offset float64
	// TimingFunction is the keyframe's own, else the animation's.
	TimingFunction string
	// Composition is the keyframe's own, or "" when it sets none. An implicit
	// keyframe has "replace".
	Composition string
	// Implicit is true for a 0% or 100% keyframe the rule does not have: the
	// parser made it from the element's computed values.
	Implicit bool
	// Values holds a value for each animated property the keyframe has, sorted
	// by property. The 0% and 100% keyframes have every animated property: what
	// they lack gets the element's computed value.
	Values []KeyframeValue
}

// KeyframeValue is the value of one property in a keyframe.
type KeyframeValue struct {
	Property string
	// Value is the specified text of the value with var() substituted from the
	// element's custom properties, or the element's computed value for the 0%
	// and 100% keyframes that lack the property.
	Value string
	// Invalid is true when the substitution failed or the result is not valid for
	// the property; Value is then "unset".
	Invalid bool
}

// ResolveAnimations resolves the animations of element n: one entry for each
// item of its animation-name list, in order, nil where the name is "none" or
// has no @keyframes rule. An element with the initial animation-name has one
// nil entry. It returns nil when n is not an element of the document.
//
// The animation-timing-function and animation-composition lists are repeated
// to the length of the name list. The library runs no clock: this is the
// information an animation engine would start from, not an interpolation.
func (s *Styles) ResolveAnimations(n Node) []*ResolvedKeyframes {
	if !s.ok() || n.doc != s.doc || n.Kind() != ElementNode {
		return nil
	}
	el := s.snapshotFor(n)
	names, timing, comp := animationLists(el.st)
	out := make([]*ResolvedKeyframes, len(names))
	for i, nm := range names {
		if nm == "" {
			continue
		}
		rule, ok := s.keyframesFor(n, nm)
		if !ok {
			continue
		}
		out[i] = s.resolveRule(el, rule, listItem(timing, i, "ease"), listItem(comp, i, "replace"))
	}
	return out
}

// ResolveKeyframes resolves the animation of element n that has the given
// name, using the timing function and composition of the first item of its
// animation-name list with that name (the first item when the element does not
// use the name). It reports false when no @keyframes rule has the name.
func (s *Styles) ResolveKeyframes(n Node, name string) (*ResolvedKeyframes, bool) {
	if !s.ok() || n.doc != s.doc || n.Kind() != ElementNode {
		return nil, false
	}
	rule, ok := s.keyframesFor(n, name)
	if !ok {
		return nil, false
	}
	el := s.snapshotFor(n)
	names, timing, comp := animationLists(el.st)
	i := slices.Index(names, name)
	if i < 0 {
		i = 0
	}
	return s.resolveRule(el, rule, listItem(timing, i, "ease"), listItem(comp, i, "replace")), true
}

func listItem(list []string, i int, def string) string {
	if len(list) == 0 {
		return def
	}
	return list[i%len(list)]
}

// elementStyle is an element's computed style with what it takes to compute a
// variant of it: its parent's style and its winning declarations.
type elementStyle struct {
	st     *style.Style
	parent *style.Style
	decls  []*style.Declaration
}

func (s *Styles) snapshotFor(n Node) elementStyle {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.get(n.id)
	decls := slices.Clone(s.winners(n.id))
	return elementStyle{st: st, parent: st.Parent(), decls: decls}
}

// animationLists reads the lists of animation-name, animation-timing-function
// and animation-composition from a computed style. A name of "" stands for
// none.
func animationLists(st *style.Style) (names, timing, comp []string) {
	if t, err := css.Tokenize(st.Get("animation-name"), nil); err == nil {
		t.SplitComma(0, len(t.Toks), func(lo, hi int) bool {
			lo, hi = t.TrimWS(lo, hi)
			name := ""
			if lo < hi && t.Next(lo) == hi {
				switch t.Kind(lo) {
				case css.String:
					name = t.Value(lo)
				case css.Ident:
					if v := t.Value(lo); css.ASCIILower(v) != "none" {
						name = v
					}
				}
			}
			names = append(names, name)
			return true
		})
	}
	if len(names) == 0 {
		names = []string{""}
	}
	return names, splitList(st.Get("animation-timing-function")), splitList(st.Get("animation-composition"))
}

func splitList(text string) []string {
	t, err := css.Tokenize(text, nil)
	if err != nil {
		return nil
	}
	var out []string
	t.SplitComma(0, len(t.Toks), func(lo, hi int) bool {
		lo, hi = t.TrimWS(lo, hi)
		out = append(out, t.Text(lo, hi))
		return true
	})
	return out
}

// source says which declaration gave a keyframe a property, and through which
// longhand it set it (a logical one before it was mapped).
type kfSource struct {
	d    *style.Declaration
	leaf style.Prop
}

type kfMerged struct {
	offset       float64
	timing, comp string
	src          map[string]kfSource
	implicit     bool
}

func (s *Styles) resolveRule(el elementStyle, rule *kfRule, timing, comp string) *ResolvedKeyframes {
	wm, dir := el.st.Get("writing-mode"), el.st.Get("direction")
	res := &ResolvedKeyframes{Name: rule.Name, TimingFunction: timing, Composition: comp}

	// Cascade the blocks of one offset into one keyframe (section 3.2): in the
	// order written, a later declaration of a physical property winning.
	var kfs []*kfMerged
	for i := range rule.Blocks {
		b := &rule.Blocks[i]
		var k *kfMerged
		for _, c := range kfs {
			if c.offset == b.Offset {
				k = c
				break
			}
		}
		if k == nil {
			k = &kfMerged{offset: b.Offset, src: map[string]kfSource{}}
			kfs = append(kfs, k)
		}
		if b.TimingFunction != "" {
			k.timing = b.TimingFunction
		}
		if b.Composition != "" {
			k.comp = b.Composition
		}
		for _, d := range b.customs {
			if s.eng.table.Registration(d.Custom) != nil {
				k.src[d.Custom] = kfSource{d: d}
			}
		}
		for _, d := range b.decls {
			for _, leaf := range d.AnimationLeaves() {
				k.src[physicalProperty(leaf.AnimationName(), wm, dir)] = kfSource{d, leaf}
			}
		}
	}
	slices.SortStableFunc(kfs, func(a, b *kfMerged) int {
		switch {
		case a.offset < b.offset:
			return -1
		case a.offset > b.offset:
			return 1
		}
		return 0
	})
	animated := map[string]bool{}
	for _, k := range kfs {
		for p := range k.src {
			animated[p] = true
		}
	}
	for p := range animated {
		res.AnimatedProperties = append(res.AnimatedProperties, p)
	}
	slices.Sort(res.AnimatedProperties)
	if len(res.AnimatedProperties) > 0 {
		// The keyframes at 0% and 100% always exist (section 3.2).
		if len(kfs) == 0 || kfs[0].offset != 0 {
			kfs = slices.Insert(kfs, 0, &kfMerged{offset: 0, src: map[string]kfSource{}, implicit: true})
		}
		if kfs[len(kfs)-1].offset != 1 {
			kfs = append(kfs, &kfMerged{offset: 1, src: map[string]kfSource{}, implicit: true})
		}
	}
	// A declaration's value is computed once, on a style that has it on top of
	// the element's own.
	computed := map[*style.Declaration]*style.Style{}
	styleOf := func(d *style.Declaration) *style.Style {
		if st, ok := computed[d]; ok {
			return st
		}
		decls := append(slices.Clone(el.decls), d)
		st := s.eng.table.ComputeFresh(el.parent, decls)
		computed[d] = st
		return st
	}
	for _, k := range kfs {
		rk := ResolvedKeyframe{Offset: k.offset, TimingFunction: k.timing, Composition: k.comp, Implicit: k.implicit}
		if rk.TimingFunction == "" {
			rk.TimingFunction = timing
		}
		if k.implicit {
			rk.Composition = "replace"
		}
		for _, p := range res.AnimatedProperties {
			if src, ok := k.src[p]; ok {
				st := styleOf(src.d)
				if src.d.Custom != "" {
					// A registered custom property reports its computed value.
					if st.CustomInvalid(p) {
						rk.Values = append(rk.Values, KeyframeValue{Property: p, Value: "unset", Invalid: true})
					} else {
						rk.Values = append(rk.Values, KeyframeValue{Property: p, Value: st.Custom(p)})
					}
					continue
				}
				text, invalid, ok := st.SpecifiedValue(src.leaf)
				switch {
				case invalid:
					rk.Values = append(rk.Values, KeyframeValue{Property: p, Value: "unset", Invalid: true})
				case !ok: // a CSS-wide keyword: report what it computes to
					rk.Values = append(rk.Values, KeyframeValue{Property: p, Value: st.GetProp(src.leaf)})
				default:
					rk.Values = append(rk.Values, KeyframeValue{Property: p, Value: text})
				}
				continue
			}
			if k.offset == 0 || k.offset == 1 {
				rk.Values = append(rk.Values, KeyframeValue{Property: p, Value: el.st.Get(p)})
			}
		}
		res.Keyframes = append(res.Keyframes, rk)
	}
	return res
}

// physicalProperty maps a logical longhand to the physical one it stands for
// under a writing mode and direction (CSS Logical Properties 1, section 4);
// other properties map to themselves.
func physicalProperty(name, wm, dir string) string {
	if strings.HasPrefix(name, "--") {
		return name
	}
	if !strings.Contains(name, "inline") && !strings.Contains(name, "block") &&
		!(strings.HasPrefix(name, "border-start-") || strings.HasPrefix(name, "border-end-")) {
		return name
	}
	var bs, be, is, ie string
	switch wm {
	case "vertical-rl", "sideways-rl":
		bs, be, is, ie = "right", "left", "top", "bottom"
	case "vertical-lr":
		bs, be, is, ie = "left", "right", "top", "bottom"
	case "sideways-lr":
		bs, be, is, ie = "left", "right", "bottom", "top"
	default:
		bs, be, is, ie = "top", "bottom", "left", "right"
	}
	if dir == "rtl" {
		is, ie = ie, is
	}
	side := map[string]string{"block-start": bs, "block-end": be, "inline-start": is, "inline-end": ie}
	horizontalInline := is == "left" || is == "right"
	for _, fam := range [...]string{"margin-", "padding-", "scroll-margin-", "scroll-padding-", "inset-"} {
		if rest, ok := strings.CutPrefix(name, fam); ok {
			if p, ok := side[rest]; ok {
				if fam == "inset-" {
					return p
				}
				return fam + p
			}
		}
	}
	if rest, ok := strings.CutPrefix(name, "border-"); ok {
		for _, suffix := range [...]string{"-width", "-style", "-color"} {
			if sd, ok := strings.CutSuffix(rest, suffix); ok {
				if p, ok := side[sd]; ok {
					return "border-" + p + suffix
				}
			}
		}
		// border-start-end-radius: the block side, then the inline side.
		if mid, ok := strings.CutSuffix(rest, "-radius"); ok {
			bk, in, ok := strings.Cut(mid, "-")
			if ok && (bk == "start" || bk == "end") && (in == "start" || in == "end") {
				return "border-" + side["block-"+bk] + "-" + side["inline-"+in] + "-radius"
			}
		}
	}
	axis := func(inline bool) (size, xy string) {
		if inline == horizontalInline {
			return "width", "x"
		}
		return "height", "y"
	}
	for _, pre := range [...]string{"", "min-", "max-"} {
		for _, a := range [...]struct {
			n      string
			inline bool
		}{{"inline-size", true}, {"block-size", false}} {
			if name == pre+a.n {
				size, _ := axis(a.inline)
				return pre + size
			}
		}
	}
	for _, fam := range [...]string{"overflow-", "overscroll-behavior-"} {
		for _, a := range [...]struct {
			n      string
			inline bool
		}{{"inline", true}, {"block", false}} {
			if name == fam+a.n {
				_, xy := axis(a.inline)
				return fam + xy
			}
		}
	}
	for _, a := range [...]struct {
		n      string
		inline bool
	}{{"contain-intrinsic-inline-size", true}, {"contain-intrinsic-block-size", false}} {
		if name == a.n {
			size, _ := axis(a.inline)
			return "contain-intrinsic-" + size
		}
	}
	return name
}

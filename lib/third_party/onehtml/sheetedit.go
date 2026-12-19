package onehtml

import (
	"errors"
	"sort"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// splice replaces the text [start,end) of a decoded text with text. Offsets
// are in the decoded text of the owner (a document or a linked sheet). An
// insertion has start == end.
type splice struct {
	start, end int
	text       string
	prio       int // order among splices at the same offset, before list order
	edit       int // index of the edit that produced it
	seq        int
}

// Prios of splices that land at one offset, from the format's rules: appended
// declarations, insertions after a rule, insertions before a rule, then
// insertions at the end of a block.
const (
	prioDecl = iota
	prioAfterRule
	prioBeforeRule
	prioEndOfBlock
)

// Stylesheet edit constructors. They return an [Edit], so that edits of a
// document and of its stylesheets go through [Rewrite] together.

// SetDeclaration replaces the value of the rule's last declaration of the
// property, or appends a declaration; !important is kept only when important
// is true. Property names compare ASCII case-insensitively except custom
// properties.
func SetDeclaration(r Rule, property, value string, important bool) Edit {
	return Edit{op: opSetDeclaration, rule: r, prop: property, text: value, important: important}
}

// RemoveDeclaration removes every declaration of the property from the rule;
// it changes nothing when there is none.
func RemoveDeclaration(r Rule, property string) Edit {
	return Edit{op: opRemoveDeclaration, rule: r, prop: property}
}

// InsertRuleBefore inserts the rule css (exactly one rule) before r.
func InsertRuleBefore(r Rule, css string) Edit {
	return Edit{op: opInsertRuleBefore, rule: r, text: css}
}

// InsertRuleAfter inserts the rule css (exactly one rule) after r.
func InsertRuleAfter(r Rule, css string) Edit { return Edit{op: opInsertRuleAfter, rule: r, text: css} }

// InsertRuleAtEndOf inserts the rule css as the last item of r's block.
func InsertRuleAtEndOf(r Rule, css string) Edit {
	return Edit{op: opInsertRuleEndOf, rule: r, text: css}
}

// AppendRule inserts the rule css at the end of the stylesheet.
func AppendRule(s *Stylesheet, css string) Edit { return Edit{op: opAppendRule, sheet: s, text: css} }

// RemoveRule removes r and the white space that separated it from its
// neighbour.
func RemoveRule(r Rule) Edit { return Edit{op: opRemoveRule, rule: r} }

// ReplaceRule replaces r with the rule css (exactly one rule).
func ReplaceRule(r Rule, css string) Edit { return Edit{op: opReplaceRule, rule: r, text: css} }

// editFail is why an edit cannot be planned.
type editFail struct {
	outcome EditOutcome
	reason  string
}

func (e *editFail) Error() string { return e.reason }

func invalidf(reason string) *editFail { return &editFail{EditInvalid, reason} }

// --- local format ---

func (s *Stylesheet) newline() string {
	crlf, lf := 0, 0
	t := s.text
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case '\r':
			if i+1 < len(t) && t[i+1] == '\n' {
				crlf++
				i++
			}
		case '\n':
			lf++
		}
	}
	if crlf > lf {
		return "\r\n"
	}
	return "\n"
}

func isCSSSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// lineIndent returns the leading spaces and tabs of the line containing pos.
func (s *Stylesheet) lineIndent(pos int) string {
	t := s.text
	if pos > len(t) {
		pos = len(t)
	}
	i := pos
	for i > 0 && t[i-1] != '\n' && t[i-1] != '\r' {
		i--
	}
	j := i
	for j < len(t) && (t[j] == ' ' || t[j] == '\t') {
		j++
	}
	return t[i:j]
}

// indentUnit infers one level of indentation from the first indented line.
func (s *Stylesheet) indentUnit() string {
	t := s.text
	for i := 0; i < len(t); i++ {
		if t[i] == '\n' || i == 0 {
			j := i
			if t[i] == '\n' {
				j++
			}
			k := j
			for k < len(t) && (t[k] == ' ' || t[k] == '\t') {
				k++
			}
			if k > j && k < len(t) && t[k] != '\n' && t[k] != '\r' {
				return t[j:k]
			}
		}
	}
	return "  "
}

func (s *Stylesheet) wsAfter(pos int) int {
	for pos < len(s.text) && isCSSSpace(s.text[pos]) {
		pos++
	}
	return pos
}

func (s *Stylesheet) wsBefore(pos int) int {
	for pos > 0 && isCSSSpace(s.text[pos-1]) {
		pos--
	}
	return pos
}

// children returns the child nodes of the rule's block (or of the root), in order.
func (s *Stylesheet) siblings(container int) []int {
	var out []int
	for c := range s.sheet.Children(container) {
		out = append(out, c)
	}
	return out
}

func (s *Stylesheet) containerOf(ri int) int {
	r := &s.rules[ri]
	if r.parent < 0 {
		return css.Root
	}
	return int(s.rules[r.parent].node)
}

func (s *Stylesheet) nodeStart(n int) int { return int(s.sheet.Nodes[n].Start) }
func (s *Stylesheet) nodeEnd(n int) int   { return int(s.sheet.Nodes[n].End) }

func (s *Stylesheet) isRuleNode(n int) bool {
	k := s.sheet.Nodes[n].Kind
	return k == css.NodeQualifiedRule || k == css.NodeAtRule
}

// gap returns the text between nodes a and b when it is only white space.
func (s *Stylesheet) gap(a, b int) (string, bool) {
	g := s.text[s.nodeEnd(a):s.nodeStart(b)]
	for i := 0; i < len(g); i++ {
		if !isCSSSpace(g[i]) {
			return "", false
		}
	}
	return g, true
}

// anyGap finds the white space between two adjacent rules in a container.
func (s *Stylesheet) anyGap(container int) (string, bool) {
	var prev = -1
	for c := range s.sheet.Children(container) {
		if !s.isRuleNode(c) {
			continue
		}
		if prev >= 0 {
			if g, ok := s.gap(prev, c); ok && g != "" {
				return g, true
			}
		}
		prev = c
	}
	return "", false
}

// ruleSep chooses the white space that goes between the new rule and its
// neighbour: the gap of the pair around the reference rule, then any pair in
// the container, then any pair at the top level, else a line break and the
// indentation of the reference rule's line.
func (s *Stylesheet) ruleSep(container, ref int, after bool) string {
	sibs := s.siblings(container)
	k := -1
	for i, c := range sibs {
		if c == ref {
			k = i
		}
	}
	try := func(a, b int) (string, bool) {
		if a < 0 || b >= len(sibs) || !s.isRuleNode(sibs[a]) || !s.isRuleNode(sibs[b]) {
			return "", false
		}
		return s.gap(sibs[a], sibs[b])
	}
	first, second := [2]int{k, k + 1}, [2]int{k - 1, k}
	if !after {
		first, second = second, first
	}
	if g, ok := try(first[0], first[1]); ok && g != "" {
		return g
	}
	if g, ok := try(second[0], second[1]); ok && g != "" {
		return g
	}
	if g, ok := s.anyGap(container); ok {
		return g
	}
	if g, ok := s.anyGap(css.Root); ok && container == css.Root {
		return g
	}
	return s.newline() + s.lineIndent(s.nodeStart(ref))
}

// fmtRule trims the css, adds the semicolon a block-less at-rule needs, and
// re-indents later lines with the indentation of the neighbour.
func (s *Stylesheet) fmtRule(text, indent string) (string, *editFail) {
	text = strings.TrimFunc(text, func(r rune) bool { return r < 0x80 && isCSSSpace(byte(r)) })
	sh, st, err := css.ParseRule(text, nil)
	if err != nil || st != css.StatusOK {
		return "", invalidf("the css is not exactly one rule")
	}
	n := &sh.Nodes[sh.Nodes[css.Root].FirstChild]
	if n.Kind != css.NodeQualifiedRule && n.Kind != css.NodeAtRule {
		return "", invalidf("the css is not a rule")
	}
	if n.Kind == css.NodeAtRule && n.Block == css.None && !strings.HasSuffix(text, ";") {
		text += ";"
	}
	nl := s.newline()
	lines := splitLines(text)
	for i := 1; i < len(lines); i++ {
		if lines[i] != "" {
			lines[i] = indent + lines[i]
		}
	}
	return strings.Join(lines, nl), nil
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' || s[i] == '\r' {
			out = append(out, s[start:i])
			if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// --- planning ---

func validPropertyName(p string) bool {
	if p == "" {
		return false
	}
	for i := 0; i < len(p); i++ {
		c := p[i]
		if isCSSSpace(c) || c == ':' || c == ';' || c == '{' || c == '}' || c == '!' || c == '/' || c == '"' || c == '\'' || c == '(' || c == ')' {
			return false
		}
	}
	return true
}

func sameProperty(declName string, custom bool, prop string) bool {
	if custom || strings.HasPrefix(prop, "--") {
		return declName == prop
	}
	return css.EqualFold(declName, prop)
}

// declStyle returns the text between a declaration's name and value (the
// colon and its white space) and between the value and "!important", from
// ref, or from any declaration of the sheet, else the defaults ": " and " ".
func (s *Stylesheet) declStyle(ref int) (colon, bang string) {
	colon, bang = ": ", " "
	haveColon, haveBang := false, false
	look := func(d int) {
		n := &s.sheet.Nodes[d]
		if !haveColon && n.Colon != css.None {
			vs := s.valueStart(d)
			ne := int(s.sheet.Toks[n.Name].End)
			if g := s.text[ne:vs]; strings.Contains(g, ":") && !strings.Contains(g, "/*") {
				colon, haveColon = g, true
			}
		}
		if !haveBang && n.Bang != css.None {
			ve := s.valueEnd(d)
			bs := int(s.sheet.Toks[n.Bang].Start)
			if g := s.text[ve:bs]; strings.TrimLeft(g, " \t\r\n\f") == "" {
				bang, haveBang = g, true
			}
		}
	}
	if ref >= 0 {
		look(ref)
	}
	if !haveColon || !haveBang {
		for i := range s.sheet.Nodes {
			if s.sheet.Nodes[i].Kind == css.NodeDeclaration {
				look(i)
				if haveColon && haveBang {
					break
				}
			}
		}
	}
	return
}

// valueStart and valueEnd give the text range of a declaration's value; an
// empty value sits right after the colon.
func (s *Stylesheet) valueStart(d int) int {
	n := &s.sheet.Nodes[d]
	if n.Hi > n.Lo {
		return s.sheet.SpanOf(int(n.Lo), int(n.Hi)).Start
	}
	return int(s.sheet.Toks[n.Colon].End)
}

func (s *Stylesheet) valueEnd(d int) int {
	n := &s.sheet.Nodes[d]
	if n.Hi > n.Lo {
		return s.sheet.SpanOf(int(n.Lo), int(n.Hi)).End
	}
	return int(s.sheet.Toks[n.Colon].End)
}

// importantEnd returns the end of "important" after the "!" of a declaration.
func (s *Stylesheet) importantEnd(d int) int {
	n := &s.sheet.Nodes[d]
	i := int(n.Bang) + 1
	for i < len(s.sheet.Toks) && s.sheet.Toks[i].Kind == css.Whitespace {
		i++
	}
	if i < len(s.sheet.Toks) {
		return int(s.sheet.Toks[i].End)
	}
	return len(s.text)
}

func (s *Stylesheet) declText(prop, value string, important bool, colon, bang string) string {
	t := prop + colon + value
	if important {
		t += bang + "!important"
	}
	return t
}

func (s *Stylesheet) planSetDeclaration(e *Edit) ([]splice, *editFail) {
	ri := e.rule.i
	r := &s.rules[ri]
	if !validPropertyName(e.prop) {
		return nil, invalidf("invalid property name")
	}
	if strings.TrimSpace(e.text) != e.text || strings.ContainsAny(e.text, ";{}") {
		return nil, invalidf("the value cannot be written as one declaration")
	}
	last := -1
	for _, d := range r.decls {
		if sameProperty(s.sheet.NodeName(int(d)), s.sheet.Nodes[d].Flags&css.NodeCustom != 0, e.prop) {
			last = int(d)
		}
	}
	var out []splice
	if last >= 0 {
		n := &s.sheet.Nodes[last]
		vs, ve := s.valueStart(last), s.valueEnd(last)
		if s.text[vs:ve] != e.text {
			out = append(out, splice{start: vs, end: ve, text: e.text})
		}
		has := n.Bang != css.None
		important := e.important || e.keepImportant && has
		switch {
		case important && !has:
			_, bang := s.declStyle(last)
			out = append(out, splice{start: ve, end: ve, text: bang + "!important"})
		case !important && has:
			out = append(out, splice{start: ve, end: s.importantEnd(last)})
		}
		return out, nil
	}
	colon, bang := s.declStyle(-1)
	if len(r.decls) > 0 {
		colon, bang = s.declStyle(int(r.decls[len(r.decls)-1]))
	}
	text := s.declText(e.prop, e.text, e.important, colon, bang)
	lo, hi, ok := s.interior(ri)
	if !ok {
		return nil, invalidf("the rule has no block")
	}
	if len(r.decls) == 0 {
		inner := s.text[lo:hi]
		if strings.ContainsAny(inner, "\r\n") && strings.TrimLeft(inner, " \t\r\n\f") == "" {
			text = s.newline() + s.lineIndent(s.nodeStart(int(r.node))) + s.indentUnit() + text
		}
		return []splice{{start: lo, end: lo, text: text + ";", prio: prioDecl}}, nil
	}
	ld := int(r.decls[len(r.decls)-1])
	var sep string
	if len(r.decls) >= 2 {
		pd := int(r.decls[len(r.decls)-2])
		sep = s.text[s.nodeEnd(pd):s.nodeStart(ld)]
	} else {
		sep = s.text[lo:s.nodeStart(ld)]
	}
	if strings.TrimLeft(sep, " \t\r\n\f") != "" {
		sep = "" // comments between declarations: no separator to copy
	}
	if semi := s.sheet.Nodes[ld].Semi; semi != css.None {
		pos := int(s.sheet.Toks[semi].End)
		return []splice{{start: pos, end: pos, text: sep + text + ";", prio: prioDecl}}, nil
	}
	pos := s.nodeEnd(ld)
	return []splice{{start: pos, end: pos, text: ";" + sep + text, prio: prioDecl}}, nil
}

// interior returns the text range holding a rule's declarations: inside its
// block, or the whole text of a style attribute.
func (s *Stylesheet) interior(ri int) (lo, hi int, ok bool) {
	if s.attr {
		return 0, len(s.text), true
	}
	blk := int(s.sheet.Nodes[s.rules[ri].node].Block)
	if blk == css.None {
		return 0, 0, false
	}
	return int(s.sheet.Toks[blk].End), s.blockEnd(int(s.rules[ri].node)), true
}

// blockEnd returns the offset of the closing brace of a rule's block, or the end of the text.
func (s *Stylesheet) blockEnd(n int) int {
	b := int(s.sheet.Nodes[n].Block)
	if b == css.None {
		return s.nodeEnd(n)
	}
	if s.sheet.Closed(b) {
		return int(s.sheet.Toks[int(s.sheet.Toks[b].B)-1].Start)
	}
	return len(s.text)
}

// removeNode returns the splice that removes a node together with the white
// space that separated it from its neighbour: after it, or before it for the
// last item of its container.
func (s *Stylesheet) removeNode(container, n int) splice {
	sibs := s.siblings(container)
	last := len(sibs) > 0 && sibs[len(sibs)-1] == n
	start, end := s.nodeStart(n), s.nodeEnd(n)
	if last {
		start = s.wsBefore(start)
	} else {
		end = s.wsAfter(end)
	}
	return splice{start: start, end: end}
}

func (s *Stylesheet) planRemoveDeclaration(e *Edit) ([]splice, *editFail) {
	r := &s.rules[e.rule.i]
	var out []splice
	for _, d := range r.decls {
		if sameProperty(s.sheet.NodeName(int(d)), s.sheet.Nodes[d].Flags&css.NodeCustom != 0, e.prop) {
			out = append(out, s.removeNode(int(r.node), int(d)))
		}
	}
	return out, nil
}

func (s *Stylesheet) planInsertRule(e *Edit) ([]splice, *editFail) {
	var container, ref int
	prio := prioAfterRule
	var pos int
	var indent string
	var text string
	switch e.op {
	case opAppendRule:
		container = css.Root
		sibs := s.siblings(css.Root)
		ref = -1
		for i := len(sibs) - 1; i >= 0; i-- {
			if s.isRuleNode(sibs[i]) {
				ref = sibs[i]
				break
			}
		}
		if ref < 0 {
			t, f := s.fmtRule(e.text, "")
			if f != nil {
				return nil, f
			}
			if s.text != "" {
				t = t + s.newline()
			}
			pos = len(s.text)
			if s.text != "" && !strings.HasSuffix(s.text, "\n") && !strings.HasSuffix(s.text, "\r") {
				t = s.newline() + t
			}
			return []splice{{start: pos, end: pos, text: t, prio: prioEndOfBlock}}, nil
		}
		indent = s.lineIndent(s.nodeStart(ref))
		t, f := s.fmtRule(e.text, indent)
		if f != nil {
			return nil, f
		}
		text = s.ruleSep(container, ref, true) + t
		pos = s.nodeEnd(ref)
		prio = prioEndOfBlock
	case opInsertRuleAfter, opInsertRuleBefore:
		container = s.containerOf(e.rule.i)
		ref = int(s.rules[e.rule.i].node)
		indent = s.lineIndent(s.nodeStart(ref))
		t, f := s.fmtRule(e.text, indent)
		if f != nil {
			return nil, f
		}
		if e.op == opInsertRuleAfter {
			text, pos = s.ruleSep(container, ref, true)+t, s.nodeEnd(ref)
		} else {
			text, pos, prio = t+s.ruleSep(container, ref, false), s.nodeStart(ref), prioBeforeRule
		}
	case opInsertRuleEndOf:
		rn := int(s.rules[e.rule.i].node)
		blk := int(s.sheet.Nodes[rn].Block)
		if blk == css.None {
			return nil, invalidf("the rule has no block")
		}
		prio = prioEndOfBlock
		ref = -1
		for _, c := range s.siblings(rn) {
			if s.isRuleNode(c) {
				ref = c
			}
		}
		if ref >= 0 {
			indent = s.lineIndent(s.nodeStart(ref))
			t, f := s.fmtRule(e.text, indent)
			if f != nil {
				return nil, f
			}
			text, pos = s.ruleSep(rn, ref, true)+t, s.nodeEnd(ref)
			break
		}
		// An empty block: put the rule on its own line inside it.
		outer := s.lineIndent(s.nodeStart(rn))
		indent = outer + s.indentUnit()
		t, f := s.fmtRule(e.text, indent)
		if f != nil {
			return nil, f
		}
		nl := s.newline()
		a, b := int(s.sheet.Toks[blk].End), s.blockEnd(rn)
		if body := strings.TrimLeft(s.text[a:b], " \t\r\n\f"); body != "" {
			// Content that is not a rule or white space: insert after it. A
			// declaration with no closing semicolon needs one, or the rule that
			// follows would be read as part of its value (CSS Syntax, parse a
			// block's contents).
			at := a + len(strings.TrimRight(s.text[a:b], " \t\r\n\f"))
			sep := ""
			if last := strings.TrimRight(body, " \t\r\n\f"); !strings.HasSuffix(last, ";") && !strings.HasSuffix(last, "}") {
				sep = ";"
			}
			return []splice{{start: at, end: at, text: sep + nl + indent + t, prio: prio}}, nil
		}
		return []splice{{start: a, end: b, text: nl + indent + t + nl + outer, prio: prio}}, nil
	}
	return []splice{{start: pos, end: pos, text: text, prio: prio}}, nil
}

func (s *Stylesheet) planRuleEdit(e *Edit) ([]splice, *editFail) {
	switch e.op {
	case opRemoveRule:
		rn := int(s.rules[e.rule.i].node)
		return []splice{s.removeNode(s.containerOf(e.rule.i), rn)}, nil
	case opReplaceRule:
		rn := int(s.rules[e.rule.i].node)
		t, f := s.fmtRule(e.text, s.lineIndent(s.nodeStart(rn)))
		if f != nil {
			return nil, f
		}
		return []splice{{start: s.nodeStart(rn), end: s.nodeEnd(rn), text: t}}, nil
	}
	return nil, invalidf("not a rule edit")
}

// planSheetEdit turns one stylesheet edit into splices of the sheet's text.
func (s *Stylesheet) planSheetEdit(e *Edit) ([]splice, *editFail) {
	var sp []splice
	var f *editFail
	switch e.op {
	case opSetDeclaration:
		sp, f = s.planSetDeclaration(e)
	case opRemoveDeclaration:
		sp, f = s.planRemoveDeclaration(e)
	case opInsertRuleAfter, opInsertRuleBefore, opInsertRuleEndOf, opAppendRule:
		sp, f = s.planInsertRule(e)
	case opRemoveRule, opReplaceRule:
		sp, f = s.planRuleEdit(e)
	default:
		return nil, invalidf("not a stylesheet edit")
	}
	if f != nil {
		return nil, f
	}
	for i := range sp {
		sp[i].start += s.base
		sp[i].end += s.base
	}
	return sp, nil
}

// --- verification ---

// ruleSig describes a rule for comparing a sheet with what the edits should
// have made of it: kind, selector, enclosing rules and declarations.
func (s *Stylesheet) ruleSigs() []string {
	out := make([]string, len(s.rules))
	for i := range s.rules {
		out[i] = s.ruleSig(i)
	}
	return out
}

func (s *Stylesheet) ruleSig(i int) string {
	r := &s.rules[i]
	var b strings.Builder
	b.WriteString(strings.Join(r.atRules, "\x02"))
	b.WriteString("\x01")
	b.WriteString(r.selText)
	b.WriteString("\x01")
	for _, d := range r.decls {
		b.WriteString(declSig(s.declaration(d)))
	}
	return b.String()
}

func declSig(d Declaration) string {
	n := d.Name
	if !strings.HasPrefix(n, "--") {
		n = css.ASCIILower(n)
	}
	t := n + ":" + collapseCSSSpace(d.Value)
	if d.Important {
		t += "!important"
	}
	return t + ";"
}

// descendants returns how many rules follow rule i in pre-order and are inside it.
func (s *Stylesheet) subtreeLen(i int) int {
	n := 1
	for j := i + 1; j < len(s.rules); j++ {
		p := s.rules[j].parent
		inside := false
		for p >= 0 {
			if int(p) == i {
				inside = true
				break
			}
			p = s.rules[p].parent
		}
		if !inside {
			break
		}
		n++
	}
	return n
}

// expectedSigs applies the edits to the signature list of the original sheet.
// It never looks at the edited text.
func (s *Stylesheet) expectedSigs(edits []*Edit) ([]string, bool) {
	type ent struct {
		sig  string
		orig int // original rule index, or -1
	}
	cur := make([]ent, len(s.rules))
	for i := range cur {
		cur[i] = ent{s.ruleSig(i), i}
	}
	// ops that change a rule's declarations act on the rule's entry
	decls := map[int][]Declaration{}
	getDecls := func(i int) []Declaration {
		if d, ok := decls[i]; ok {
			return d
		}
		var out []Declaration
		for _, d := range s.rules[i].decls {
			out = append(out, s.declaration(d))
		}
		return out
	}
	var inserts []struct {
		at    int // insert before original index at (len(rules) = end)
		prio  int
		sigs  []string
		order int
	}
	removed := map[int]bool{}
	for k, e := range edits {
		switch e.op {
		case opSetDeclaration:
			ds := getDecls(e.rule.i)
			found := -1
			for j, d := range ds {
				if sameProperty(d.Name, strings.HasPrefix(d.Name, "--"), e.prop) {
					found = j
				}
			}
			nd := Declaration{Name: e.prop, Value: strings.TrimSpace(e.text), Important: e.important}
			if found >= 0 {
				nd.Name = ds[found].Name
				ds = append([]Declaration(nil), ds...)
				ds[found] = nd
			} else {
				ds = append(append([]Declaration(nil), ds...), nd)
			}
			decls[e.rule.i] = ds
		case opRemoveDeclaration:
			var ds []Declaration
			for _, d := range getDecls(e.rule.i) {
				if !sameProperty(d.Name, strings.HasPrefix(d.Name, "--"), e.prop) {
					ds = append(ds, d)
				}
			}
			decls[e.rule.i] = ds
		case opRemoveRule, opReplaceRule:
			n := s.subtreeLen(e.rule.i)
			for j := e.rule.i; j < e.rule.i+n; j++ {
				removed[j] = true
			}
			if e.op == opReplaceRule {
				sigs, ok := s.newRuleSigs(e.text, s.rules[e.rule.i].atRules)
				if !ok {
					return nil, false
				}
				inserts = append(inserts, struct {
					at    int
					prio  int
					sigs  []string
					order int
				}{e.rule.i, 0, sigs, k})
			}
		case opInsertRuleBefore, opInsertRuleAfter, opInsertRuleEndOf, opAppendRule:
			var ctx []string
			at := len(s.rules)
			prio := 3
			switch e.op {
			case opInsertRuleBefore:
				ctx, at, prio = s.rules[e.rule.i].atRules, e.rule.i, 2
			case opInsertRuleAfter:
				ctx, at, prio = s.rules[e.rule.i].atRules, e.rule.i+s.subtreeLen(e.rule.i), 1
			case opInsertRuleEndOf:
				r := &s.rules[e.rule.i]
				ctx = append(append([]string(nil), r.atRules...), r.selText)
				at = e.rule.i + s.subtreeLen(e.rule.i)
			}
			sigs, ok := s.newRuleSigs(e.text, ctx)
			if !ok {
				return nil, false
			}
			inserts = append(inserts, struct {
				at    int
				prio  int
				sigs  []string
				order int
			}{at, prio, sigs, k})
		}
	}
	for i, ds := range decls {
		r := &s.rules[i]
		var b strings.Builder
		b.WriteString(strings.Join(r.atRules, "\x02"))
		b.WriteString("\x01")
		b.WriteString(r.selText)
		b.WriteString("\x01")
		for _, d := range ds {
			b.WriteString(declSig(d))
		}
		cur[i].sig = b.String()
	}
	sort.SliceStable(inserts, func(a, b int) bool {
		if inserts[a].at != inserts[b].at {
			return inserts[a].at < inserts[b].at
		}
		if inserts[a].prio != inserts[b].prio {
			return inserts[a].prio < inserts[b].prio
		}
		return inserts[a].order < inserts[b].order
	})
	var out []string
	ii := 0
	for i := 0; i <= len(cur); i++ {
		for ii < len(inserts) && inserts[ii].at == i {
			out = append(out, inserts[ii].sigs...)
			ii++
		}
		if i < len(cur) && !removed[i] {
			out = append(out, cur[i].sig)
		}
	}
	return out, true
}

// newRuleSigs parses css (one rule) and returns the signatures of it and the
// rules inside it, with ctx as the enclosing rules.
func (s *Stylesheet) newRuleSigs(text string, ctx []string) ([]string, bool) {
	text = strings.TrimSpace(text)
	tmp := &Stylesheet{text: text}
	if err := tmp.parse(); err != nil || len(tmp.rules) == 0 {
		return nil, false
	}
	out := make([]string, len(tmp.rules))
	for i := range tmp.rules {
		r := &tmp.rules[i]
		saved := r.atRules
		r.atRules = append(append([]string(nil), ctx...), saved...)
		out[i] = tmp.ruleSig(i)
		r.atRules = saved
	}
	return out, true
}

// styleValue applies a setStyle or removeStyle edit to the value of a style
// attribute (has says whether the attribute exists) and returns the new
// value. It edits only the declaration, as a stylesheet edit does.
func styleValue(old string, has bool, e *Edit) (string, *editFail) {
	if !has {
		old = ""
		if e.op == opRemoveStyle {
			return "", nil
		}
	}
	sh, err := css.ParseDeclarationList(old, nil)
	if err != nil {
		return "", &editFail{EditFailed, "the style attribute is too large to edit"}
	}
	s := &Stylesheet{text: old, sheet: sh, attr: true}
	r := sheetRule{node: css.Root, parent: -1}
	for d := range sh.Children(css.Root) {
		if sh.Nodes[d].Kind == css.NodeDeclaration {
			r.decls = append(r.decls, int32(d))
		}
	}
	s.rules = []sheetRule{r}
	ed := Edit{rule: Rule{s, 0}, prop: e.prop, text: e.text, important: e.important, keepImportant: e.keepImportant}
	var sp []splice
	var f *editFail
	if e.op == opSetStyle {
		ed.op = opSetDeclaration
		sp, f = s.planSetDeclaration(&ed)
	} else {
		ed.op = opRemoveDeclaration
		sp, f = s.planRemoveDeclaration(&ed)
	}
	if f != nil {
		return "", f
	}
	out, err2 := applySplices(old, sp)
	if err2 != nil {
		return "", invalidf("the edit conflicts with itself")
	}
	return out, nil
}

// applySplices applies splices of one text; it refuses overlapping ones.
func applySplices(text string, sp []splice) (string, error) {
	m, err := mergeSplices(sp)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	pos := 0
	for _, x := range m {
		b.WriteString(text[pos:x.start])
		b.WriteString(x.text)
		pos = x.end
	}
	b.WriteString(text[pos:])
	return b.String(), nil
}

// mergeSplices orders splices by position (those at one offset by their
// priority, then list order) and merges deletions that touch or overlap. Any
// other overlap, or an insertion strictly inside a replaced stretch, is an
// error.
func mergeSplices(sp []splice) ([]splice, error) {
	out := append([]splice(nil), sp...)
	for i := range out {
		out[i].seq = i
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.start != b.start {
			return a.start < b.start
		}
		// a replacement or deletion before the insertions at its start
		if (a.end > a.start) != (b.end > b.start) {
			return a.end > a.start
		}
		if a.prio != b.prio {
			return a.prio < b.prio
		}
		return a.seq < b.seq
	})
	var res []splice
	for _, x := range out {
		if n := len(res); n > 0 {
			last := &res[n-1]
			if x.start < last.end {
				switch {
				case last.text == "" && x.text == "":
					if x.end > last.end {
						last.end = x.end
					}
					continue
				case x.start == x.end && x.start > last.start:
					return nil, errConflict
				case x.end <= last.end && x.start == last.start && x.start == x.end:
					return nil, errConflict
				default:
					return nil, errConflict
				}
			}
			if x.start == last.end && last.text == "" && x.text == "" && last.end > last.start && x.end > x.start {
				last.end = x.end
				continue
			}
		}
		res = append(res, x)
	}
	return res, nil
}

var errConflict = errors.New("edits overlap")

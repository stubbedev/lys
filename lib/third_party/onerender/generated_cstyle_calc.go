package onerender

import (
	"math"
	"strconv"
)

// counterInt reads an <integer> descriptor value: a plain integer or a math
// function that computes one (CSS Values 4 section 10). The rule's lengths
// have no element to resolve against, so relative units use the initial font
// size; math inside these descriptors only ever depends on a length's sign.
func counterInt(s string) (int, bool) {
	s = trimSpace(s)
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	p := counterCalc{s: s}
	v, ok := p.top()
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1<<31 {
		return 0, false
	}
	return int(math.RoundToEven(v)), true
}

// counterCalc is a recursive-descent evaluator for the math functions allowed
// in counter style descriptors. Nesting is bounded.
type counterCalc struct {
	s     string
	i     int
	depth int
}

func (p *counterCalc) skip() {
	for p.i < len(p.s) && isCSSSpace(p.s[p.i]) {
		p.i++
	}
}

func (p *counterCalc) top() (float64, bool) {
	p.skip()
	v, ok := p.term()
	p.skip()
	return v, ok && p.i == len(p.s)
}

// term parses a function call, a parenthesised sum or a number.
func (p *counterCalc) term() (float64, bool) {
	p.skip()
	if p.depth > 32 || p.i >= len(p.s) {
		return 0, false
	}
	start := p.i
	for p.i < len(p.s) && (p.s[p.i] >= 'a' && p.s[p.i] <= 'z' || p.s[p.i] >= 'A' && p.s[p.i] <= 'Z' || p.s[p.i] == '-') {
		p.i++
	}
	name := asciiLower(p.s[start:p.i])
	if p.i < len(p.s) && p.s[p.i] == '(' && (name == "" || name == "calc" || name == "sign" || name == "abs" || name == "min" || name == "max" || name == "clamp") {
		p.i++
		p.depth++
		defer func() { p.depth-- }()
		var args []float64
		for {
			v, ok := p.sum()
			if !ok {
				return 0, false
			}
			args = append(args, v)
			p.skip()
			if p.i < len(p.s) && p.s[p.i] == ',' && name != "" && name != "calc" && name != "sign" && name != "abs" {
				p.i++
				continue
			}
			break
		}
		if p.i >= len(p.s) || p.s[p.i] != ')' {
			return 0, false
		}
		p.i++
		switch name {
		case "", "calc":
			return args[0], len(args) == 1
		case "sign":
			if len(args) != 1 {
				return 0, false
			}
			switch {
			case args[0] > 0:
				return 1, true
			case args[0] < 0:
				return -1, true
			}
			return 0, true
		case "abs":
			return math.Abs(args[0]), len(args) == 1
		case "min", "max":
			v := args[0]
			for _, a := range args[1:] {
				if name == "min" {
					v = math.Min(v, a)
				} else {
					v = math.Max(v, a)
				}
			}
			return v, true
		case "clamp":
			if len(args) != 3 {
				return 0, false
			}
			return math.Max(args[0], math.Min(args[1], args[2])), true
		}
		return 0, false
	}
	p.i = start
	return p.number()
}

func (p *counterCalc) number() (float64, bool) {
	start := p.i
	if p.i < len(p.s) && (p.s[p.i] == '+' || p.s[p.i] == '-') {
		p.i++
	}
	for p.i < len(p.s) && (p.s[p.i] >= '0' && p.s[p.i] <= '9' || p.s[p.i] == '.') {
		p.i++
	}
	v, err := strconv.ParseFloat(p.s[start:p.i], 64)
	if err != nil {
		return 0, false
	}
	us := p.i
	for p.i < len(p.s) && (p.s[p.i] >= 'a' && p.s[p.i] <= 'z' || p.s[p.i] >= 'A' && p.s[p.i] <= 'Z') {
		p.i++
	}
	switch asciiLower(p.s[us:p.i]) {
	case "":
	case "px":
	case "em", "rem", "ch", "ex", "lh", "rlh", "cap", "ic", "pc":
		v *= 16
	case "pt":
		v *= 96.0 / 72
	case "in":
		v *= 96
	case "cm":
		v *= 96 / 2.54
	case "mm":
		v *= 96 / 25.4
	case "vw", "vh", "vmin", "vmax", "svw", "svh", "lvw", "lvh", "dvw", "dvh":
		v *= 8
	default:
		return 0, false
	}
	return v, true
}

func (p *counterCalc) sum() (float64, bool) {
	v, ok := p.prod()
	for ok {
		p.skip()
		if p.i+1 < len(p.s) && (p.s[p.i] == '+' || p.s[p.i] == '-') && isCSSSpace(p.s[p.i+1]) {
			op := p.s[p.i]
			p.i++
			w, ok2 := p.prod()
			if !ok2 {
				return 0, false
			}
			if op == '+' {
				v += w
			} else {
				v -= w
			}
			continue
		}
		break
	}
	return v, ok
}

func (p *counterCalc) prod() (float64, bool) {
	v, ok := p.term()
	for ok {
		p.skip()
		if p.i < len(p.s) && (p.s[p.i] == '*' || p.s[p.i] == '/') {
			op := p.s[p.i]
			p.i++
			w, ok2 := p.term()
			if !ok2 {
				return 0, false
			}
			if op == '*' {
				v *= w
			} else {
				if w == 0 {
					return 0, false
				}
				v /= w
			}
			continue
		}
		break
	}
	return v, ok
}

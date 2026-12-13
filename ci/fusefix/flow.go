package main

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

type findings struct {
	products  []ast.Expr
	compounds []*ast.AssignStmt
}

type source = ast.Node

type state map[*types.Var][]source

type function struct {
	unstable map[*types.Var]struct{}
	assigned map[*types.Var]int
}

type analysis struct {
	info      *types.Info
	products  map[ast.Expr]struct{}
	compounds map[*ast.AssignStmt]struct{}
	funcs     map[*types.Func]*ast.BlockStmt
	lits      map[*types.Var]*ast.BlockStmt
	returns   map[*ast.BlockStmt][][]source
	added     map[*ast.BlockStmt]struct{}
	fn        function
	body      *ast.BlockStmt
	breaks    []*[]state
}

func analyze(info *types.Info, files []*ast.File) findings {
	a := &analysis{
		info:      info,
		products:  make(map[ast.Expr]struct{}),
		compounds: make(map[*ast.AssignStmt]struct{}),
		funcs:     make(map[*types.Func]*ast.BlockStmt),
		lits:      make(map[*types.Var]*ast.BlockStmt),
		returns:   make(map[*ast.BlockStmt][][]source),
		added:     make(map[*ast.BlockStmt]struct{}),
	}
	for _, file := range files {
		for _, decl := range file.Decls {
			if d, ok := decl.(*ast.FuncDecl); ok && d.Body != nil {
				if f, ok := info.Defs[d.Name].(*types.Func); ok {
					a.funcs[f] = d.Body
				}
			}
		}
	}
	for _, file := range files {
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Body != nil {
					a.function(d.Body, state{})
				}
			case *ast.GenDecl:
				a.decl(d, state{})
			}
		}
	}
	for body := range a.added {
		if returns := a.returns[body]; len(returns) == 1 {
			a.reach(returns[0])
		}
	}
	f := findings{
		products:  slices.Collect(maps.Keys(a.products)),
		compounds: slices.Collect(maps.Keys(a.compounds)),
	}
	slices.SortFunc(f.products, func(x, y ast.Expr) int { return cmp.Compare(x.Pos(), y.Pos()) })
	slices.SortFunc(f.compounds, func(x, y *ast.AssignStmt) int { return cmp.Compare(x.Pos(), y.Pos()) })
	return f
}

func (a *analysis) function(body *ast.BlockStmt, inherited state) {
	outer, outerBody, outerBreaks := a.fn, a.body, a.breaks
	a.fn, a.body, a.breaks = a.scan(body), body, nil
	a.block(body.List, inherited)
	a.fn, a.body, a.breaks = outer, outerBody, outerBreaks
}

func (a *analysis) captured(s state) state {
	inherited := make(state, len(s))
	for v, sources := range s {
		if _, ok := a.fn.unstable[v]; !ok && a.fn.assigned[v] <= 1 {
			inherited[v] = sources
		}
	}
	return inherited
}

func (a *analysis) scan(body *ast.BlockStmt) function {
	fn := function{unstable: make(map[*types.Var]struct{}), assigned: make(map[*types.Var]int)}
	lits := make(map[*types.Var]*ast.BlockStmt)
	var jumps bool
	var walk func(n ast.Node, lit *ast.FuncLit) bool
	walk = func(n ast.Node, lit *ast.FuncLit) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			ast.Inspect(n.Body, func(m ast.Node) bool { return walk(m, n) })
			return false
		case *ast.BranchStmt:
			jumps = jumps || n.Tok == token.GOTO
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				if v := a.variable(n.X); v != nil {
					fn.unstable[v] = struct{}{}
				}
			}
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE && len(n.Lhs) == len(n.Rhs) {
				for i, rhs := range n.Rhs {
					if fl, ok := rhs.(*ast.FuncLit); ok {
						if v := a.variable(n.Lhs[i]); v != nil {
							lits[v] = fl.Body
						}
					}
				}
			}
		}
		for _, lhs := range assignedBy(n) {
			v := a.variable(lhs)
			if v == nil {
				continue
			}
			fn.assigned[v]++
			if lit != nil && (v.Pos() < lit.Pos() || v.Pos() >= lit.End()) {
				fn.unstable[v] = struct{}{}
			}
		}
		return true
	}
	ast.Inspect(body, func(n ast.Node) bool { return walk(n, nil) })
	for v, lit := range lits {
		if _, ok := fn.unstable[v]; !ok && fn.assigned[v] == 1 {
			a.lits[v] = lit
		}
	}
	if jumps {
		for v, n := range fn.assigned {
			if n > 1 {
				fn.unstable[v] = struct{}{}
			}
		}
	}
	return fn
}

func assignedBy(n ast.Node) []ast.Expr {
	switch n := n.(type) {
	case *ast.AssignStmt:
		return n.Lhs
	case *ast.IncDecStmt:
		return []ast.Expr{n.X}
	case *ast.RangeStmt:
		return slices.DeleteFunc([]ast.Expr{n.Key, n.Value}, func(e ast.Expr) bool { return e == nil })
	case *ast.ValueSpec:
		names := make([]ast.Expr, len(n.Names))
		for i, name := range n.Names {
			names[i] = name
		}
		return names
	}
	return nil
}

func (a *analysis) block(list []ast.Stmt, s state) state {
	for _, st := range list {
		s = a.stmt(st, s)
	}
	return s
}

func (a *analysis) stmt(st ast.Stmt, s state) state {
	if s == nil {
		s = state{}
	}
	switch st := st.(type) {
	case *ast.ExprStmt:
		a.uses(st.X, s)
	case *ast.SendStmt:
		a.uses(st.Chan, s)
		a.uses(st.Value, s)
	case *ast.DeferStmt:
		a.uses(st.Call, s)
	case *ast.GoStmt:
		a.uses(st.Call, s)
	case *ast.IncDecStmt:
		a.uses(st.X, s)
		if a.floating(st.X) {
			a.operand(st.X, s)
		}
		a.define(s, st.X, nil)
	case *ast.AssignStmt:
		a.assign(st, s)
	case *ast.DeclStmt:
		if d, ok := st.Decl.(*ast.GenDecl); ok {
			a.decl(d, s)
		}
	case *ast.LabeledStmt:
		return a.stmt(st.Stmt, s)
	case *ast.BlockStmt:
		return a.block(st.List, s)
	case *ast.IfStmt:
		s = a.stmt(st.Init, s)
		a.uses(st.Cond, s)
		then := a.block(st.Body.List, maps.Clone(s))
		if st.Else == nil {
			return merge(then, s)
		}
		return merge(then, a.stmt(st.Else, maps.Clone(s)))
	case *ast.ForStmt:
		s = a.stmt(st.Init, s)
		a.loop(s, st.Body)
		if st.Post != nil {
			a.loop(s, st.Post)
		}
		a.uses(st.Cond, s)
		a.stmt(st.Post, a.block(st.Body.List, maps.Clone(s)))
		return s
	case *ast.RangeStmt:
		a.uses(st.X, s)
		a.loop(s, st)
		a.block(st.Body.List, maps.Clone(s))
		return s
	case *ast.SwitchStmt:
		s = a.stmt(st.Init, s)
		a.uses(st.Tag, s)
		return a.clauses(st.Body, s)
	case *ast.TypeSwitchStmt:
		s = a.stmt(st.Init, s)
		s = a.stmt(st.Assign, s)
		return a.clauses(st.Body, s)
	case *ast.SelectStmt:
		return a.clauses(st.Body, s)
	case *ast.ReturnStmt:
		for _, e := range st.Results {
			a.uses(e, s)
		}
		if len(st.Results) == 1 {
			a.returns[a.body] = append(a.returns[a.body], a.sources(st.Results, 1, s)[0])
		}
		return nil
	case *ast.BranchStmt:
		if st.Tok == token.BREAK && st.Label == nil && len(a.breaks) > 0 {
			top := a.breaks[len(a.breaks)-1]
			*top = append(*top, s)
		}
		return nil
	}
	return s
}

func (a *analysis) loop(s state, part ast.Node) {
	ast.Inspect(part, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		for _, lhs := range assignedBy(n) {
			if v := a.local(lhs); v != nil {
				s[v] = []source{nil}
			}
		}
		return true
	})
}

func (a *analysis) clauses(body *ast.BlockStmt, s state) state {
	var breaks []state
	a.breaks = append(a.breaks, &breaks)
	defer func() { a.breaks = a.breaks[:len(a.breaks)-1] }()
	var out state
	exhaustive := false
	var carried state
	for _, clause := range body.List {
		start := maps.Clone(s)
		var list []ast.Stmt
		switch c := clause.(type) {
		case *ast.CaseClause:
			exhaustive = exhaustive || c.List == nil
			for _, e := range c.List {
				a.uses(e, s)
			}
			list = c.Body
		case *ast.CommClause:
			exhaustive = true
			start = a.stmt(c.Comm, start)
			list = c.Body
		}
		if carried != nil {
			start = merge(start, carried)
			carried = nil
		}
		end := a.block(list, start)
		if n := len(list); n > 0 {
			if b, ok := list[n-1].(*ast.BranchStmt); ok && b.Tok == token.FALLTHROUGH {
				carried = a.block(list[:n-1], maps.Clone(start))
				continue
			}
		}
		out = merge(out, end)
	}
	if !exhaustive {
		out = merge(out, s)
	}
	for _, b := range breaks {
		out = merge(out, b)
	}
	return out
}

func (a *analysis) decl(d *ast.GenDecl, s state) {
	for _, spec := range d.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for _, e := range vs.Values {
			a.uses(e, s)
		}
		sources := a.sources(vs.Values, len(vs.Names), s)
		for i, name := range vs.Names {
			a.define(s, name, sources[i])
		}
	}
}

func (a *analysis) assign(st *ast.AssignStmt, s state) {
	for _, e := range st.Rhs {
		a.uses(e, s)
	}
	for _, e := range st.Lhs {
		if _, ok := e.(*ast.Ident); !ok {
			a.uses(e, s)
		}
	}
	switch st.Tok {
	case token.DEFINE, token.ASSIGN:
		sources := a.sources(st.Rhs, len(st.Lhs), s)
		for i, lhs := range st.Lhs {
			a.define(s, lhs, sources[i])
		}
	case token.ADD_ASSIGN, token.SUB_ASSIGN:
		if a.floating(st.Lhs[0]) {
			a.operand(st.Lhs[0], s)
			a.operand(st.Rhs[0], s)
		}
		a.define(s, st.Lhs[0], nil)
	case token.MUL_ASSIGN, token.QUO_ASSIGN:
		if a.floating(st.Lhs[0]) && a.multiplies(st.Tok, st.Lhs[0], st.Rhs[0]) {
			a.define(s, st.Lhs[0], []source{st})
			return
		}
		a.define(s, st.Lhs[0], nil)
	default:
		a.define(s, st.Lhs[0], nil)
	}
}

func (a *analysis) sources(values []ast.Expr, n int, s state) [][]source {
	out := make([][]source, n)
	if len(values) != n {
		return out
	}
	for i, e := range values {
		if at, ok := a.productAt(e); ok {
			out[i] = []source{at}
			continue
		}
		if v := a.local(e); v != nil {
			out[i] = s[v]
		}
	}
	return out
}

func (a *analysis) define(s state, lhs ast.Expr, sources []source) {
	v := a.local(lhs)
	if v == nil {
		return
	}
	if _, ok := a.fn.unstable[v]; ok || len(sources) == 0 {
		sources = []source{nil}
	}
	s[v] = sources
}

func (a *analysis) uses(e ast.Expr, s state) {
	if e == nil {
		return
	}
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			a.function(n.Body, a.captured(s))
			return false
		case *ast.BinaryExpr:
			if (n.Op == token.ADD || n.Op == token.SUB) && a.floating(n) {
				a.operand(n.X, s)
				a.operand(n.Y, s)
			}
			if doubled := a.doubled(n); doubled != nil {
				a.operand(doubled, s)
			}
		}
		return true
	})
}

func (a *analysis) operand(e ast.Expr, s state) {
	if at, ok := a.productAt(e); ok {
		a.products[at] = struct{}{}
		return
	}
	inner, _ := strip(e)
	if call, ok := inner.(*ast.CallExpr); ok {
		if body := a.callee(call); body != nil {
			a.added[body] = struct{}{}
		}
		return
	}
	if v := a.local(inner); v != nil {
		a.reach(s[v])
	}
}

func (a *analysis) reach(sources []source) {
	if len(sources) != 1 {
		return
	}
	switch src := sources[0].(type) {
	case *ast.AssignStmt:
		a.compounds[src] = struct{}{}
	case ast.Expr:
		a.products[src] = struct{}{}
	}
}

func (a *analysis) callee(call *ast.CallExpr) *ast.BlockStmt {
	fun := ast.Unparen(call.Fun)
	switch x := fun.(type) {
	case *ast.IndexExpr:
		fun = x.X
	case *ast.IndexListExpr:
		fun = x.X
	}
	if sel, ok := fun.(*ast.SelectorExpr); ok {
		fun = sel.Sel
	}
	id, ok := fun.(*ast.Ident)
	if !ok {
		return nil
	}
	switch obj := a.info.Uses[id].(type) {
	case *types.Func:
		return a.funcs[obj.Origin()]
	case *types.Var:
		return a.lits[obj]
	}
	return nil
}

func merge(x, y state) state {
	switch {
	case x == nil:
		return y
	case y == nil:
		return x
	}
	out := make(state, len(x))
	for v, xs := range x {
		ys, ok := y[v]
		if !ok {
			out[v] = []source{nil}
			continue
		}
		out[v] = union(xs, ys)
	}
	for v := range y {
		if _, ok := x[v]; !ok {
			out[v] = []source{nil}
		}
	}
	return out
}

func union(xs, ys []source) []source {
	out := slices.Clone(xs)
	for _, y := range ys {
		if !slices.Contains(out, y) {
			out = append(out, y)
		}
	}
	return out
}

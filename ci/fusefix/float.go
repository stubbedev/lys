package main

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"
)

func strip(e ast.Expr) (inner, at ast.Expr) {
	at = e
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			at, e = x, x.X
		case *ast.UnaryExpr:
			if x.Op != token.SUB && x.Op != token.ADD {
				return e, e
			}
			e = x.X
			at = e
		default:
			return e, at
		}
	}
}

func (a *analysis) productAt(e ast.Expr) (ast.Expr, bool) {
	inner, at := strip(e)
	p, ok := inner.(*ast.BinaryExpr)
	return at, ok && a.product(p)
}

func (a *analysis) local(e ast.Expr) *types.Var {
	inner, _ := strip(e)
	v := a.variable(inner)
	if v == nil || !isFloat(v.Type()) {
		return nil
	}
	return v
}

func (a *analysis) variable(e ast.Expr) *types.Var {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := a.info.ObjectOf(id).(*types.Var)
	if !ok || v.IsField() || v.Parent() == nil || v.Pkg() == nil || v.Parent() == v.Pkg().Scope() {
		return nil
	}
	return v
}

func (a *analysis) floating(e ast.Expr) bool {
	tv, ok := a.info.Types[e]
	return ok && tv.Value == nil && isFloat(tv.Type)
}

func (a *analysis) product(b *ast.BinaryExpr) bool {
	return a.floating(b) && a.multiplies(b.Op, b.X, b.Y)
}

func (a *analysis) multiplies(op token.Token, x, y ast.Expr) bool {
	switch op {
	case token.MUL, token.MUL_ASSIGN:
		return !a.folds(x) && !a.folds(y)
	case token.QUO, token.QUO_ASSIGN:
		c, ok := a.constant(y)
		return ok && reciprocalExact(c, a.info.TypeOf(y)) && !folding(1/c)
	}
	return false
}

func (a *analysis) folds(e ast.Expr) bool {
	c, ok := a.constant(e)
	return ok && folding(c)
}

func (a *analysis) doubled(b *ast.BinaryExpr) ast.Expr {
	if !a.floating(b) {
		return nil
	}
	is := func(e ast.Expr, want float64) bool {
		c, ok := a.constant(e)
		return ok && c == want
	}
	switch {
	case b.Op == token.MUL && is(b.Y, 2):
		return b.X
	case b.Op == token.MUL && is(b.X, 2):
		return b.Y
	case b.Op == token.QUO && is(b.Y, 0.5):
		return b.X
	}
	return nil
}

func folding(c float64) bool {
	return c == 1 || c == -1 || c == 2
}

func (a *analysis) constant(e ast.Expr) (float64, bool) {
	tv, ok := a.info.Types[e]
	if !ok || tv.Value == nil {
		return 0, false
	}
	c, _ := constant.Float64Val(constant.ToFloat(tv.Value))
	return c, true
}

func reciprocalExact(c float64, t types.Type) bool {
	if isFloat32(t) {
		bits := math.Float32bits(float32(c))
		exp := bits >> 23 & (1<<8 - 1)
		return bits&(1<<23-1) == 0 && exp != 0 && exp != 0xff && exp != 0xfe
	}
	bits := math.Float64bits(c)
	exp := bits >> 52 & (1<<11 - 1)
	return bits&(1<<52-1) == 0 && exp != 0 && exp != 0x7ff && exp != 0x7fe
}

func isFloat(t types.Type) bool {
	return floatKind(t) != types.Invalid
}

func isFloat32(t types.Type) bool {
	return floatKind(t) == types.Float32
}

func floatKind(t types.Type) types.BasicKind {
	t = types.Unalias(t)
	if tp, ok := t.(*types.TypeParam); ok {
		iface, ok := tp.Constraint().Underlying().(*types.Interface)
		if !ok {
			return types.Invalid
		}
		return termsKind(iface)
	}
	b, ok := t.Underlying().(*types.Basic)
	if !ok {
		return types.Invalid
	}
	switch b.Kind() {
	case types.Float32, types.Float64:
		return b.Kind()
	}
	return types.Invalid
}

func termsKind(iface *types.Interface) types.BasicKind {
	if iface.NumEmbeddeds() == 0 {
		return types.Invalid
	}
	kind := types.Float64
	for embedded := range iface.EmbeddedTypes() {
		var terms []types.Type
		switch e := embedded.(type) {
		case *types.Union:
			for term := range e.Terms() {
				terms = append(terms, term.Type())
			}
		default:
			terms = append(terms, e)
		}
		for _, t := range terms {
			var k types.BasicKind
			if inner, ok := t.Underlying().(*types.Interface); ok {
				k = termsKind(inner)
			} else {
				k = floatKind(t)
			}
			if k == types.Invalid {
				return types.Invalid
			}
			if k == types.Float32 {
				kind = types.Float32
			}
		}
	}
	return kind
}

package onehtml

import "github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"

// Tree-scoped names (CSS Shadow 1, section 4.2). A @keyframes or @font-face
// rule in the style sheet of a shadow tree defines a name for that tree; a
// reference (animation-name, font-family) captures the tree of the declaration
// it came from, and it is looked up in that tree first, then in the tree of
// its shadow host, outwards to the document. The reference keeps its tree when
// an inherited property carries it down to another element.

// ReferenceTree returns the root of the tree a tree-scoped reference in
// property prop of element n belongs to: the shadow root, or the document
// root, of the style sheet whose declaration gave n its value for prop. For an
// inherited property with no declaration on n it is the tree of the ancestor,
// in the flat tree, that the value came from; a declaration in a style
// attribute belongs to the tree of its element. When no declaration sets the
// property anywhere it is the tree of n itself. The zero Node is returned for
// a node that is not an element of the document, or for no styles.
//
// A renderer resolves animation-name through [Styles.KeyframesFor], and the
// font-family of an element by walking [Document.TreeScopes] from the root
// this returns, looking for an @font-face of the family in the style sheets
// of each tree ([Document.StylesheetsIn]).
func (s *Styles) ReferenceTree(n Node, prop string) Node {
	if !s.ok() || n.doc != s.doc || n.Kind() != ElementNode {
		return Node{}
	}
	prop = asciiLowerString(prop)
	p, known := style.Lookup(prop)
	inherited := known && p.Inherited()
	s.mu.Lock()
	defer s.mu.Unlock()
	x := n.id
	for hops := 0; hops < maxShadowHops && x >= 0 && s.doc.nodes[x].kind == ElementNode; hops++ {
		if d := s.lastDeclaring(x, prop); d != nil {
			if !(inherited && !d.Inline && !d.Hint && isInheritKeyword(d)) {
				return s.declTree(x, d)
			}
		} else if !inherited {
			break
		}
		x = s.flatParent(x)
	}
	return s.treeNode(s.rootOf(n.id))
}

// isInheritKeyword reports whether a longhand declaration is the keyword
// inherit, which passes the reference on to the parent.
func isInheritKeyword(d *style.Declaration) bool {
	return d.Prop != 0 && !d.Prop.IsShorthand() && asciiLowerString(d.Text()) == "inherit"
}

// lastDeclaring returns the winning declaration that sets longhand prop on
// element x, or nil. The caller holds s.mu.
func (s *Styles) lastDeclaring(x int32, prop string) *style.Declaration {
	ds := s.winners(x)
	for i := len(ds) - 1; i >= 0; i-- {
		d := ds[i]
		if d.Custom != "" || d.Prop == 0 {
			continue
		}
		if d.Prop.Name() == prop {
			return d
		}
		if d.Prop.IsShorthand() {
			for _, l := range d.Leaves() {
				if l.Name() == prop {
					return d
				}
			}
		}
	}
	return nil
}

// declTree is the tree of declaration d that applies to element x.
func (s *Styles) declTree(x int32, d *style.Declaration) Node {
	if r, ok := d.Owner.(*rule); ok && !d.Inline && !d.Hint {
		return s.treeNode(r.set.root)
	}
	return s.treeNode(s.rootOf(x))
}

// rootOf is the shadow root id of the tree element id is in, -1 for the
// document.
func (s *Styles) rootOf(id int32) int32 {
	root, _ := s.shadowPlace(id)
	return root
}

// treeNode is the node standing for the tree with the given shadow root id:
// the root itself, or the document root for a negative id.
func (s *Styles) treeNode(root int32) Node {
	if root < 0 {
		return s.doc.Root()
	}
	return s.doc.h(root)
}

// TreeScopes returns the trees a tree-scoped name is looked up in from the
// tree n is in, in lookup order: n's own tree root (a shadow root, or the
// document root), then the root of the tree holding its shadow host, and so on
// to the document root (CSS Shadow 1, section 4.2). The walk is bounded.
func (d *Document) TreeScopes(n Node) []Node {
	if d == nil || n.doc != d || !n.Valid() {
		return nil
	}
	var out []Node
	cur := n
	for hops := 0; hops < maxShadowHops; hops++ {
		r := cur.ContainingShadowRoot()
		if !r.Valid() {
			return append(out, d.Root())
		}
		out = append(out, r)
		cur = r.Host()
		if !cur.Valid() {
			return out
		}
	}
	return out
}

// StylesheetsIn returns the <style> elements of one tree as stylesheets, in
// tree order: those of the shadow tree with the given shadow root, or of the
// document when root is the document root (the same as [Document.Stylesheets],
// which leaves shadow trees out). Sheets of shadow trees are named
// "shadow:K:0", "shadow:K:1", … where K counts the shadow roots in the order
// of [Document.ShadowRoots]. Any other node gives nil. Use it with
// [Document.TreeScopes] to read the @font-face rules a tree can see.
func (d *Document) StylesheetsIn(root Node) []*Stylesheet {
	if d == nil || root.doc != d {
		return nil
	}
	switch root.Kind() {
	case DocumentNode:
		return d.Stylesheets()
	case ShadowRootNode:
	default:
		return nil
	}
	k := 0
	for r := range d.ShadowRoots() {
		if r.id == root.id {
			break
		}
		k++
	}
	return d.sheetsOf(root, "shadow:"+itoa(k)+":")
}

package model

import (
	"bytes"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// The bounds of composing a USD stage: the layers it loads, how many
// arcs (references, payloads, variants) lead to one opinion, and the
// prims it composes.
const (
	maxUSDLayers   = 64
	maxUSDArcDepth = 16
	maxUSDPrims    = 1 << 18
)

// usdStageLayer is a layer of a stage: the layer, the directory its
// asset paths are relative to, the files they are read through and the
// package those are of ("" for the model's own), and its layer stack,
// itself then its sublayers' stacks, strongest first.
type usdStageLayer struct {
	layer *usdLayer
	dir   string
	files Files
	pkg   string
	stack []*usdStageLayer
}

// usdComposer composes a stage from its root layer: the layers loaded,
// by path, those loading, and the prims composed.
type usdComposer struct {
	r       *reader
	top     *usdStageLayer
	layers  map[string]*usdStageLayer
	loading map[string]bool
	prims   int
}

// usdOpinion is a prim spec that has a say in a composed prim: the
// spec, the stage layer it is in, how many arcs led to it, and the path
// its layer names the composed prim by (from) and the composed prim's
// own (to), which the paths it targets are moved from and to.
type usdOpinion struct {
	spec     *usdPrim
	layer    *usdStageLayer
	depth    int
	from, to string
}

// compose is the stage the root layer, at name in the model's files
// (the directory its assets are relative to), composes: its layer
// stack's prims, with what the classes they inherit, their selected
// variants, their references and payloads (to prims of layers in the
// same files, or in a USDZ package among them, pkg.usdz[layer]) and the
// bases they specialize add, as one layer of
// prims whose properties target composed paths, each property knowing
// the directory its assets are relative to. A layer that does not
// load, an arc past maxUSDArcDepth or to a prim that is not there, and
// a cycle of layers are left out and kept among what was left out; a
// stage of more than maxUSDPrims prims is too large.
func (r *reader) compose(root *usdLayer, dir string) (*usdLayer, error) {
	c := &usdComposer{r: r, layers: make(map[string]*usdStageLayer), loading: make(map[string]bool)}
	top := &usdStageLayer{layer: root, dir: dir, files: r.files}
	top.stack = append([]*usdStageLayer{top}, c.sublayers(top, 0)...)
	c.top = top
	out := &usdLayer{meta: root.meta, byPath: make(map[string]*usdPrim)}
	var opinions []usdOpinion
	for _, l := range top.stack {
		for _, p := range l.layer.roots {
			opinions = append(opinions, usdOpinion{spec: p, layer: l})
		}
	}
	roots, err := c.children(out, "", opinions, 0)
	if err != nil {
		return nil, err
	}
	out.roots = roots
	return out, nil
}

// sublayers are the layer stacks of l's sublayers, strongest first,
// loaded at depth.
func (c *usdComposer) sublayers(l *usdStageLayer, depth int) []*usdStageLayer {
	v, ok := l.layer.meta["subLayers"]
	if !ok || v.kind != usdAsset {
		return nil
	}
	var out []*usdStageLayer
	for _, asset := range v.strs {
		sub, err := c.load(l, asset, depth+1)
		if err != nil {
			c.r.leaveOut(fmt.Errorf("model: the sublayer %s: %w", asset, err))
			continue
		}
		out = append(out, sub.stack...)
	}
	return out
}

// load is the stage layer of the asset asset names relative to from,
// its sublayers loaded with it, at depth.
func (c *usdComposer) load(from *usdStageLayer, asset string, depth int) (*usdStageLayer, error) {
	if path.IsAbs(asset) || asset == "" {
		return nil, fmt.Errorf("%w: the asset path %q", ErrUnsupported, asset)
	}
	files, pkg, dir := from.files, from.pkg, from.dir
	pkgPath, inner, packaged := splitPackagePath(asset)
	if !packaged && strings.EqualFold(path.Ext(asset), ".usdz") {
		pkgPath, packaged = asset, true
	}
	if packaged {
		var err error
		if files, inner, err = c.openPackage(from, pkgPath, inner, depth); err != nil {
			return nil, err
		}
		pkg, dir = pkg+"/"+path.Clean(path.Join(from.dir, pkgPath)), ""
		asset = inner
	}
	name := path.Clean(path.Join(dir, asset))
	key := pkg + "\x00" + name
	if l, ok := c.layers[key]; ok {
		return l, nil
	}
	switch {
	case c.loading[key]:
		return nil, fmt.Errorf("%w: %s composes itself", ErrDamaged, name)
	case depth > maxUSDArcDepth:
		return nil, fmt.Errorf("%w: layers nested past %d", ErrTooLarge, maxUSDArcDepth)
	case len(c.layers) >= maxUSDLayers:
		return nil, fmt.Errorf("%w: more than %d layers", ErrTooLarge, maxUSDLayers)
	}
	data, err := c.r.fileFrom(files, name)
	if err != nil {
		return nil, err
	}
	var layer *usdLayer
	switch {
	case bytes.HasPrefix(data, []byte(usdcMagic)):
		layer, err = parseUSDC(data, c.r.m.lim)
	case bytes.HasPrefix(data, []byte(usdaMagic)):
		layer, err = parseUSDA(data)
	default:
		err = fmt.Errorf("%w: neither a USDA nor a USDC layer", ErrUnsupported)
	}
	if err != nil {
		return nil, err
	}
	c.loading[key] = true
	l := &usdStageLayer{layer: layer, dir: path.Dir(name), files: files, pkg: pkg}
	l.stack = append([]*usdStageLayer{l}, c.sublayers(l, depth)...)
	delete(c.loading, key)
	c.layers[key] = l
	return l, nil
}

// splitPackagePath is the package and the path within it of an asset
// path into a package, pkg.usdz[inner.usdc]; false for one that is not.
func splitPackagePath(asset string) (string, string, bool) {
	open := strings.IndexByte(asset, '[')
	if open < 0 || !strings.HasSuffix(asset, "]") {
		return "", "", false
	}
	return asset[:open], asset[open+1 : len(asset)-1], true
}

// openPackage opens the USDZ package pkg, relative to from, at depth:
// the files it holds, and the layer inner names in it, its root layer
// for none.
func (c *usdComposer) openPackage(from *usdStageLayer, pkg, inner string, depth int) (Files, string, error) {
	if depth > maxUSDArcDepth {
		return nil, "", fmt.Errorf("%w: packages nested past %d", ErrTooLarge, maxUSDArcDepth)
	}
	data, err := c.r.fileFrom(from.files, path.Clean(path.Join(from.dir, pkg)))
	if err != nil {
		return nil, "", err
	}
	files, root, err := c.r.openPackage(data)
	if err != nil {
		return nil, "", fmt.Errorf("the package %s: %w", pkg, err)
	}
	if inner == "" {
		inner = root
	}
	if strings.Contains(inner, "[") {
		return nil, "", fmt.Errorf("%w: the path %q into a package in a package", ErrUnsupported, inner)
	}
	return files, inner, nil
}

// children composes the children of the composed prim at parent ("" for
// the root) from the opinions of its children, by name in the order the
// strongest gives them, at depth.
func (c *usdComposer) children(out *usdLayer, parent string, opinions []usdOpinion, depth int) ([]*usdPrim, error) {
	var names []string
	byName := make(map[string][]usdOpinion)
	for _, o := range opinions {
		name := o.spec.path[strings.LastIndexByte(o.spec.path, '/')+1:]
		if _, ok := byName[name]; !ok {
			names = append(names, name)
		}
		byName[name] = append(byName[name], o)
	}
	kids := make([]*usdPrim, 0, len(names))
	for _, name := range names {
		p, err := c.prim(out, parent+"/"+name, byName[name], depth)
		if err != nil {
			return nil, err
		}
		kids = append(kids, p)
	}
	return kids, nil
}

// prim composes the prim at p from the opinions of its specs, with
// what their selected variants and their references and payloads add,
// weaker each than the opinions before them: defined where any defines
// it, of the strongest type and metadata, each property the strongest
// opinion's, and its children composed alike.
func (c *usdComposer) prim(out *usdLayer, p string, opinions []usdOpinion, depth int) (*usdPrim, error) {
	if depth > maxUSDADepth {
		return nil, fmt.Errorf("%w: prims nested past %d", ErrDamaged, maxUSDADepth)
	}
	if c.prims++; c.prims > maxUSDPrims {
		return nil, fmt.Errorf("%w: more than %d prims", ErrTooLarge, maxUSDPrims)
	}
	opinions = c.arcs(p, opinions)
	composed := &usdPrim{spec: "over", path: p, props: make(map[string]*usdProp), meta: make(map[string]usdValue)}
	var kids []usdOpinion
	for _, o := range opinions {
		switch {
		case o.spec.spec == "def":
			composed.spec = "def"
		case o.spec.spec == "class" && composed.spec == "over":
			composed.spec = "class"
		}
		if composed.typeName == "" {
			composed.typeName = o.spec.typeName
		}
		for k, v := range o.spec.meta {
			if _, ok := composed.meta[k]; !ok {
				composed.meta[k] = v
			}
		}
		for name, prop := range o.spec.props {
			if _, ok := composed.props[name]; !ok {
				composed.props[name] = o.moved(prop)
			}
		}
		for _, k := range o.spec.children {
			kids = append(kids, usdOpinion{spec: k, layer: o.layer, depth: o.depth, from: o.from, to: o.to})
		}
	}
	var err error
	if composed.children, err = c.children(out, p, kids, depth+1); err != nil {
		return nil, err
	}
	out.byPath[p] = composed
	return composed, nil
}

// arcs is opinions with what each one's arcs add after it, in turn,
// strongest first as USD orders them: what it inherits, its selected
// variants, its references and its payloads, each arc's opinions taken
// in turn too, and last, weaker than all of them, what the opinions
// specialize, to maxUSDArcDepth arcs deep; a spec reached twice adds
// nothing the second time, so a cycle of arcs ends.
func (c *usdComposer) arcs(p string, opinions []usdOpinion) []usdOpinion {
	seen := make(map[*usdPrim]bool, len(opinions))
	for _, o := range opinions {
		seen[o.spec] = true
	}
	add := func(list *[]usdOpinion, o usdOpinion) {
		if !seen[o.spec] {
			seen[o.spec] = true
			*list = append(*list, o)
		}
	}
	for done := 0; done < len(opinions); {
		var specialized []usdOpinion
		for i := done; i < len(opinions); i++ {
			o := opinions[i]
			if o.depth >= maxUSDArcDepth {
				if o.hasArcs() {
					c.r.leaveOut(fmt.Errorf("model: %s: arcs past %d deep", p, maxUSDArcDepth))
				}
				continue
			}
			for _, t := range usdTargets(o.spec.meta["inherits"]) {
				for _, in := range c.classArc(p, o, t) {
					add(&opinions, in)
				}
			}
			for _, set := range slices.Sorted(maps.Keys(o.spec.variantSets)) {
				if v := o.spec.variantSets[set][selection(opinions, set)]; v != nil {
					add(&opinions, usdOpinion{spec: v, layer: o.layer, depth: o.depth + 1, from: o.from, to: o.to})
				}
			}
			for _, key := range []string{"references", "payload"} {
				v := o.spec.meta[key]
				if v.kind != usdAsset {
					continue
				}
				for k, asset := range v.strs {
					target := ""
					if k < len(v.prims) {
						target = v.prims[k]
					}
					for _, ref := range c.reference(p, o, asset, target) {
						add(&opinions, ref)
					}
				}
			}
			for _, t := range usdTargets(o.spec.meta["specializes"]) {
				specialized = append(specialized, c.classArc(p, o, t)...)
			}
		}
		done = len(opinions)
		for _, sp := range specialized {
			add(&opinions, sp)
		}
	}
	return opinions
}

// hasArcs reports whether o's spec has arcs to follow.
func (o usdOpinion) hasArcs() bool {
	m := o.spec.meta
	return len(o.spec.variantSets) > 0 || m["references"].kind == usdAsset || m["payload"].kind == usdAsset ||
		len(usdTargets(m["inherits"])) > 0 || len(usdTargets(m["specializes"])) > 0
}

// usdTargets are the prim paths an inherits or specializes list v
// names: as USDA metadata keeps them (references within the layer) or
// a crate (paths).
func usdTargets(v usdValue) []string {
	switch v.kind {
	case usdPath:
		return v.strs
	case usdAsset:
		var out []string
		for i, p := range v.prims {
			if p != "" && i < len(v.strs) && v.strs[i] == "" {
				out = append(out, p)
			}
		}
		return out
	}
	return nil
}

// classArc is the opinions an inherits or specializes arc of o, the
// composed prim p's, to the prim at target adds: the specs at the
// stage's own path for the target (the class as the stage sees it,
// where o's layer names it otherwise), then those of o's layer stack at
// the target, their paths moved to p's.
func (c *usdComposer) classArc(p string, o usdOpinion, target string) []usdOpinion {
	target = resolveUSDPath(o.spec.path, target)
	var out []usdOpinion
	stacks := []struct {
		stack []*usdStageLayer
		at    string
	}{{c.top.stack, o.move(target)}, {o.layer.stack, target}}
	if stacks[0].at == target && o.layer.stack[0] == c.top {
		stacks = stacks[1:]
	}
	for _, s := range stacks {
		for _, l := range s.stack {
			if spec := l.layer.byPath[s.at]; spec != nil {
				out = append(out, usdOpinion{spec: spec, layer: l, depth: o.depth + 1, from: s.at, to: p})
			}
		}
	}
	if len(out) == 0 {
		c.r.leaveOut(fmt.Errorf("model: %s: %w: no class %s to inherit or specialize", p, ErrDamaged, target))
	}
	return out
}

// selection is the variant of the set the strongest opinion selects,
// "" for none.
func selection(opinions []usdOpinion, set string) string {
	for _, o := range opinions {
		if v, ok := o.spec.meta["variants"].dict[set]; ok && v.kind == usdText && len(v.strs) == 1 {
			return v.strs[0]
		}
	}
	return ""
}

// reference is the opinions a reference or payload of o, the composed
// prim p's, adds: the specs, through the layer stack of the asset it
// names (o's own layer for none), of the prim it names, else of that
// layer's default prim, their paths moved to p's. One that does not
// resolve adds none, and is kept among what was left out.
func (c *usdComposer) reference(p string, o usdOpinion, asset, target string) []usdOpinion {
	stack := o.layer.stack
	if asset != "" {
		l, err := c.load(o.layer, asset, o.depth+1)
		if err != nil {
			c.r.leaveOut(fmt.Errorf("model: %s: the layer %s: %w", p, asset, err))
			return nil
		}
		stack = l.stack
	}
	if target == "" {
		v := stack[0].layer.meta["defaultPrim"]
		if v.kind != usdText || len(v.strs) != 1 {
			c.r.leaveOut(fmt.Errorf("model: %s: %w: the layer %s names no default prim", p, ErrDamaged, asset))
			return nil
		}
		target = "/" + v.strs[0]
	}
	var out []usdOpinion
	for _, l := range stack {
		if spec := l.layer.byPath[target]; spec != nil {
			out = append(out, usdOpinion{spec: spec, layer: l, depth: o.depth + 1, from: target, to: p})
		}
	}
	if len(out) == 0 {
		c.r.leaveOut(fmt.Errorf("model: %s: %w: no prim %s in %q", p, ErrDamaged, target, asset))
	}
	return out
}

// move is the path q of o's layer as the composed stage names it.
func (o usdOpinion) move(q string) string {
	switch {
	case o.from == "" || o.from == o.to:
		return q
	case q == o.from:
		return o.to
	case strings.HasPrefix(q, o.from+"/") || strings.HasPrefix(q, o.from+"."):
		return o.to + q[len(o.from):]
	}
	return q
}

// moved is prop, of o's spec, as the composed prim holds it: what it
// targets resolved against the spec and moved to composed paths, and
// the directory its assets are relative to o's layer's.
func (o usdOpinion) moved(prop *usdProp) *usdProp {
	out := *prop
	out.dir, out.files = o.layer.dir, o.layer.files
	if len(prop.connect) > 0 {
		out.connect = make([]string, len(prop.connect))
		for i, t := range prop.connect {
			out.connect[i] = o.move(resolveUSDPath(o.spec.path, t))
		}
	}
	return &out
}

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
// asset paths are relative to, and its layer stack, itself then its
// sublayers' stacks, strongest first.
type usdStageLayer struct {
	layer *usdLayer
	dir   string
	stack []*usdStageLayer
}

// usdComposer composes a stage from its root layer: the layers loaded,
// by path, those loading, and the prims composed.
type usdComposer struct {
	r       *reader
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
// stack's prims, with what their references and payloads (to prims of
// layers in the same files) and selected variants add, as one layer of
// prims whose properties target composed paths, each property knowing
// the directory its assets are relative to. A layer that does not
// load, an arc past maxUSDArcDepth or to a prim that is not there, and
// a cycle of layers are left out and kept among what was left out; a
// stage of more than maxUSDPrims prims is too large.
func (r *reader) compose(root *usdLayer, dir string) (*usdLayer, error) {
	c := &usdComposer{r: r, layers: make(map[string]*usdStageLayer), loading: make(map[string]bool)}
	top := &usdStageLayer{layer: root, dir: dir}
	top.stack = append([]*usdStageLayer{top}, c.sublayers(top, 0)...)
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
	if strings.Contains(asset, "[") || path.IsAbs(asset) || asset == "" {
		return nil, fmt.Errorf("%w: the asset path %q", ErrUnsupported, asset)
	}
	name := path.Clean(path.Join(from.dir, asset))
	if l, ok := c.layers[name]; ok {
		return l, nil
	}
	switch {
	case c.loading[name]:
		return nil, fmt.Errorf("%w: %s composes itself", ErrDamaged, name)
	case depth > maxUSDArcDepth:
		return nil, fmt.Errorf("%w: layers nested past %d", ErrTooLarge, maxUSDArcDepth)
	case len(c.layers) >= maxUSDLayers:
		return nil, fmt.Errorf("%w: more than %d layers", ErrTooLarge, maxUSDLayers)
	}
	data, err := c.r.file(name)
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
	c.loading[name] = true
	l := &usdStageLayer{layer: layer, dir: path.Dir(name)}
	l.stack = append([]*usdStageLayer{l}, c.sublayers(l, depth)...)
	delete(c.loading, name)
	c.layers[name] = l
	return l, nil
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

// arcs is opinions with what each one's selected variants, references
// and payloads add after it, in turn, each arc's opinions taken in
// turn too, to maxUSDArcDepth arcs deep; a spec reached twice adds
// nothing the second time, so a cycle of arcs ends.
func (c *usdComposer) arcs(p string, opinions []usdOpinion) []usdOpinion {
	seen := make(map[*usdPrim]bool, len(opinions))
	for _, o := range opinions {
		seen[o.spec] = true
	}
	add := func(o usdOpinion) {
		if !seen[o.spec] {
			seen[o.spec] = true
			opinions = append(opinions, o)
		}
	}
	for i := 0; i < len(opinions); i++ { //nolint:intrange // the opinions grow as they are walked
		o := opinions[i]
		if o.depth >= maxUSDArcDepth {
			if len(o.spec.variantSets) > 0 || o.spec.meta["references"].kind == usdAsset || o.spec.meta["payload"].kind == usdAsset {
				c.r.leaveOut(fmt.Errorf("model: %s: arcs past %d deep", p, maxUSDArcDepth))
			}
			continue
		}
		for _, set := range slices.Sorted(maps.Keys(o.spec.variantSets)) {
			if v := o.spec.variantSets[set][selection(opinions, set)]; v != nil {
				add(usdOpinion{spec: v, layer: o.layer, depth: o.depth + 1, from: o.from, to: o.to})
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
					add(ref)
				}
			}
		}
	}
	return opinions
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
	out.dir = o.layer.dir
	if len(prop.connect) > 0 {
		out.connect = make([]string, len(prop.connect))
		for i, t := range prop.connect {
			out.connect[i] = o.move(resolveUSDPath(o.spec.path, t))
		}
	}
	return &out
}

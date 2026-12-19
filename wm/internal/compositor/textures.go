package compositor

import (
	"errors"
	"fmt"
	"image"
	"maps"
	"slices"

	gtext "github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/wm/internal/dmabuf"
	"github.com/stubbedev/lys/wm/internal/gpu"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/seat"
	"github.com/stubbedev/lys/wm/internal/shm"
	"github.com/stubbedev/lys/wm/internal/singlepixel"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/syncobj"
)

type texture interface {
	opaque() bool
	release(c *Compositor, s *surface.Surface) error
	draw(c *Compositor, pass *frame, d surfaceDraw)
	alphaCut(cut render.AlphaCut) (render.Texture, render.AlphaCut, bool)
	scanoutBuffer() (*dmabuf.Buffer, bool)
	reupload(c *Compositor, s *surface.Surface) error
	readable() (render.Texture, bool)
	upload() (uploaded, bool)
}

type surfaceDraw struct {
	s     *surface.Surface
	dst   image.Rectangle
	alpha float32
	mask  render.Mask
}

func drawSampled(c *Compositor, pass *frame, tex render.Texture, d surfaceDraw) {
	s := d.s
	pass.ops = append(pass.ops, drawOp{tex: tex, src: s.BufferSource().Source(), dst: d.dst, transform: s.Transform().Invert(), alpha: d.alpha, surface: s, size: s.Size(), opaque: c.opaque(s) && d.alpha == 1, mask: d.mask, space: c.surfaceSpace(s)})
}

type uploaded struct {
	tex    render.Texture
	format render.Format
	size   image.Point
}

type importedTexture struct {
	tex  render.Texture
	yuv  gpu.YUVEncoding
	left func() error
}

type imported struct {
	tex    render.Texture
	buffer *dmabuf.Buffer
}

func (t uploaded) draw(c *Compositor, pass *frame, d surfaceDraw) { drawSampled(c, pass, t.tex, d) }

func (t uploaded) alphaCut(cut render.AlphaCut) (render.Texture, render.AlphaCut, bool) {
	return t.tex, cut, true
}

func (uploaded) scanoutBuffer() (*dmabuf.Buffer, bool) { return nil, false }

func (t uploaded) readable() (render.Texture, bool) { return t.tex, true }

func (t uploaded) upload() (uploaded, bool) { return t, true }

func (t uploaded) reupload(c *Compositor, s *surface.Surface) error {
	b, ok := s.Buffer().(*shm.Buffer)
	if !ok || b.Format() != t.format || b.Size() != t.size {
		return c.dropTexture(s)
	}
	c.reuploads++
	c.uploadRects = append(c.uploadRects[:0], image.Rectangle{Max: t.size})
	return b.ReadPixels(func(px render.Pixels) error { return c.updateTexture(t, s, px) })
}

func (t uploaded) opaque() bool { return t.format.Opaque() }

func (t imported) draw(c *Compositor, pass *frame, d surfaceDraw) { drawSampled(c, pass, t.tex, d) }

func (t imported) alphaCut(cut render.AlphaCut) (render.Texture, render.AlphaCut, bool) {
	return t.tex, cut, true
}

func (t imported) scanoutBuffer() (*dmabuf.Buffer, bool) { return t.buffer, true }

func (t imported) readable() (render.Texture, bool) { return t.tex, true }

func (imported) upload() (uploaded, bool) { return uploaded{}, false }

func (imported) reupload(*Compositor, *surface.Surface) error { return nil }

func (t imported) opaque() bool { return !t.buffer.DMABUF().Format.HasAlpha() }

type filled struct {
	color render.Color
}

func (t filled) draw(_ *Compositor, pass *frame, d surfaceDraw) {
	pass.fillSurface(d.s, d.dst, scaleColor(t.color, d.alpha), d.mask)
}

func (t filled) alphaCut(cut render.AlphaCut) (render.Texture, render.AlphaCut, bool) {
	return nil, render.AlphaCut{}, float32(t.color.A())/0xff > cut.Threshold
}

func (filled) scanoutBuffer() (*dmabuf.Buffer, bool) { return nil, false }

func (filled) readable() (render.Texture, bool) { return nil, false }

func (filled) upload() (uploaded, bool) { return uploaded{}, false }

func (filled) reupload(*Compositor, *surface.Surface) error { return nil }

func (t filled) opaque() bool { return t.color.A() == 0xff }

func (filled) release(*Compositor, *surface.Surface) error { return nil }

func (t imported) release(c *Compositor, s *surface.Surface) error {
	return c.releaseBuffer(t.buffer, s.Client())
}

func (t uploaded) release(c *Compositor, s *surface.Surface) error {
	if err := c.destroyTexture(t.tex); err != nil {
		return fmt.Errorf("compositor: destroy the texture of wl_surface@%d: %w", s.Resource().Base().ID(), err)
	}
	return nil
}

type dmabufRenderer interface {
	dmabuf.Importer
	ImportTexture(b gpu.DMABUF) (render.Texture, error)
	Exports() bool
}

type syncRenderer interface {
	syncobj.Fencer
	RenderNode() (string, bool, error)
	NativeFences() bool
}

func (c *Compositor) Committed(s *surface.Surface) error {
	if c.lagging {
		c.lagging, c.layoutDirty = false, true
		if err := c.scheduleAll(); err != nil {
			return err
		}
	}
	_, drawable := c.textures[s]
	if s.Attached() {
		if err := c.attach(s); err != nil {
			return err
		}
	}
	_, stillDrawable := c.textures[s]
	root := s.Root()
	moved, p := c.refootprint(root)
	reach := moved || p != placedAt || s.Offset() != (image.Point{}) || drawable != stillDrawable
	err := errors.Join(c.cursorCommitted(s), c.noteCommit(s, reach || s.Restacked()), c.updateCursorSessions())
	if p != inputless && (reach || s.InputChanged() || s.Restacked()) {
		err = errors.Join(err, c.refreshPointer())
	}
	d := s.Damage()
	if len(d) > 0 {
		c.contentChanged(s)
	}
	if c.switcher != nil && (len(d) > 0 || reach) {
		c.switcherCommitted(root)
	}
	if c.overview != nil && (len(d) > 0 || reach) {
		c.overviewCommitted(root)
	}
	if c.keptBackdrop && c.overview == nil {
		err = errors.Join(err, c.backdropCommitted(root))
	}
	tree := reshapedTree{root: root}
	if reach {
		tree.at = c.drawnExtent(root)
	}
	for _, o := range c.outputs {
		shows := showsTree(c.shown[o], root)
		if shows && len(d) > 0 {
			c.sceneOf(o).damaged(s, d)
			hintDamage(o, d)
		}
		switch {
		case reach && !c.reaches(o, tree):
			continue
		case !reach && (!shows || c.sceneOf(o).culled[s]):
			continue
		}
		if e := c.schedule(o); e != nil {
			err = errors.Join(err, e)
		}
	}
	return errors.Join(err, c.throttleUndrawn(s))
}

type placedRole interface {
	Placement() image.Rectangle
}

type placing uint8

const (
	inputless placing = iota
	unplaced
	placedAt
)

type footprint struct {
	bounds, placement image.Rectangle
}

func (c *Compositor) placement(root *surface.Surface) (image.Rectangle, placing) {
	if role, ok := root.Role().(placedRole); ok {
		return role.Placement(), placedAt
	}
	return c.inputPopupPlacement(root)
}

func (c *Compositor) refootprint(root *surface.Surface) (bool, placing) {
	at, p := c.placement(root)
	if p != placedAt {
		return c.forgetFootprint(root), p
	}
	return c.placeFootprint(root, at), p
}

func (c *Compositor) placeFootprint(root *surface.Surface, at image.Rectangle) bool {
	now := footprint{root.TreeBounds(), at}
	if was, seen := c.footprints[root]; seen && was == now {
		return false
	}
	c.footprints[root] = now
	return true
}

func (c *Compositor) forgetFootprint(root *surface.Surface) bool {
	_, seen := c.footprints[root]
	delete(c.footprints, root)
	return seen
}

type reshapedTree struct {
	root *surface.Surface
	at   image.Rectangle
}

func (c *Compositor) reaches(o *output.Output, t reshapedTree) bool {
	return showsTree(c.shown[o], t.root) || t.at.Overlaps(o.Logical())
}

func (c *Compositor) scheduleReached(trees []reshapedTree) error {
	var err error
	for _, o := range c.outputs {
		if c.reachesAny(o, trees) {
			err = errors.Join(err, c.schedule(o))
		}
	}
	return err
}

func (c *Compositor) reachesAny(o *output.Output, trees []reshapedTree) bool {
	for _, t := range trees {
		if c.reaches(o, t) {
			return true
		}
	}
	return false
}

func (c *Compositor) drawnExtent(root *surface.Surface) image.Rectangle {
	if org, ok := c.originOf(root); ok {
		return org.extent(root.TreeBounds())
	}
	if icon, at, ok := c.dragIcon(); ok && icon == root {
		return at.extent(root.TreeBounds())
	}
	return image.Rectangle{}
}

func showsTree(shown []*surface.Surface, root *surface.Surface) bool {
	for _, s := range shown {
		if s.Root() == root {
			return true
		}
	}
	return false
}

func (c *Compositor) attach(s *surface.Surface) error {
	if _, ok := s.Buffer().(*shm.Buffer); !ok {
		delete(c.cursorPixels, s)
	}
	switch b := s.Buffer().(type) {
	case nil:
		return errors.Join(c.keepSnapshot(s), c.dropTexture(s))
	case *shm.Buffer:
		if err := c.upload(s, b); err != nil {
			return err
		}
		return b.Release()
	case *dmabuf.Buffer:
		d := b.DMABUF()
		if d.Format.YUV() {
			d.YUV = c.colorrep.Of(s)
			if d.YUV.Coefficients == gpu.CoefficientsUnspecified {
				def := gpu.DefaultYUV(d.Size)
				d.YUV.Coefficients, d.YUV.Range = def.Coefficients, def.Range
			}
		}
		cached, ok := c.imported[b]
		if ok && cached.yuv == d.YUV {
			if shown, ok := c.scanoutBufferOf(s); ok && shown == b {
				return nil
			}
		}
		if ok && cached.yuv != d.YUV {
			delete(c.imported, b)
			if err := c.destroyTexture(cached.tex); err != nil {
				return err
			}
			ok = false
		}
		tex := cached.tex
		if !ok {
			var err error
			if tex, err = c.importer.ImportTexture(d); err != nil {
				return fmt.Errorf("compositor: import the dmabuf of wl_surface@%d: %w", s.Resource().Base().ID(), err)
			}
			c.imported[b] = importedTexture{tex: tex, yuv: d.YUV, left: func() error { return c.leftScreen(b) }}
		}
		if err := c.dropTexture(s); err != nil {
			return err
		}
		c.textures[s] = imported{tex, b}
		return nil
	case *singlepixel.Buffer:
		p := b.Pixel()
		if err := c.dropTexture(s); err != nil {
			return err
		}
		c.textures[s] = filled{gtext.ColorFromBytes(p)}
		return b.Release()
	default:
		return fmt.Errorf("compositor: no upload path for buffers of type %T", b)
	}
}

const (
	textureRoundUp     = 128
	textureRoomPerSide = 2
	textureMostUnused  = textureRoomPerSide * textureRoomPerSide
)

func textureHolds(tex, size image.Point) bool {
	return size.In(image.Rectangle{Max: tex.Add(image.Pt(1, 1))}) && tex.X*tex.Y <= textureMostUnused*size.X*size.Y
}

func roomyTextureSize(size image.Point) image.Point {
	return image.Pt(roomyTextureSide(size.X), roomyTextureSide(size.Y))
}

func roomyTextureSide(n int) int {
	return min((n+textureRoundUp-1)/textureRoundUp*textureRoundUp, textureRoomPerSide*n)
}

func (c *Compositor) upload(s *surface.Surface, b *shm.Buffer) error {
	full := image.Rectangle{Max: b.Size()}
	var t uploaded
	ok := false
	if had, kept := c.textures[s]; kept {
		t, ok = had.upload()
	}
	reusable := ok && t.format == b.Format() && textureHolds(t.tex.Size(), b.Size())
	damageOnly := reusable && t.size == b.Size()
	c.uploadRects = append(c.uploadRects[:0], full)
	if damageOnly {
		c.uploadRects = c.uploadRects[:0]
		for _, r := range s.BufferDamage() {
			if r = r.Intersect(full); !r.Empty() {
				c.uploadRects = append(c.uploadRects, r)
			}
		}
	}
	return b.ReadPixels(func(px render.Pixels) error {
		if seat.IsCursorSurface(s) {
			c.keepCursorPixels(s, b.Format(), b.Size(), px)
		}
		if reusable {
			t.size = b.Size()
			c.textures[s] = t
			return c.updateTexture(t, s, px)
		}
		size := b.Size()
		if ok {
			size = roomyTextureSize(size)
		}
		tex, err := c.renderer.NewBlankTexture(b.Format(), size)
		if err == nil {
			if err = updateRects(tex, c.uploadRects, px); err != nil {
				err = errors.Join(err, tex.Destroy())
			}
		}
		if err != nil {
			return fmt.Errorf("compositor: upload wl_surface@%d: %w", s.Resource().Base().ID(), err)
		}
		if err := c.dropTexture(s); err != nil {
			return errors.Join(err, tex.Destroy())
		}
		c.textures[s] = uploaded{tex, b.Format(), b.Size()}
		return nil
	})
}

func (c *Compositor) updateTexture(t uploaded, s *surface.Surface, px render.Pixels) error {
	if err := updateRects(t.tex, c.uploadRects, px); err != nil {
		return fmt.Errorf("compositor: upload wl_surface@%d: %w", s.Resource().Base().ID(), err)
	}
	return nil
}

func updateRects(tex render.Texture, rects []image.Rectangle, px render.Pixels) error {
	for _, r := range rects {
		if err := px.Into(tex, r, r.Min); err != nil {
			return err
		}
	}
	return nil
}

func (c *Compositor) keepCursorPixels(s *surface.Surface, format render.Format, size image.Point, px render.Pixels) {
	cp := c.cursorPixels[s]
	if cp == nil || cp.size != size {
		cp = &cursorPixels{pix: make([]byte, size.X*size.Y*4), size: size}
		c.cursorPixels[s] = cp
	}
	for _, r := range c.uploadRects {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			dst := cp.pix[(y*size.X+r.Min.X)*4 : (y*size.X+r.Max.X)*4]
			copy(dst, px.Data[y*px.Stride+r.Min.X*4:])
			format.DecodeRow(dst)
		}
	}
}

func (c *Compositor) dropTexture(s *surface.Surface) error {
	t, ok := c.textures[s]
	if !ok {
		return nil
	}
	delete(c.textures, s)
	return t.release(c, s)
}

func (c *Compositor) BufferDestroyed(b *dmabuf.Buffer) error {
	errs := []error{c.scanoutBufferGone(b)}
	shown := false
	for s, t := range c.textures {
		if on, ok := t.scanoutBuffer(); ok && on == b {
			delete(c.textures, s)
			shown = true
		}
	}
	if cached, ok := c.imported[b]; ok {
		delete(c.imported, b)
		errs = append(errs, c.destroyTexture(cached.tex))
	}
	if t, ok := c.captureTargets[b]; ok {
		delete(c.captureTargets, b)
		errs = append(errs, t.Destroy())
	}
	if shown {
		errs = append(errs, c.scheduleAll())
	}
	return errors.Join(errs...)
}

func (c *Compositor) scanoutBufferOf(s *surface.Surface) (*dmabuf.Buffer, bool) {
	t, ok := c.textures[s]
	if !ok {
		return nil, false
	}
	return t.scanoutBuffer()
}

func (c *Compositor) opaque(s *surface.Surface) bool {
	t, ok := c.textures[s]
	return ok && t.opaque() || s.Opaque().Covers(image.Rectangle{Max: s.Size()})
}

func (c *Compositor) drawable(s *surface.Surface) bool {
	_, ok := c.textures[s]
	return ok
}

func (c *Compositor) Destroyed(s *surface.Surface) error {
	if c.overview != nil {
		c.overviewForget(s)
	}
	if err := c.seat.SurfaceDestroyed(s); err != nil {
		return err
	}
	if err := c.dropTexture(s); err != nil {
		return err
	}
	delete(c.footprints, s)
	delete(c.committedAt, s)
	delete(c.cursorPixels, s)
	delete(c.hidden.waiting, s)
	var errs []error
	frosted := c.keepsFrostOf(s)
	for _, sc := range c.scenes {
		sc.forget(s)
		if !frosted {
			errs = append(errs, sc.blurs.forget(s))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("compositor: free the blur of wl_surface@%d: %w", s.Resource().Base().ID(), err)
	}
	for o, shown := range c.shown {
		c.shown[o] = slices.DeleteFunc(shown, func(x *surface.Surface) bool { return x == s })
	}
	c.entered.forget(s)
	maps.DeleteFunc(c.filled, func(_ *output.Output, f filling) bool { return f.surface == s })
	return nil
}

func (c *Compositor) destroyTexture(t render.Texture) error {
	return errors.Join(c.redrawWithout(t), t.Destroy())
}

func (c *Compositor) releaseTarget(t render.TextureTarget) error {
	return errors.Join(c.redrawWithout(t.Texture()), t.Destroy())
}

func (c *Compositor) redrawWithout(t render.Texture) error {
	var errs []error
	for o, sc := range c.scenes {
		if sc.stale || !sc.draws(t) {
			continue
		}
		sc.stale = true
		if c.outputLive(o) {
			errs = append(errs, c.schedule(o))
		}
	}
	return errors.Join(errs...)
}

func (c *Compositor) alphaOf(s *surface.Surface) float32 {
	return c.alpha.Alpha(s) * c.hyprSurfaces.Opacity(s)
}

func (c *Compositor) ShownPixels(s *surface.Surface) (pix []byte, stride int, err error) {
	t, ok := c.textures[s]
	var tex render.Texture
	if ok {
		tex, ok = t.readable()
	}
	if !ok {
		return nil, 0, fmt.Errorf("compositor: wl_surface@%d shows no texture to read", s.Resource().Base().ID())
	}
	size := tex.Size()
	target, err := c.renderer.NewTarget(size)
	if err != nil {
		return nil, 0, err
	}
	defer func() { err = errors.Join(err, target.Destroy()) }()
	bounds := image.Rectangle{Max: size}
	p, err := c.renderer.Begin(target, render.Region{bounds})
	if err != nil {
		return nil, 0, err
	}
	p.Clear(render.Color(0))
	p.DrawTexture(tex, render.FRect{W: float64(size.X), H: float64(size.Y)}.Source(), bounds, render.Normal, 1, render.Mask{})
	if err := p.End(); err != nil {
		return nil, 0, err
	}
	stride = size.X * 4
	pix = make([]byte, stride*size.Y)
	return pix, stride, target.Read(pix, stride)
}

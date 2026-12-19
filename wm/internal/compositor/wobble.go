package compositor

import (
	"errors"
	"image"
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
)

const wobbleGrid = 8

func (c *Compositor) wobbleSpring() anim.Spring {
	if s, ok := c.animations.Curve(anim.WindowsMove).(anim.Spring); ok {
		return s
	}
	return anim.Wobbly
}

func (c *Compositor) wobbleWith(w *window, goal image.Rectangle, now time.Duration) {
	d := goal.Min.Sub(w.tile.Min)
	if d == (image.Point{}) || w.tile.Empty() {
		return
	}
	if w.wobble == nil {
		w.wobble = anim.NewWobble(c.wobbleSpring(), wobbleGrid, wobbleGrid, now)
	}
	w.wobble.Advance(now)
	grab := c.interaction.last.Sub(w.tile.Min)
	u := min(max(float64(grab.X)/float64(w.tile.Dx()), 0), 1)
	v := min(max(float64(grab.Y)/float64(w.tile.Dy()), 0), 1)
	w.wobble.Shift(float64(d.X), float64(d.Y), u, v)
}

func (c *Compositor) drawWobble(pass *frame, o *output.Output, w *window, from int) error {
	if w.wobble == nil {
		return nil
	}
	w.wobble.Advance(c.frameTime)
	if w.wobble.Resting() && (c.interaction == nil || c.interaction.w != w) {
		return nil
	}
	tile := deviceRect(o, w.tile)
	if tile.Empty() {
		return nil
	}
	if err := c.renderJelly(pass, o, &w.jelly, tile, from); err != nil {
		return err
	}
	cols, rows := w.wobble.Grid()
	scale := o.Scale().Float()
	node := func(i, j int) (float64, float64) {
		dx, dy := w.wobble.Offset(i, j)
		return float64(tile.Min.X) + float64(tile.Dx()*i)/float64(cols) + float64(dx*scale), float64(tile.Min.Y) + float64(tile.Dy()*j)/float64(rows) + float64(dy*scale)
	}
	round := func(v float64) int { return int(math.Round(v)) }
	content := render.FRect{W: float64(tile.Dx()), H: float64(tile.Dy())}
	for j := range rows {
		for i := range cols {
			lx0, ly0 := node(i, j)
			lx1, ly1 := node(i, j+1)
			rx0, ry0 := node(i+1, j)
			rx1, ry1 := node(i+1, j+1)
			dst := image.Rect(round((lx0+lx1)/2), round((ly0+ry0)/2), round((rx0+rx1)/2), round((ly1+ry1)/2))
			if dst.Empty() {
				continue
			}
			src := render.FRect{X: float64(tile.Dx()*i) / float64(cols), Y: float64(tile.Dy()*j) / float64(rows), W: float64(tile.Dx()) / float64(cols), H: float64(tile.Dy()) / float64(rows)}
			pass.ops = append(pass.ops, drawOp{tex: w.jelly.texture(), src: render.Source{Rect: src, Content: content}, dst: dst, alpha: 1, version: w.jelly.version})
		}
	}
	return nil
}

type jelly struct {
	target  render.TextureTarget
	ops     []drawOp
	area    image.Rectangle
	out     colorOut
	version uint64
}

func (j *jelly) texture() render.Texture {
	return j.target.Texture()
}

func (c *Compositor) renderJelly(pass *frame, o *output.Output, j *jelly, area image.Rectangle, from int) error {
	size := area.Size()
	if j.target == nil || !textureHolds(j.target.Size(), size) {
		if err := c.dropJelly(j); err != nil {
			return err
		}
		tt, err := c.newSceneTarget(o, roomyTextureSize(size))
		if err != nil {
			return err
		}
		j.target = tt
	}
	c.resolveBlurs(o, pass, from, nil)
	ops, out := pass.ops[from:], c.sceneOut(o)
	if j.version != 0 && j.area == area && j.out == out && slices.Equal(j.ops, ops) && !c.sceneOf(o).contentChanged(ops, area) {
		pass.ops = pass.ops[:from]
		return nil
	}
	f := frame{ops: ops}
	if err := c.replayInto(j.target, &f, area, out); err != nil {
		return err
	}
	c.jellyGen++
	j.version, j.area, j.out = c.jellyGen, area, out
	j.ops = append(j.ops[:0], ops...)
	pass.ops = pass.ops[:from]
	return nil
}

func (c *Compositor) JellyRedraws() uint64 {
	return c.jellyGen
}

func (c *Compositor) dropJelly(j *jelly) error {
	if j.target == nil {
		return nil
	}
	err := c.releaseTarget(j.target)
	*j = jelly{}
	return err
}

func (c *Compositor) settleWobbles() error {
	var errs []error
	for _, w := range c.windows {
		dragged := c.interaction != nil && c.interaction.w == w
		if w.wobble != nil && !dragged && w.wobble.Resting() {
			w.wobble = nil
		}
		if w.jelly.target != nil && w.wobble == nil && w.genie == nil && w.motion.Done(c.frameTime) {
			errs = append(errs, c.dropJelly(&w.jelly))
		}
	}
	return errors.Join(errs...)
}

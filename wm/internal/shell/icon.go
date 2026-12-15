package shell

import (
	"fmt"
	"image"
	"slices"

	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
	sxdg "github.com/stubbedev/lys/wm/internal/protocol/server/xdgshell"
	sxti "github.com/stubbedev/lys/wm/internal/protocol/server/xdgtoplevelicon"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/shm"
	"github.com/stubbedev/lys/wm/internal/wire"
)

const iconVersion = 1

var IconSizes = []int32{16, 32, 64}

type IconImage struct {
	Scale  int
	Image  *image.RGBA
	source *sw.WlBuffer
}

func (i IconImage) Pixels() int {
	return i.Image.Bounds().Dx()
}

type Icon struct {
	Serial uint64
	Name   string
	Images []IconImage
}

func (i *Icon) Best(px int) (IconImage, bool) {
	if i == nil || len(i.Images) == 0 {
		return IconImage{}, false
	}
	best := i.Images[0]
	for _, img := range i.Images[1:] {
		have, next := best.Pixels(), img.Pixels()
		if have < px && next > have || next >= px && next < have {
			best = img
		}
	}
	return best, true
}

func (sh *Shell) bindIcons(c *server.Client, id wire.ObjectID, version uint32) error {
	m, err := sxti.NewXdgToplevelIconManagerV1(c, id, version, iconManager{sh})
	if err != nil {
		return err
	}
	for _, size := range IconSizes {
		if err := m.SendIconSize(size); err != nil {
			return err
		}
	}
	return m.SendDone()
}

type iconManager struct{ sh *Shell }

func (iconManager) Destroy(*sxti.XdgToplevelIconManagerV1) error { return nil }

func (iconManager) CreateIcon(_ *sxti.XdgToplevelIconManagerV1, res *sxti.XdgToplevelIconV1) (sxti.XdgToplevelIconV1Handler, error) {
	b := &iconBuilder{resource: res}
	server.OnDestroy(res, func() error {
		b.destroyed = true
		return nil
	})
	return b, nil
}

func (m iconManager) SetIcon(_ *sxti.XdgToplevelIconManagerV1, top *sxdg.XdgToplevel, res *sxti.XdgToplevelIconV1) error {
	t, ok := top.Handler().(*Toplevel)
	if !ok {
		return fmt.Errorf("shell: xdg_toplevel@%d has handler %T", top.Base().ID(), top.Handler())
	}
	if res == nil {
		t.pendingIcon, t.iconSet = nil, true
		return nil
	}
	b, ok := res.Handler().(*iconBuilder)
	if !ok {
		return fmt.Errorf("shell: xdg_toplevel_icon_v1@%d has handler %T", res.Base().ID(), res.Handler())
	}
	icon, err := b.seal(&m.sh.iconSerial)
	if err != nil {
		return err
	}
	t.pendingIcon, t.iconSet = icon, true
	return nil
}

type iconBuffer struct {
	scale    int
	buffer   *shm.Buffer
	resource *sw.WlBuffer
}

type iconBuilder struct {
	resource  *sxti.XdgToplevelIconV1
	name      string
	buffers   []iconBuffer
	sealed    *Icon
	assigned  bool
	destroyed bool
}

func (b *iconBuilder) Destroy(*sxti.XdgToplevelIconV1) error { return nil }

func (b *iconBuilder) mutable() error {
	if b.assigned {
		return b.resource.ProtocolError(sxti.XdgToplevelIconV1ErrorImmutable, "the icon was already assigned to a toplevel")
	}
	return nil
}

func (b *iconBuilder) SetName(_ *sxti.XdgToplevelIconV1, name string) error {
	if err := b.mutable(); err != nil {
		return err
	}
	b.name = name
	return nil
}

func (b *iconBuilder) AddBuffer(obj *sxti.XdgToplevelIconV1, res *sw.WlBuffer, scale int32) error {
	if err := b.mutable(); err != nil {
		return err
	}
	buf, ok := res.Handler().(*shm.Buffer)
	if !ok {
		return obj.ProtocolError(sxti.XdgToplevelIconV1ErrorInvalidBuffer, "wl_buffer@%d is not a wl_shm buffer", res.Base().ID())
	}
	if size := buf.Size(); size.X != size.Y {
		return obj.ProtocolError(sxti.XdgToplevelIconV1ErrorInvalidBuffer, "wl_buffer@%d is %v, not square", res.Base().ID(), size)
	}
	if scale < 1 {
		return obj.ProtocolError(sxti.XdgToplevelIconV1ErrorInvalidBuffer, "scale %d is below 1", scale)
	}
	server.OnDestroy(res, func() error {
		if b.destroyed || res.Base().ID().ServerSide() {
			return nil
		}
		return obj.ProtocolError(sxti.XdgToplevelIconV1ErrorNoBuffer, "wl_buffer@%d was destroyed before its icon", res.Base().ID())
	})
	ib := iconBuffer{scale: int(scale), buffer: buf, resource: res}
	b.buffers = slices.DeleteFunc(b.buffers, func(o iconBuffer) bool { return o.scale == ib.scale && o.buffer.Size() == buf.Size() })
	b.buffers = append(b.buffers, ib)
	return nil
}

func (b *iconBuilder) seal(serial *uint64) (*Icon, error) {
	if b.assigned {
		return b.sealed, nil
	}
	b.assigned = true
	if b.name == "" && len(b.buffers) == 0 {
		return nil, nil
	}
	*serial++
	kept := keptIconBuffers(b.buffers)
	icon := &Icon{Serial: *serial, Name: b.name, Images: make([]IconImage, 0, len(kept))}
	for _, ib := range kept {
		if !ib.buffer.LocalMemory() {
			continue
		}
		img, err := copyIcon(ib.buffer)
		if err != nil {
			return nil, fmt.Errorf("shell: read icon buffer: %w", err)
		}
		icon.Images = append(icon.Images, IconImage{Scale: ib.scale, Image: img, source: ib.resource})
	}
	b.sealed = icon
	return icon, nil
}

func (sh *Shell) prepareIcons(c *server.Client, st *server.Stream) error {
	emitted := map[*sw.WlBuffer]wire.ObjectID{}
	for _, t := range sh.toplevels {
		if server.ClientOf(t.resource) != c {
			continue
		}
		for _, icon := range []*Icon{t.icon, t.pendingIcon} {
			if icon == nil {
				continue
			}
			for _, img := range icon.Images {
				if img.source == nil {
					continue
				}
				if _, ok := emitted[img.source]; ok {
					continue
				}
				id, err := server.EmitPixels(st, img.Image.Bounds().Size(), bgra(img.Image), img.Image.Stride)
				if err != nil {
					return fmt.Errorf("shell: rebuild the icon buffer: %w", err)
				}
				emitted[img.source] = id
				st.ReplaceObject(img.source, id)
			}
		}
	}
	return nil
}

func bgra(img *image.RGBA) []byte {
	pix := make([]byte, len(img.Pix))
	for i := 0; i+3 < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = img.Pix[i+2], img.Pix[i+1], img.Pix[i], img.Pix[i+3]
	}
	return pix
}

func maxKeptIconEdge() int {
	return 4 * int(slices.Max(IconSizes))
}

func keptIconBuffers(buffers []iconBuffer) []iconBuffer {
	limit := maxKeptIconEdge()
	kept := slices.DeleteFunc(slices.Clone(buffers), func(ib iconBuffer) bool { return ib.buffer.Size().X > limit })
	if len(kept) > 0 || len(buffers) == 0 {
		return kept
	}
	return []iconBuffer{slices.MinFunc(buffers, func(a, b iconBuffer) int { return a.buffer.Size().X - b.buffer.Size().X })}
}

func copyIcon(b *shm.Buffer) (*image.RGBA, error) {
	size := b.Size()
	img := image.NewRGBA(image.Rectangle{Max: size})
	format := b.Format()
	err := b.Read(func(data []byte, stride int) error {
		for y := range size.Y {
			src := data[y*stride : y*stride+4*size.X]
			dst := img.Pix[y*img.Stride : y*img.Stride+4*size.X]
			for x := 0; x < len(src); x += 4 {
				c := format.Decode(src[x : x+4])
				dst[x], dst[x+1], dst[x+2], dst[x+3] = c.R(), c.G(), c.B(), c.A()
			}
		}
		return nil
	})
	return img, err
}

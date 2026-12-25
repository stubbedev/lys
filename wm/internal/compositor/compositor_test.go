package compositor

import (
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/memory-go"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/loop"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/wlclient"
)

type spyTexture struct {
	render.Texture
	updates   []image.Rectangle
	staged    []image.Rectangle
	destroyed bool
}

func (t *spyTexture) Update(dst image.Rectangle, stride int, data []byte) error {
	t.updates = append(t.updates, dst)
	return t.Texture.Update(dst, stride, data)
}

func (t *spyTexture) UpdateStaged(dst image.Rectangle, st render.Staging, offset, stride int) error {
	t.staged = append(t.staged, dst)
	return t.Texture.UpdateStaged(dst, st, offset, stride)
}

func (t *spyTexture) Destroy() error {
	t.destroyed = true
	return t.Texture.Destroy()
}

type spyRenderer struct {
	*soft.Renderer
	textures []*spyTexture
}

func (r *spyRenderer) NewTexture(f render.Format, size image.Point, stride int, data []byte) (render.Texture, error) {
	tex, err := r.Renderer.NewTexture(f, size, stride, data)
	if err != nil {
		return nil, err
	}
	spy := &spyTexture{Texture: tex}
	r.textures = append(r.textures, spy)
	return spy, nil
}

func (r *spyRenderer) NewBlankTexture(f render.Format, size image.Point) (render.Texture, error) {
	tex, err := r.Renderer.NewBlankTexture(f, size)
	if err != nil {
		return nil, err
	}
	spy := &spyTexture{Texture: tex}
	r.textures = append(r.textures, spy)
	return spy, nil
}

func (r *spyRenderer) Begin(target render.Target, damage render.Region, carry ...render.Carry) (render.Pass, error) {
	p, err := r.Renderer.Begin(target, damage, carry...)
	if err != nil {
		return nil, err
	}
	return spyPass{p}, nil
}

type spyPass struct{ render.Pass }

func (p spyPass) DrawTexture(t render.Texture, src render.Source, dst image.Rectangle, transform render.Transform, alpha float32, m render.Mask) {
	if spy, ok := t.(*spyTexture); ok {
		t = spy.Texture
	}
	p.Pass.DrawTexture(t, src, dst, transform, alpha, m)
}

type fakeBackend struct{ r *spyRenderer }

func (b fakeBackend) Start(backend.Handler) error { return nil }
func (b fakeBackend) Renderer() render.Renderer   { return b.r }
func (b fakeBackend) Close() error                { return nil }

type registry map[string]uint32

func (r registry) Global(_ *cw.WlRegistry, name uint32, iface string, _ uint32) error {
	r[iface] = name
	return nil
}

func (r registry) GlobalRemove(*cw.WlRegistry, uint32) error { return nil }

type shmEvents struct{}

func (shmEvents) Format(*cw.WlShm, cw.WlShmFormat) error { return nil }

type releases struct{ n int }

func (r *releases) Release(*cw.WlBuffer) error {
	r.n++
	return nil
}

type rig struct {
	t         *testing.T
	configure func(*Config)
	loop      *loop.Loop
	comp      *Compositor
	renderer  *spyRenderer
	client    *wlclient.Display
	shm       *cw.WlShm
	wlComp    *cw.WlCompositor
	registry  *cw.WlRegistry
	globals   registry
	ended     chan struct{}
	endErr    error
}

func setup(t *testing.T) *rig {
	t.Helper()
	return setupWith(t, func(_ *loop.Loop, r *spyRenderer) backend.Backend { return fakeBackend{r} }, func(*Config) {})
}

func setupWith(t *testing.T, back func(*loop.Loop, *spyRenderer) backend.Backend, configure func(*Config)) *rig {
	t.Helper()
	dir := testenv.SocketDir(t)
	r := boot(t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		opts.RuntimeDir = dir
		return server.New(l, opts)
	}, back, configure)
	r.connect()
	return r
}

func boot(t *testing.T, open func(*loop.Loop, server.Options) (*server.Display, error), back func(*loop.Loop, *spyRenderer) backend.Backend, configure func(*Config)) *rig {
	t.Helper()
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, loop: l, renderer: &spyRenderer{Renderer: soft.New()}, configure: configure}
	disp, err := open(l, server.Options{Now: time.Now, Report: func(err error) { t.Error(err) }})
	if err != nil {
		t.Fatal(err)
	}
	cfg := PlainConfig(testenv.Keymap(t), testenv.Font(t), testenv.Report(t))
	configure(&cfg)
	if r.comp, err = New(l, disp, back(l, r.renderer), cfg); err != nil {
		t.Fatal(err)
	}
	r.ended = make(chan struct{})
	go func() {
		r.endErr = l.Run()
		close(r.ended)
	}()
	t.Cleanup(func() {
		select {
		case <-r.ended:
		default:
			r.on(func() { l.Stop() })
			<-r.ended
		}
		if r.endErr != nil {
			t.Errorf("Run: %v", r.endErr)
		}
		if err := disp.Close(); err != nil {
			t.Error(err)
		}
		if err := r.comp.Close(); err != nil {
			t.Error(err)
		}
		_ = l.Close()
	})
	return r
}

func (r *rig) connect() {
	r.t.Helper()
	t := r.t
	var err error
	if r.client, err = wlclient.Connect(r.comp.display.Path()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.client.Close() })
	r.globals = registry{}
	if r.registry, err = r.client.WlDisplay().GetRegistry(r.globals); err != nil {
		t.Fatal(err)
	}
	r.roundtrip()
	if r.shm, err = cw.NewWlShm(r.client, 2, shmEvents{}); err != nil {
		t.Fatal(err)
	}
	if r.wlComp, err = cw.NewWlCompositor(r.client, 6); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(r.registry.Bind(r.globals[cw.WlShmInterface.Name], r.shm), r.registry.Bind(r.globals[cw.WlCompositorInterface.Name], r.wlComp)); err != nil {
		t.Fatal(err)
	}
	r.roundtrip()
}

func (r *rig) on(f func()) {
	ran := make(chan struct{})
	if err := r.loop.Post(func() error {
		f()
		close(ran)
		return nil
	}); err != nil {
		r.t.Fatal(err)
	}
	if !ranBeforeTheEnd(ran, r.ended) {
		r.t.Fatalf("the compositor's loop ended: %v", r.endErr)
	}
}

func ranBeforeTheEnd(ran, ended <-chan struct{}) bool {
	select {
	case <-ran:
		return true
	case <-ended:
		select {
		case <-ran:
			return true
		default:
			return false
		}
	}
}

func TestAFunctionThatRanCountsAsRunWhenTheLoopEndedAfterIt(t *testing.T) {
	closed := make(chan struct{})
	close(closed)
	open := make(chan struct{})
	cases := map[string]struct {
		ran  <-chan struct{}
		want bool
	}{
		"ran, then the loop ended":       {ran: closed, want: true},
		"the loop ended without running": {ran: open, want: false},
	}
	for name, tc := range cases {
		for range 64 {
			if got := ranBeforeTheEnd(tc.ran, closed); got != tc.want {
				t.Fatalf("%s: counted as run %v, want %v", name, got, tc.want)
			}
		}
	}
}

func (r *rig) until(what string, cond func() bool) {
	r.t.Helper()
	waittest.Until(r.t, func() bool {
		var ok bool
		r.on(func() { ok = cond() })
		return ok
	}, what)
}

func (r *rig) roundtrip() {
	r.t.Helper()
	if err := r.client.Roundtrip(); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) pool(size int) ([]byte, *cw.WlShmPool) {
	r.t.Helper()
	fd, err := unix.MemfdCreate("pool", unix.MFD_CLOEXEC)
	if err != nil {
		r.t.Fatal(err)
	}
	defer unix.Close(fd)
	if err := unix.Ftruncate(fd, int64(size)); err != nil {
		r.t.Fatal(err)
	}
	m, err := memory.NewMapping(uintptr(fd), 0, size)
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { _ = m.Close() })
	p, err := r.shm.CreatePool(fd, int32(size))
	if err != nil {
		r.t.Fatal(err)
	}
	return m.Bytes(), p
}

func must(t *testing.T, errs ...error) {
	t.Helper()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) texel(tex *spyTexture, x, y int) [4]byte {
	r.t.Helper()
	size := tex.Size()
	b := soft.NewBuffer(size.X, size.Y)
	p, err := r.renderer.Begin(b, render.Region{image.Rectangle{Max: size}})
	if err != nil {
		r.t.Error(err)
		return [4]byte{}
	}
	p.DrawTexture(tex.Texture, render.FRect{W: float64(size.X), H: float64(size.Y)}.Source(), image.Rectangle{Max: size}, render.Normal, 1, render.Mask{})
	if err := p.End(); err != nil {
		r.t.Error(err)
	}
	i := y*b.Stride + x*4
	return [4]byte(b.Pix[i : i+4])
}

func TestALargeCommitUploadsFromItsStagedCopyAndASmallOneInPlace(t *testing.T) {
	r := setup(t)
	const side = 1024
	mem, pool := r.pool(side * side * 4)
	rel := &releases{}
	b, err := pool.CreateBuffer(rel, 0, side, side, side*4, cw.WlShmFormatXrgb8888)
	must(t, err)
	s, err := r.wlComp.CreateSurface(struct{ cw.WlSurfaceHandler }{})
	must(t, err)
	must(t, s.Attach(b, 0, 0), s.DamageBuffer(0, 0, side, side), s.Commit())
	waittest.Until(t, func() bool { r.roundtrip(); return rel.n == 1 }, "the first commit to apply")
	r.on(func() {
		tex := r.renderer.textures[0]
		if len(tex.updates) != 0 || len(tex.staged) != 1 || tex.staged[0] != image.Rect(0, 0, side, side) {
			t.Errorf("a window's first commit updated %v in place and %v from its staged copy, want only the whole buffer staged", tex.updates, tex.staged)
		}
		tex.updates, tex.staged = nil, nil
	})
	mem[(5*side+7)*4] = 0x44
	must(t, s.Attach(b, 0, 0), s.DamageBuffer(0, 0, side, side), s.Commit())
	waittest.Until(t, func() bool { r.roundtrip(); return rel.n == 2 }, "the staged commit to apply")
	r.on(func() {
		if len(r.renderer.textures) != 1 {
			t.Errorf("%d textures, want one", len(r.renderer.textures))
			return
		}
		tex := r.renderer.textures[0]
		if len(tex.updates) != 0 || len(tex.staged) != 1 || tex.staged[0] != image.Rect(0, 0, side, side) {
			t.Errorf("a full-damage commit updated %v in place and %v from its staged copy, want only the whole buffer staged", tex.updates, tex.staged)
		}
		if got := r.texel(tex, 7, 5)[0]; got != 0x44 {
			t.Errorf("staged texel = %#x, want 0x44", got)
		}
		tex.staged = nil
	})
	mem[(9*side+9)*4] = 0x55
	must(t, s.Attach(b, 0, 0), s.DamageBuffer(9, 9, 1, 1), s.Commit())
	waittest.Until(t, func() bool { r.roundtrip(); return rel.n == 3 }, "the small commit to apply")
	r.on(func() {
		tex := r.renderer.textures[0]
		if len(tex.staged) != 0 || len(tex.updates) != 1 || tex.updates[0] != image.Rect(9, 9, 10, 10) {
			t.Errorf("a one-pixel commit updated %v in place and %v staged, want the pixel in place", tex.updates, tex.staged)
		}
		if got := r.texel(tex, 9, 9)[0]; got != 0x55 {
			t.Errorf("damaged texel = %#x, want 0x55", got)
		}
	})
}

func TestCommitUploadsDamageOnceAndReleases(t *testing.T) {
	r := setup(t)
	mem, pool := r.pool(4 * 4 * 4 * 2)
	rel := &releases{}
	small, err := pool.CreateBuffer(rel, 0, 4, 4, 16, cw.WlShmFormatXrgb8888)
	must(t, err)
	big, err := pool.CreateBuffer(rel, 0, 4, 8, 16, cw.WlShmFormatXrgb8888)
	must(t, err)
	s, err := r.wlComp.CreateSurface(struct{ cw.WlSurfaceHandler }{})
	must(t, err)
	mem[0] = 0x11
	must(t, s.Attach(small, 0, 0), s.DamageBuffer(0, 0, 4, 4), s.Commit())
	r.roundtrip()
	if rel.n != 1 {
		t.Fatalf("%d releases after the first commit, want 1", rel.n)
	}
	r.on(func() {
		if len(r.renderer.textures) != 1 || r.renderer.textures[0].Size() != image.Pt(4, 4) {
			t.Errorf("textures %v, want one 4x4 upload", len(r.renderer.textures))
			return
		}
		r.renderer.textures[0].updates = nil
	})
	mem[(1*4+1)*4] = 0x22
	mem[(3*4+3)*4] = 0x33
	must(t, s.Attach(small, 0, 0), s.DamageBuffer(1, 1, 1, 1), s.Commit())
	r.roundtrip()
	r.on(func() {
		tex := r.renderer.textures[0]
		if len(tex.updates) != 1 || tex.updates[0] != image.Rect(1, 1, 2, 2) {
			t.Errorf("updates %v, want exactly the damaged pixel", tex.updates)
		}
		if got := r.texel(tex, 1, 1)[0]; got != 0x22 {
			t.Errorf("damaged texel = %#x, want 0x22", got)
		}
		if got := r.texel(tex, 3, 3)[0]; got != 0 {
			t.Errorf("undamaged texel = %#x, want the old 0: only damage is uploaded", got)
		}
	})
	must(t, s.Damage(0, 0, 1, 1), s.Commit())
	r.roundtrip()
	if rel.n != 2 {
		t.Fatalf("%d releases, want 2: a commit without attach has no buffer to release", rel.n)
	}
	must(t, s.Attach(big, 0, 0), s.Commit())
	r.roundtrip()
	r.on(func() {
		if len(r.renderer.textures) != 2 || !r.renderer.textures[0].destroyed || r.renderer.textures[1].Size() != image.Pt(8, 16) {
			t.Error("a new buffer size did not replace the texture")
		}
	})
	must(t, s.Attach(nil, 0, 0), s.Commit())
	r.roundtrip()
	r.on(func() {
		if !r.renderer.textures[1].destroyed || len(r.comp.textures) != 0 {
			t.Error("a null attach kept the texture")
		}
	})
	must(t, s.Attach(small, 0, 0), s.Commit(), s.Destroy())
	r.roundtrip()
	r.on(func() {
		if len(r.comp.textures) != 0 || !r.renderer.textures[2].destroyed {
			t.Error("destroying the surface kept its texture")
		}
	})
}

type unsyncable struct{ *soft.Renderer }

func (unsyncable) NativeFences() bool     { return true }
func (unsyncable) SyncFile() (int, error) { return -1, errors.New("no fence") }
func (unsyncable) RenderNode() (string, bool, error) {
	return "", false, errors.New("no render node")
}

type rendererBackend struct{ r render.Renderer }

func (b rendererBackend) Start(backend.Handler) error { return nil }
func (b rendererBackend) Renderer() render.Renderer   { return b.r }
func (b rendererBackend) Close() error                { return nil }

func TestAFailedStartReturnsItsError(t *testing.T) {
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	disp, err := server.New(l, server.Options{Now: time.Now, RuntimeDir: testenv.SocketDir(t), Report: func(err error) { t.Error(err) }})
	if err != nil {
		t.Fatal(err)
	}
	defer disp.Close()
	c, err := New(l, disp, rendererBackend{unsyncable{soft.New()}}, PlainConfig(testenv.Keymap(t), testenv.Font(t), testenv.Report(t)))
	if c != nil || err == nil || !strings.Contains(err.Error(), "no render node") {
		t.Fatalf("New = %v, %v; want the render node error", c, err)
	}
}

func TestASmallSurfaceKeepsTheRoomyTextureItWasResizedInto(t *testing.T) {
	r := setup(t)
	_, pool := r.pool(128 * 128 * 4)
	rel := &releases{}
	s, err := r.wlComp.CreateSurface(struct{ cw.WlSurfaceHandler }{})
	must(t, err)
	commit := func(w, h int32) {
		t.Helper()
		b, err := pool.CreateBuffer(rel, 0, w, h, 128*4, cw.WlShmFormatXrgb8888)
		must(t, err)
		must(t, s.Attach(b, 0, 0), s.DamageBuffer(0, 0, w, h), s.Commit())
		r.roundtrip()
	}
	commit(24, 24)
	commit(32, 32)
	made := 0
	r.on(func() { made = len(r.renderer.textures) })
	for range 10 {
		commit(32, 32)
	}
	commit(40, 36)
	r.on(func() {
		if got := len(r.renderer.textures); got != made {
			t.Errorf("11 commits within a 32x32 surface's room made %d textures", got-made)
		}
		if got := r.renderer.textures[made-1].Size(); got != image.Pt(64, 64) {
			t.Errorf("the roomy texture of a 32x32 surface is %v, want twice its sides", got)
		}
	})
	commit(65, 40)
	r.on(func() {
		if got := len(r.renderer.textures); got != made+1 {
			t.Errorf("growing past the room made %d textures, want one", got-made)
		}
	})
}

func TestADamagedUploadIntoARoomyTextureCopiesExactlyItsDamage(t *testing.T) {
	r := setup(t)
	_, pool := r.pool(128 * 128 * 4)
	rel := &releases{}
	s, err := r.wlComp.CreateSurface(struct{ cw.WlSurfaceHandler }{})
	must(t, err)
	commit := func(w, h int32, damage image.Rectangle) {
		t.Helper()
		b, err := pool.CreateBuffer(rel, 0, w, h, 128*4, cw.WlShmFormatXrgb8888)
		must(t, err)
		must(t, s.Attach(b, 0, 0), s.DamageBuffer(int32(damage.Min.X), int32(damage.Min.Y), int32(damage.Dx()), int32(damage.Dy())), s.Commit())
		r.roundtrip()
	}
	commit(24, 24, image.Rect(0, 0, 24, 24))
	commit(32, 32, image.Rect(0, 0, 32, 32))
	var before uint64
	r.on(func() {
		tex := r.renderer.textures[len(r.renderer.textures)-1]
		if got := tex.Size(); got != image.Pt(64, 64) {
			t.Fatalf("the resized surface's texture is %v, want a roomy 64x64", got)
		}
		tex.updates, tex.staged = nil, nil
		before = r.renderer.Counts().CopiedBytes
	})
	for _, damage := range []image.Rectangle{image.Rect(16, 16, 32, 32), image.Rect(31, 0, 32, 5), image.Rect(2, 3, 9, 7)} {
		commit(32, 32, damage)
		r.on(func() {
			tex := r.renderer.textures[len(r.renderer.textures)-1]
			copied := append(tex.updates, tex.staged...)
			if len(copied) != 1 || copied[0] != damage {
				t.Errorf("damage %v copied %v, want exactly the damage", damage, copied)
			}
			want := uint64(damage.Dx() * damage.Dy() * 4)
			if got := r.renderer.Counts().CopiedBytes - before; got != want {
				t.Errorf("damage %v copied %d bytes, want %d", damage, got, want)
			}
			tex.updates, tex.staged = nil, nil
			before = r.renderer.Counts().CopiedBytes
		})
	}
}

func TestAResizeWithinATexturesRoomMakesNoNewTexture(t *testing.T) {
	r := setup(t)
	mem, pool := r.pool(256 * 256 * 4)
	_ = mem
	rel := &releases{}
	s, err := r.wlComp.CreateSurface(struct{ cw.WlSurfaceHandler }{})
	must(t, err)
	commit := func(w, h int32) {
		t.Helper()
		b, err := pool.CreateBuffer(rel, 0, w, h, 256*4, cw.WlShmFormatXrgb8888)
		must(t, err)
		must(t, s.Attach(b, 0, 0), s.DamageBuffer(0, 0, w, h), s.Commit())
		r.roundtrip()
	}
	commit(60, 60)
	commit(70, 70)
	made := 0
	r.on(func() { made = len(r.renderer.textures) })
	for step := range int32(40) {
		commit(70+step, 72+step)
	}
	r.on(func() {
		if got := len(r.renderer.textures); got != made {
			t.Errorf("40 resize steps made %d textures", got-made)
		}
		if got := r.renderer.textures[made-1].Size(); got != image.Pt(textureRoundUp, textureRoundUp) {
			t.Errorf("the roomy texture is %v", got)
		}
	})
}

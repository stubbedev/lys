// Package xdamage is the part of the X DAMAGE extension the XEmbed tray needs:
// a damage object per docked icon and the notify that its contents changed.
// jezek/xgb does not generate this extension.
package xdamage

import (
	"errors"
	"fmt"
	"image"

	"github.com/stubbedev/lys/wm/third_party/xgb"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

const extension = "DAMAGE"

const (
	opQueryVersion = 0
	opCreate       = 1
	opDestroy      = 2
	opSubtract     = 3
)

const (
	majorVersion = 1
	minorVersion = 1
)

type Damage uint32

type ReportLevel byte

const ReportNonEmpty ReportLevel = 3

func Init(c *xgb.Conn) error {
	reply, err := xproto.QueryExtension(c, uint16(len(extension)), extension).Reply()
	switch {
	case err != nil:
		return fmt.Errorf("query the DAMAGE extension: %w", err)
	case !reply.Present:
		return errors.New("the X server has no DAMAGE extension")
	}
	xgb.RegisterExtension(c, extension, reply.MajorOpcode, reply.FirstEvent, reply.FirstError)
	cookie := c.NewCookie(true, true)
	c.NewRequest(request(c, opQueryVersion, []uint32{majorVersion, minorVersion}), cookie)
	buf, err := cookie.Reply()
	if err != nil {
		return fmt.Errorf("negotiate the DAMAGE version: %w", err)
	}
	if len(buf) < 16 {
		return fmt.Errorf("the DAMAGE version reply has %d bytes, want 16", len(buf))
	}
	if major, minor := xgb.Get32(buf[8:]), xgb.Get32(buf[12:]); major < majorVersion || major == majorVersion && minor < minorVersion {
		return fmt.Errorf("the X server speaks DAMAGE %d.%d, want %d.%d", major, minor, majorVersion, minorVersion)
	}
	return nil
}

func init() {
	xgb.NewExtEventFuncs[extension] = map[int]xgb.NewEventFun{0: newNotify}
	xgb.NewExtErrorFuncs[extension] = map[int]xgb.NewErrorFun{0: newError}
}

func request(c *xgb.Conn, op byte, words []uint32) []byte {
	size := 4 + 4*len(words)
	buf := make([]byte, size)
	c.ExtLock.RLock()
	buf[0] = c.Extensions[extension]
	c.ExtLock.RUnlock()
	buf[1] = op
	xgb.Put16(buf[2:], uint16(xgb.Pad(size)/4)) //nolint:gosec // every request here is a few words
	for i, w := range words {
		xgb.Put32(buf[4+4*i:], w)
	}
	return buf
}

func send(c *xgb.Conn, op byte, words []uint32) {
	c.NewRequest(request(c, op, words), c.NewCookie(false, false))
}

func Create(c *xgb.Conn, id Damage, drawable xproto.Drawable, level ReportLevel) {
	send(c, opCreate, []uint32{uint32(id), uint32(drawable), uint32(level)})
}

func Destroy(c *xgb.Conn, id Damage) {
	send(c, opDestroy, []uint32{uint32(id)})
}

func Subtract(c *xgb.Conn, id Damage) {
	send(c, opSubtract, []uint32{uint32(id), 0, 0})
}

type Notify struct {
	Sequence uint16
	Drawable xproto.Drawable
	Damage   Damage
	Geometry image.Rectangle
}

func rect(buf []byte) image.Rectangle {
	x, y := int(int16(xgb.Get16(buf))), int(int16(xgb.Get16(buf[2:]))) //nolint:gosec // X coordinates are signed 16-bit
	return image.Rect(x, y, x+int(xgb.Get16(buf[4:])), y+int(xgb.Get16(buf[6:])))
}

func newNotify(buf []byte) xgb.Event {
	return Notify{
		Sequence: xgb.Get16(buf[2:]),
		Drawable: xproto.Drawable(xgb.Get32(buf[4:])),
		Damage:   Damage(xgb.Get32(buf[8:])),
		Geometry: rect(buf[24:]),
	}
}

func putRect(buf []byte, r image.Rectangle) {
	xgb.Put16(buf, uint16(int16(r.Min.X)))     //nolint:gosec // X coordinates are signed 16-bit
	xgb.Put16(buf[2:], uint16(int16(r.Min.Y))) //nolint:gosec // X coordinates are signed 16-bit
	xgb.Put16(buf[4:], uint16(r.Dx()))         //nolint:gosec // X sizes are 16-bit
	xgb.Put16(buf[6:], uint16(r.Dy()))         //nolint:gosec // X sizes are 16-bit
}

func (e Notify) Bytes() []byte {
	buf := make([]byte, 32)
	xgb.Put16(buf[2:], e.Sequence)
	xgb.Put32(buf[4:], uint32(e.Drawable))
	xgb.Put32(buf[8:], uint32(e.Damage))
	putRect(buf[24:], e.Geometry)
	return buf
}

func (e Notify) String() string {
	return fmt.Sprintf("DamageNotify {Drawable: %#x, Damage: %#x, Geometry: %v}", e.Drawable, e.Damage, e.Geometry)
}

type Error struct {
	Sequence uint16
	Bad      uint32
}

func newError(buf []byte) xgb.Error {
	return Error{Sequence: xgb.Get16(buf[2:]), Bad: xgb.Get32(buf[4:])}
}

func (e Error) SequenceId() uint16 {
	return e.Sequence
}

func (e Error) BadId() uint32 {
	return e.Bad
}

func (e Error) Error() string {
	return fmt.Sprintf("bad DAMAGE %#x", e.Bad)
}

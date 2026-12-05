// Package xres is the part of the X-Resource extension that lists the clients
// connected to an X server, with the process id the server knows for each.
// jezek/xgb does not generate this extension.
package xres

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/wm/third_party/xgb"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

const extension = "X-Resource"

const (
	opQueryVersion   = 0
	opQueryClientIDs = 4

	maskClientXID      = 1 << 0
	maskLocalClientPID = 1 << 1

	wantMajor = 1
	wantMinor = 2

	replyHeader = 32
	valueHeader = 12
)

type Client struct {
	Base uint32
	Pid  int32
}

func Init(c *xgb.Conn) error {
	reply, err := xproto.QueryExtension(c, uint16(len(extension)), extension).Reply()
	switch {
	case err != nil:
		return fmt.Errorf("query the X-Resource extension: %w", err)
	case !reply.Present:
		return errors.New("the X server has no X-Resource extension")
	}
	xgb.RegisterExtension(c, extension, reply.MajorOpcode, reply.FirstEvent, reply.FirstError)
	buf, err := roundtrip(c, opQueryVersion, []uint32{wantMajor | wantMinor<<8})
	if err != nil {
		return fmt.Errorf("query the X-Resource version: %w", err)
	}
	if len(buf) < 12 {
		return fmt.Errorf("the X-Resource version reply is %d bytes, want at least 12", len(buf))
	}
	major, minor := xgb.Get16(buf[8:]), xgb.Get16(buf[10:])
	if major < wantMajor || major == wantMajor && minor < wantMinor {
		return fmt.Errorf("the X server's X-Resource is version %d.%d, want %d.%d for client process ids", major, minor, wantMajor, wantMinor)
	}
	return nil
}

func roundtrip(c *xgb.Conn, op byte, words []uint32) ([]byte, error) {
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
	cookie := c.NewCookie(true, true)
	c.NewRequest(buf, cookie)
	return cookie.Reply()
}

func Clients(c *xgb.Conn) ([]Client, error) {
	buf, err := roundtrip(c, opQueryClientIDs, []uint32{1, 0, maskClientXID | maskLocalClientPID})
	if err != nil {
		return nil, fmt.Errorf("list the X clients: %w", err)
	}
	clients, err := parseClientIDs(buf)
	if err != nil {
		return nil, fmt.Errorf("list the X clients: %w", err)
	}
	return clients, nil
}

func parseClientIDs(buf []byte) ([]Client, error) {
	if len(buf) < replyHeader {
		return nil, fmt.Errorf("the reply is %d bytes, want at least %d", len(buf), replyHeader)
	}
	n := int(xgb.Get32(buf[8:]))
	var out []Client
	index := map[uint32]int{}
	b := buf[replyHeader:]
	for i := range n {
		if len(b) < valueHeader {
			return nil, fmt.Errorf("client id %d of %d is cut off after %d bytes", i+1, n, len(b))
		}
		base, mask, length := xgb.Get32(b), xgb.Get32(b[4:]), int(xgb.Get32(b[8:]))
		if length%4 != 0 || len(b) < valueHeader+length {
			return nil, fmt.Errorf("client id %d of %d holds %d value bytes, %d are left", i+1, n, length, len(b)-valueHeader)
		}
		value := b[valueHeader : valueHeader+length]
		b = b[valueHeader+length:]
		at, seen := index[base]
		if !seen {
			at = len(out)
			index[base] = at
			out = append(out, Client{Base: base})
		}
		switch mask {
		case maskClientXID:
		case maskLocalClientPID:
			if length != 4 {
				return nil, fmt.Errorf("the process id of client %#x is %d bytes, want 4", base, length)
			}
			out[at].Pid = int32(xgb.Get32(value)) //nolint:gosec // a process id
		default:
			return nil, fmt.Errorf("client %#x answers for mask %#x, which was not asked", base, mask)
		}
	}
	return out, nil
}

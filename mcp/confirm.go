package mcp

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/portaldialogs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/shell/dialogqueue"
)

type DBusConfirmer struct {
	conn *dbus.Conn
	seq  atomic.Uint64
}

func NewDBusConfirmer(conn *dbus.Conn) *DBusConfirmer {
	return &DBusConfirmer{conn: conn}
}

func (c *DBusConfirmer) Confirm(ctx context.Context, tool, action string) (bool, error) {
	if c.conn == nil {
		return false, errors.New("no session bus")
	}
	req := dialogqueue.ConfirmRequest{
		Title:      "Allow " + tool + "?",
		Body:       action,
		GrantLabel: "Allow",
		DenyLabel:  "Deny",
	}
	ok, err := dialogqueue.NewConfirmClient(c.conn).Confirm(ctx, req)
	if err == nil {
		return ok, nil
	}
	if !isUnowned(err) {
		return false, err
	}
	n := c.seq.Add(1)
	caller := portaldialogs.Caller{
		Handle: fmt.Sprintf("/dev/stubbe/lys/mcp/confirm/%d", n),
		AppID:  "dev.stubbe.lys.mcp",
		Modal:  true,
	}
	granted, _, aerr := portaldialogs.NewClient(c.conn).Access(ctx, caller, portaldialogs.AccessRequest{
		Title:      req.Title,
		Subtitle:   tool,
		Body:       action,
		GrantLabel: req.GrantLabel,
		DenyLabel:  req.DenyLabel,
	})
	if aerr != nil {
		if isUnowned(aerr) {
			return false, errors.New("no shell dialog")
		}
		return false, aerr
	}
	return granted, nil
}

func isUnowned(err error) bool {
	de, ok := errors.AsType[dbus.Error](err)
	if !ok {
		return false
	}
	switch de.Name {
	case "org.freedesktop.DBus.Error.ServiceUnknown",
		"org.freedesktop.DBus.Error.NameHasNoOwner",
		"org.freedesktop.DBus.Error.UnknownMethod",
		"org.freedesktop.DBus.Error.UnknownObject",
		"org.freedesktop.DBus.Error.UnknownInterface",
		"org.freedesktop.DBus.Error.NoReply":
		return true
	}
	return false
}

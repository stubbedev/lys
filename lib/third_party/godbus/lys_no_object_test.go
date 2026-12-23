package dbus_test

import (
	"errors"
	"testing"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

type pinged struct{}

func (pinged) Ping() *dbus.Error { return nil }

func TestACallToNoObjectIsUnknownObject(t *testing.T) {
	server, client := pairedConns(t)
	if err := server.Export(pinged{}, "/a/b", "a.b"); err != nil {
		t.Fatal(err)
	}
	if err := server.ExportSubtree(pinged{}, "/tree", "a.b"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path         dbus.ObjectPath
		method, want string
	}{
		{"/a/b", "a.b.Ping", ""},
		{"/tree/leaf", "a.b.Ping", ""},
		{"/tree/leaf", "a.c.Ping", dbus.ErrMsgUnknownInterface.Name},
		{"/a/b", "a.c.Ping", dbus.ErrMsgUnknownInterface.Name},
		{"/a/b", "a.b.Pong", dbus.ErrMsgUnknownMethod.Name},
		{"/a", "a.b.Ping", "org.freedesktop.DBus.Error.UnknownObject"},
		{"/a/b/c", "a.b.Ping", "org.freedesktop.DBus.Error.UnknownObject"},
		{"/a/b/c", "Ping", "org.freedesktop.DBus.Error.UnknownObject"},
		{"/a", "org.freedesktop.DBus.Introspectable.Introspect", ""},
	} {
		err := client.Object(server.Names()[0], tc.path).Call(tc.method, 0).Err
		reply, _ := errors.AsType[dbus.Error](err)
		if reply.Name != tc.want {
			t.Errorf("%s at %s = %v (%s), want %q", tc.method, tc.path, err, reply.Name, tc.want)
		}
	}
}

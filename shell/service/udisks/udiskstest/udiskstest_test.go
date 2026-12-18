package udiskstest_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/udisks"
	"github.com/stubbedev/lys/shell/service/udisks/udiskstest"
)

func TestAVolumeMountsWhileItIsAnnounced(t *testing.T) {
	u := udiskstest.Start(t)
	const volumes, callers = 32, 8
	clients := make([]*dbus.Conn, callers)
	for c := range clients {
		clients[c] = u.Client(t)
	}
	for i := range volumes {
		path := dbus.ObjectPath(fmt.Sprintf("/org/freedesktop/UDisks2/block_devices/sdz%d", i))
		mounted := make(chan string, callers)
		var callersDone sync.WaitGroup
		for _, client := range clients {
			callersDone.Go(func() {
				for {
					var at string
					err := client.Object(udisks.BusName, path).Call(udisks.FilesystemIface+".Mount", 0, map[string]dbus.Variant{}).Store(&at)
					var unknown dbus.Error
					if errors.As(err, &unknown) && (unknown.Name == "org.freedesktop.DBus.Error.UnknownObject" || unknown.Name == "org.freedesktop.DBus.Error.UnknownInterface" || unknown.Name == "org.freedesktop.DBus.Error.UnknownMethod") {
						continue
					}
					if err != nil {
						t.Errorf("mount %s: %v", path, err)
					}
					mounted <- at
					return
				}
			})
		}
		u.AddVolume(t, path, udiskstest.Volume{Label: "STICK"})
		callersDone.Wait()
		for range callers {
			if at := waittest.For(t, mounted, "the volume's mount"); at == "" {
				t.Errorf("%s mounted nowhere", path)
			}
		}
	}
}

package udisks

import (
	"testing"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestOnlyAVolumeWithoutALabelIsGivenOne(t *testing.T) {
	labels := map[string]string{}
	for _, v := range volumesOf(objects{
		"/sdb1": {BlockIface: {"IdLabel": dbus.MakeVariant("STICK")}, FilesystemIface: {}},
		"/sdc1": {BlockIface: {"HintName": dbus.MakeVariant("Backup")}, FilesystemIface: {}},
		"/sdd1": {BlockIface: {"Size": dbus.MakeVariant(uint64(500))}, FilesystemIface: {}},
	}, func(v Volume) string {
		if v.Size != 500 {
			t.Errorf("asked to name %+v", v)
		}
		return "unnamed"
	}) {
		labels[string(v.Object)] = v.Label
	}
	if labels["/sdb1"] != "STICK" || labels["/sdc1"] != "Backup" || labels["/sdd1"] != "unnamed" {
		t.Errorf("labels = %v", labels)
	}
}

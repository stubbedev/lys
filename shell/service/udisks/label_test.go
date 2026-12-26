package udisks

import (
	"slices"
	"strings"
	"testing"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestOnlyAVolumeWithoutALabelIsGivenOne(t *testing.T) {
	labels := map[string]string{}
	for _, v := range volumesOf(devicesOf(objects{
		"/sdb1": {BlockIface: {"IdLabel": dbus.MakeVariant("STICK")}, FilesystemIface: {}},
		"/sdc1": {BlockIface: {"HintName": dbus.MakeVariant("Backup")}, FilesystemIface: {}},
		"/sdd1": {BlockIface: {"Size": dbus.MakeVariant(uint64(500))}, FilesystemIface: {}},
	}, func(err error) { t.Error(err) }), func(v Volume) string {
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

func TestAMistypedPropertyIsReportedAndTheVolumeListed(t *testing.T) {
	var refused []string
	vols := volumesOf(devicesOf(objects{
		"/sdb1": {
			BlockIface:      {"IdLabel": dbus.MakeVariant("STICK"), "Size": dbus.MakeVariant("large"), "Drive": dbus.MakeVariant(dbus.ObjectPath("/stick"))},
			FilesystemIface: {"MountPoints": dbus.MakeVariant([][]byte{[]byte("/run/media/stick\x00")})},
		},
		"/stick": {DriveIface: {"Removable": dbus.MakeVariant(true), "Ejectable": dbus.MakeVariant(true), "CanPowerOff": dbus.MakeVariant(int32(1))}},
	}, func(err error) { refused = append(refused, err.Error()) }), func(Volume) string { return "unnamed" })
	if len(vols) != 1 || vols[0].Label != "STICK" || vols[0].Size != 0 || !vols[0].Removable || !slices.Equal(vols[0].MountPoints, []string{"/run/media/stick"}) {
		t.Errorf("volumes = %+v, want the stick with its well-typed properties", vols)
	}
	slices.Sort(refused)
	if len(refused) != 2 || !strings.Contains(refused[0], "Block of /sdb1: Size:") || !strings.Contains(refused[1], "Drive of /stick: CanPowerOff:") {
		t.Errorf("reports = %q, want the two mistyped properties", refused)
	}
}
